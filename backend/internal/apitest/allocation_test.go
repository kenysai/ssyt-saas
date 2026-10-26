//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type allocFixture struct {
	env    *testutil.Env
	emp    int
	p1, p2 int
	a1     int // assignment on p1 (joined 2024-01-01, 100)
}

func newAlloc(t *testing.T) *allocFixture {
	env := testutil.New(t)
	c := env.Client(t, "C")
	f := &allocFixture{env: env, emp: env.Employee(t, "E")}
	f.p1 = env.Project(t, c, "P1", "P1")
	f.p2 = env.Project(t, c, "P2", "P2")
	return f
}

func (f *allocFixture) join(t *testing.T, project int, date string, pct int, rebalance []map[string]any) *testutil.Resp {
	body := map[string]any{"employee_id": f.emp, "project_id": project, "join_date": date, "allocation_pct": pct}
	if rebalance != nil {
		body["rebalance"] = rebalance
	}
	return f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", body)
}

func (f *allocFixture) pct(t *testing.T, assignmentID int) int {
	return f.env.QueryInt(t, `SELECT allocation_pct FROM project_assignments WHERE id=$1`, assignmentID)
}

func (f *allocFixture) monthly(t *testing.T, month string) (total int, valid bool) {
	r := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?month="+month, nil)
	want(t, r, 200)
	var rows []struct {
		EmployeeID int  `json:"employee_id"`
		TotalPct   int  `json:"total_pct"`
		IsValid    bool `json:"is_valid"`
	}
	r.Decode(t, &rows)
	for _, row := range rows {
		if row.EmployeeID == f.emp {
			return row.TotalPct, row.IsValid
		}
	}
	t.Fatalf("employee %d missing from monthly view", f.emp)
	return
}

func TestAllocationSingleProjectStoredAs100(t *testing.T) {
	f := newAlloc(t)
	r := f.join(t, f.p1, "2024-01-01", 30, nil) // input is ignored
	want(t, r, 201)
	if got := f.pct(t, idOf(r.Map(t))); got != 100 {
		t.Fatalf("single project must store 100, got %d", got)
	}
}

func TestAllocationParallelJoinRules(t *testing.T) {
	f := newAlloc(t)
	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	a1 := idOf(r.Map(t))

	// overlapping second project without rebalance -> 400
	want(t, f.join(t, f.p2, "2024-06-15", 50, nil), 400)
	// wrong sum -> 400
	want(t, f.join(t, f.p2, "2024-06-15", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 60}}), 400)
	// nothing was written by the failed attempts
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments`); n != 1 || f.pct(t, a1) != 100 {
		t.Fatalf("failed joins must be atomic: assignments=%d pct=%d", n, f.pct(t, a1))
	}
	// correct 50/50 -> 201, both stored atomically
	r = f.join(t, f.p2, "2024-06-15", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}})
	want(t, r, 201)
	a2 := idOf(r.Map(t))
	if f.pct(t, a1) != 50 || f.pct(t, a2) != 50 {
		t.Fatalf("want 50/50, got %d/%d", f.pct(t, a1), f.pct(t, a2))
	}
	// duplicate join of the same project -> 400
	want(t, f.join(t, f.p2, "2024-07-01", 50, nil), 400)

	// lone pct edit on a parallel assignment -> 400 (use rebalance)
	want(t, f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/assignments/"+itoa(a1), map[string]any{"allocation_pct": 70}), 400)
	if f.pct(t, a1) != 50 {
		t.Fatal("rejected edit changed data")
	}

	// earlier months stay 100 before the second join date; 50+50 afterwards
	if total, valid := f.monthly(t, "2024-03"); total != 100 || !valid {
		t.Fatalf("2024-03 total=%d valid=%v, want 100/true", total, valid)
	}
	if total, valid := f.monthly(t, "2024-08"); total != 100 || !valid {
		t.Fatalf("2024-08 total=%d valid=%v, want 100/true", total, valid)
	}
}

func TestAllocationRebalanceEndpoint(t *testing.T) {
	f := newAlloc(t)
	a1 := f.env.Assignment(t, f.emp, f.p1, 50, "2024-01-01", "")
	a2 := f.env.Assignment(t, f.emp, f.p2, 50, "2024-01-01", "")
	post := func(shares []map[string]any) *testutil.Resp {
		return f.env.Do(t, testutil.Admin, "POST", "/api/allocations/rebalance", map[string]any{"employee_id": f.emp, "shares": shares})
	}
	want(t, post([]map[string]any{{"assignment_id": a1, "allocation_pct": 70}, {"assignment_id": a2, "allocation_pct": 40}}), 400) // sum 110
	want(t, post([]map[string]any{{"assignment_id": a1, "allocation_pct": 100}}), 400)                                             // missing one
	if f.pct(t, a1)+f.pct(t, a2) != 100 {
		t.Fatal("rejected rebalance modified data")
	}
	want(t, post([]map[string]any{{"assignment_id": a1, "allocation_pct": 70}, {"assignment_id": a2, "allocation_pct": 30}}), 200)
	if f.pct(t, a1) != 70 || f.pct(t, a2) != 30 {
		t.Fatalf("got %d/%d", f.pct(t, a1), f.pct(t, a2))
	}
}

func TestAllocationOverAllocatedKeepsRealSum(t *testing.T) {
	f := newAlloc(t)
	// two 100% assignments inserted directly (legacy / imported data)
	f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	f.env.Assignment(t, f.emp, f.p2, 100, "2024-01-01", "")

	total, valid := f.monthly(t, "2024-03")
	if total != 200 || valid {
		t.Fatalf("monthly total=%d valid=%v, want 200/false", total, valid)
	}

	r := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/anomalies?month=2024-03", nil)
	want(t, r, 200)
	var res struct {
		Issues []struct {
			EmployeeID int    `json:"employee_id"`
			TotalPct   int    `json:"total_pct"`
			IssueType  string `json:"issue_type"`
		} `json:"issues"`
	}
	r.Decode(t, &res)
	found := false
	for _, is := range res.Issues {
		if is.EmployeeID == f.emp {
			found = true
			if is.TotalPct != 200 || is.IssueType != "over_allocated" {
				t.Fatalf("anomaly disagrees with monthly view: %+v", is)
			}
		}
	}
	if !found {
		t.Fatalf("over-allocated employee missing from anomalies: %s", r)
	}
}

// Regression: projects with NULL code must be joinable (COALESCE in repository queries).
func TestAllocationJoinProjectWithNullCode(t *testing.T) {
	f := newAlloc(t)
	nocode := f.env.Project(t, f.env.Client(t, "C2"), "NoCode", "")
	var isNull bool
	_ = f.env.Pool.QueryRow(context.Background(), `SELECT code IS NULL FROM projects WHERE id=$1`, nocode).Scan(&isNull)
	if !isNull {
		t.Fatal("fixture should have NULL code")
	}
	want(t, f.join(t, nocode, "2024-01-01", 100, nil), 201)
	want(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/assignments?employee_id="+itoa(f.emp), nil), 200)
	f.monthly(t, "2024-03")
}

func TestAllocationValidation400(t *testing.T) {
	f := newAlloc(t)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{"project_id": f.p1, "join_date": "2024-01-01"}), 400)
	want(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly", nil), 400)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{"employee_id": 99999, "project_id": f.p1, "join_date": "2024-01-01"}), 404)
}

type periodRow struct {
	EmployeeID     int  `json:"employee_id"`
	TotalPct       int  `json:"total_pct"`
	IsValid        bool `json:"is_valid"`
	Months         int  `json:"months"`
	AbnormalMonths []struct {
		Month    string `json:"month"`
		TotalPct int    `json:"total_pct"`
	} `json:"abnormal_months"`
	Projects []struct {
		ProjectID  int `json:"project_id"`
		Percentage int `json:"percentage"`
	} `json:"projects"`
}

func (f *allocFixture) period(t *testing.T, query string) periodRow {
	r := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?"+query, nil)
	want(t, r, 200)
	var rows []periodRow
	r.Decode(t, &rows)
	for _, row := range rows {
		if row.EmployeeID == f.emp {
			return row
		}
	}
	t.Fatalf("employee %d missing", f.emp)
	return periodRow{}
}

func TestAllocationRangeSingleMonthEquivalence(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	a := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?month=2024-03", nil)
	b := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?start_month=2024-03&end_month=2024-03", nil)
	c := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?month=2023-01&start_month=2024-03&end_month=2024-03", nil)
	want(t, a, 200)
	if string(a.Body) != string(b.Body) || string(a.Body) != string(c.Body) {
		t.Fatalf("single month differs:\n%s\n%s\n%s", a, b, c)
	}
}

func TestAllocationRangeSingleProjectValid(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	row := f.period(t, "start_month=2024-01&end_month=2024-06")
	if row.TotalPct != 100 || !row.IsValid || row.Months != 6 || len(row.AbnormalMonths) != 0 || len(row.Projects) != 1 || row.Projects[0].Percentage != 100 {
		t.Fatalf("%+v", row)
	}
}

func TestAllocationRangeParallelProjectJoinedMidPeriod(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 50, "2024-01-01", "")
	f.env.Assignment(t, f.emp, f.p2, 50, "2024-03-01", "")
	// Jan/Feb: the 50% p1 assignment is not shared yet; whatever the monthly view says is
	// the per-month truth, so compare the aggregate against single-month queries.
	var sum, pctP1, pctP2 int
	var bad []string
	for _, m := range []string{"2024-01", "2024-02", "2024-03", "2024-04"} {
		row := f.period(t, "month="+m)
		sum += row.TotalPct
		if row.TotalPct != 100 {
			bad = append(bad, m)
		}
		for _, p := range row.Projects {
			if p.ProjectID == f.p1 {
				pctP1 += p.Percentage
			} else {
				pctP2 += p.Percentage
			}
		}
	}
	row := f.period(t, "start_month=2024-01&end_month=2024-04")
	if row.Months != 4 || row.TotalPct != (2*sum+4)/8 || row.IsValid != (len(bad) == 0) || len(row.AbnormalMonths) != len(bad) {
		t.Fatalf("aggregate disagrees with months (sum=%d bad=%v): %+v", sum, bad, row)
	}
	for i, m := range bad {
		if row.AbnormalMonths[i].Month != m {
			t.Fatalf("abnormal months %+v want %v", row.AbnormalMonths, bad)
		}
	}
	for _, p := range row.Projects {
		w := (2*pctP1 + 4) / 8
		if p.ProjectID == f.p2 {
			w = (2*pctP2 + 4) / 8
		}
		if p.Percentage != w {
			t.Fatalf("project %d avg %d want %d", p.ProjectID, p.Percentage, w)
		}
	}
}

func TestAllocationRangeParallelRebalancedMidPeriod(t *testing.T) {
	f := newAlloc(t)
	// p1 alone at 100 in Jan-Feb; p2 joins 2024-03-01 via the API and rebalances to 50/50.
	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	a1 := idOf(r.Map(t))
	want(t, f.join(t, f.p2, "2024-03-01", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}}), 201)
	row := f.period(t, "start_month=2024-01&end_month=2024-04")
	// p1: (100+100+50+50)/4=75, p2: (0+0+50+50)/4=25, all months total 100
	if row.TotalPct != 100 || !row.IsValid || len(row.AbnormalMonths) != 0 || len(row.Projects) != 2 {
		t.Fatalf("%+v", row)
	}
	if row.Projects[0].ProjectID != f.p1 || row.Projects[0].Percentage != 75 || row.Projects[1].Percentage != 25 {
		t.Fatalf("%+v", row.Projects)
	}
}

func TestAllocationRangeOverAllocatedMonth(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	f.env.Assignment(t, f.emp, f.p2, 100, "2024-03-01", "2024-03-31")
	row := f.period(t, "start_month=2024-01&end_month=2024-04")
	if row.IsValid || len(row.AbnormalMonths) == 0 {
		t.Fatalf("%+v", row)
	}
	over := false
	for _, a := range row.AbnormalMonths {
		if a.Month == "2024-03" && a.TotalPct > 100 {
			over = true
		}
		if a.Month < "2024-03" {
			t.Fatalf("Jan/Feb must be normal: %+v", row.AbnormalMonths)
		}
	}
	if !over {
		t.Fatalf("over-allocated month not reported: %+v", row.AbnormalMonths)
	}

	r := f.env.Do(t, testutil.Admin, "GET", "/api/allocations/anomalies?start_month=2024-01&end_month=2024-04", nil)
	want(t, r, 200)
	var res struct {
		TotalEmployees int `json:"total_employees"`
		ValidCount     int `json:"valid_count"`
		InvalidCount   int `json:"invalid_count"`
		Issues         []struct {
			EmployeeID int    `json:"employee_id"`
			TotalPct   int    `json:"total_pct"`
			IssueType  string `json:"issue_type"`
			Message    string `json:"message"`
			Months     []struct {
				Month     string `json:"month"`
				TotalPct  int    `json:"total_pct"`
				IssueType string `json:"issue_type"`
			} `json:"months"`
		} `json:"issues"`
	}
	r.Decode(t, &res)
	if res.TotalEmployees != 1 || res.InvalidCount != 1 || res.ValidCount != 0 || len(res.Issues) != 1 {
		t.Fatalf("%s", r)
	}
	is := res.Issues[0]
	if is.EmployeeID != f.emp || is.IssueType != "over_allocated" || is.TotalPct != row.TotalPct || len(is.Months) != len(row.AbnormalMonths) {
		t.Fatalf("%+v", is)
	}
	found := false
	for _, m := range is.Months {
		if m.Month == "2024-03" && m.TotalPct > 100 && m.IssueType == "over_allocated" {
			found = true
		}
	}
	if !found {
		t.Fatalf("2024-03 missing from issue months: %+v", is)
	}
}

func TestAllocationRangeValidation400(t *testing.T) {
	f := newAlloc(t)
	f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	cases := []struct{ query, code string }{
		{"start_month=2024-01", "ALLOCATION_RANGE_REQUIRED"},
		{"end_month=2024-01", "ALLOCATION_RANGE_REQUIRED"},
		{"start_month=2024-1&end_month=2024-02", "ALLOCATION_RANGE_INVALID"},
		{"start_month=2024-05&end_month=2024-04", "ALLOCATION_RANGE_ORDER"},
		{"start_month=2024-01&end_month=2025-01", "ALLOCATION_RANGE_TOO_LONG"},
	}
	for _, path := range []string{"/api/allocations/monthly?", "/api/allocations/anomalies?"} {
		for _, c := range cases {
			wantErr(t, f.env.Do(t, testutil.Admin, "GET", path+c.query, nil), 400, c.code)
		}
	}
	want(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/monthly?start_month=2024-01&end_month=2024-12", nil), 200)
	want(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/anomalies?start_month=2024-01&end_month=2024-12", nil), 200)

	post := func(body map[string]any) *testutil.Resp {
		return f.env.Do(t, testutil.Admin, "POST", "/api/allocations/recalculate", body)
	}
	want(t, post(map[string]any{"month": "2024-03"}), 200)
	want(t, post(map[string]any{"start_month": "2024-01", "end_month": "2024-04"}), 200)
	want(t, post(map[string]any{"start_month": "2024-01"}), 400)
	want(t, post(map[string]any{"start_month": "2024-01", "end_month": "2025-01"}), 400)
	want(t, post(map[string]any{}), 400)
}

func TestAllocationProfileFieldsAndTrackingNotes(t *testing.T) {
	f := newAlloc(t)

	// 1. Create assignment with extended client-side profile fields
	r := f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id":          f.emp,
		"project_id":           f.p1,
		"role":                 "开发",
		"join_date":            "2024-01-01",
		"allocation_pct":       100,
		"project_level":        "mid",
		"external_employee_no": "WB2024001",
		"business_domain":      "计算巢",
		"client_contact":       "张接口",
		"mentor_name":          "李导师(杭州)",
		"notes":                "初始分配备注",
	})
	want(t, r, 201)
	created := r.Map(t)
	aid := idOf(created)
	if created["external_employee_no"] != "WB2024001" || created["business_domain"] != "计算巢" || created["mentor_name"] != "李导师(杭州)" {
		t.Fatalf("unexpected created profile fields: %+v", created)
	}

	// 2. Update assignment profile fields (and clear mentor_name with empty string)
	r = f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/assignments/"+itoa(aid), map[string]any{
		"role":                 "高级开发",
		"project_level":        "senior",
		"external_employee_no": "WB2024001-U",
		"business_domain":      "云原生",
		"client_contact":       "王主管",
		"mentor_name":          "",
	})
	want(t, r, 200)
	updated := r.Map(t)
	if updated["role"] != "高级开发" || updated["project_level"] != "senior" || updated["external_employee_no"] != "WB2024001-U" || updated["business_domain"] != "云原生" {
		t.Fatalf("unexpected updated profile fields: %+v", updated)
	}
	if updated["mentor_name"] != nil {
		t.Fatalf("expected cleared mentor_name to be nil, got %v", updated["mentor_name"])
	}

	// 2b. Create a project certification and verify ListAssignments attaches project_certifications
	r = f.env.Do(t, testutil.Admin, "POST", "/api/allocations/certifications", map[string]any{
		"employee_id":  f.emp,
		"project_id":   f.p1,
		"level":        "L2",
		"certified_at": "2024-02-01",
		"notes":        "通过项目L2认证",
	})
	want(t, r, 201)

	// 3. Create tracking notes (one normal, one pinned)
	r = f.env.Do(t, testutil.Admin, "POST", "/api/allocations/tracking-notes", map[string]any{
		"employee_id":   f.emp,
		"project_id":    f.p1,
		"assignment_id": aid,
		"category":      "certification",
		"event_date":    "2024-03-10",
		"content":       "20240310 准备 L1 认证答辩材料",
		"is_pinned":     false,
	})
	want(t, r, 201)
	note1ID := idOf(r.Map(t))

	r = f.env.Do(t, testutil.Admin, "POST", "/api/allocations/tracking-notes", map[string]any{
		"employee_id":   f.emp,
		"project_id":    f.p1,
		"assignment_id": aid,
		"category":      "level_up",
		"event_date":    "2024-04-01",
		"content":       "20240401 通过 L1 答辩，申请商务升档至高级",
		"is_pinned":     true,
	})
	want(t, r, 201)
	note2ID := idOf(r.Map(t))

	// 4. List tracking notes -> pinned note comes first
	r = f.env.Do(t, testutil.Admin, "GET", "/api/allocations/tracking-notes?assignment_id="+itoa(aid), nil)
	want(t, r, 200)
	var notes []struct {
		ID       int    `json:"id"`
		Category string `json:"category"`
		Content  string `json:"content"`
		IsPinned bool   `json:"is_pinned"`
	}
	r.Decode(t, &notes)
	if len(notes) != 2 || notes[0].ID != note2ID || !notes[0].IsPinned {
		t.Fatalf("expected 2 notes with pinned note first, got %+v", notes)
	}

	// 5. ListAssignments includes tracking_note_count, latest_tracking_note, and project_certifications
	r = f.env.Do(t, testutil.Admin, "GET", "/api/allocations/assignments?project_id="+itoa(f.p1), nil)
	want(t, r, 200)
	var listRes struct {
		Items []struct {
			ID                    int     `json:"id"`
			TrackingNoteCount     int     `json:"tracking_note_count"`
			LatestTrackingNote    *string `json:"latest_tracking_note"`
			PinnedTrackingNote    bool    `json:"pinned_tracking_note"`
			ProjectCertifications []struct {
				Level string `json:"level"`
			} `json:"project_certifications"`
		} `json:"items"`
	}
	r.Decode(t, &listRes)
	if len(listRes.Items) != 1 || listRes.Items[0].TrackingNoteCount != 2 || !listRes.Items[0].PinnedTrackingNote {
		t.Fatalf("unexpected assignment tracking summary: %+v", listRes.Items)
	}
	if len(listRes.Items) != 1 || len(listRes.Items[0].ProjectCertifications) != 1 || listRes.Items[0].ProjectCertifications[0].Level != "L2" {
		t.Fatalf("expected project_certifications with L2, got %+v", listRes.Items[0].ProjectCertifications)
	}
	if listRes.Items[0].LatestTrackingNote == nil || *listRes.Items[0].LatestTrackingNote != "20240401 通过 L1 答辩，申请商务升档至高级" {
		t.Fatalf("unexpected latest_tracking_note: %+v", listRes.Items[0].LatestTrackingNote)
	}

	// 6. Edit tracking note
	r = f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/tracking-notes/"+itoa(note1ID), map[string]any{
		"category":   "general",
		"event_date": "2024-03-15",
		"content":    "20240315 已完成 L1 初审",
		"is_pinned":  false,
	})
	want(t, r, 200)
	if got := r.Map(t)["content"]; got != "20240315 已完成 L1 初审" {
		t.Fatalf("expected updated note content, got %v", got)
	}

	// 7. Delete tracking note
	want(t, f.env.Do(t, testutil.Admin, "DELETE", "/api/allocations/tracking-notes/"+itoa(note2ID), nil), 200)
	r = f.env.Do(t, testutil.Admin, "GET", "/api/allocations/tracking-notes?assignment_id="+itoa(aid), nil)
	want(t, r, 200)
	r.Decode(t, &notes)
	if len(notes) != 1 || notes[0].ID != note1ID {
		t.Fatalf("expected only note1 remaining, got %+v", notes)
	}
}

