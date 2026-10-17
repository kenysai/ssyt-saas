//go:build integration

package apitest

import (
	"context"
	"encoding/json"
	"testing"
	"unicode"

	"github.com/dgt-saas/backend/internal/testutil"
)

// errorMessage reads error.message of a failed response.
func errorMessage(t *testing.T, r *testutil.Resp) string {
	t.Helper()
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatalf("decode error body: %v (%s)", err, r)
	}
	return body.Error.Message
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// A request with a wrong date, percentage or month is the caller's mistake: 400 with a message the screen can show
// as it is (in Chinese), never 500 "server error". Nothing may be written.
func TestAllocationInvalidInputIs400InChinese(t *testing.T) {
	f := newAlloc(t)
	a := f.env.Assignment(t, f.emp, f.p1, 100, "2024-03-01", "")
	client := f.env.QueryInt(t, `SELECT client_id FROM projects WHERE id=$1`, f.p1)
	cert := f.env.QueryInt(t, `INSERT INTO employee_client_certifications (employee_id, client_id, level, certified_at)
		VALUES ($1,$2,'L1','2024-01-01') RETURNING id`, f.emp, client)
	other := f.env.Employee(t, "Other")

	fingerprint := func() string {
		var s string
		if err := f.env.Pool.QueryRow(context.Background(), `SELECT
			(SELECT COALESCE(md5(string_agg(a::text, ',' ORDER BY a.id)), '') FROM project_assignments a) || '/' ||
			(SELECT COALESCE(md5(string_agg(j::text, ',' ORDER BY j.id)), '') FROM allocation_adjustments j) || '/' ||
			(SELECT COALESCE(md5(string_agg(c::text, ',' ORDER BY c.id)), '') FROM employee_client_certifications c) || '/' ||
			(SELECT count(*) FROM employee_project_certifications) || '/' ||
			(SELECT count(*) FROM assignment_change_logs)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	put := "/api/allocations/assignments/" + itoa(a)
	cases := []struct {
		name, method, path string
		body               map[string]any
		message            string
	}{
		{"join: join_date not a date", "POST", "/api/allocations/assignments",
			map[string]any{"employee_id": other, "project_id": f.p1, "join_date": "2024/03/01"}, "加入日期格式不正确，应为 YYYY-MM-DD"},
		{"join: planned_leave not a date", "POST", "/api/allocations/assignments",
			map[string]any{"employee_id": other, "project_id": f.p1, "join_date": "2024-03-01", "planned_leave": "soon"}, "计划离开日期格式不正确，应为 YYYY-MM-DD"},
		{"leave: leave_date not a date", "POST", put + "/leave", map[string]any{"leave_date": "31.05.2024"}, "离开日期格式不正确，应为 YYYY-MM-DD"},
		{"leave: before the join date", "POST", put + "/leave", map[string]any{"leave_date": "2024-02-29"}, "离开日期不能早于加入日期"},
		{"update: allocation_pct over 100", "PUT", put, map[string]any{"allocation_pct": 101}, "占比必须在 0 到 100 之间"},
		{"update: allocation_pct below 0", "PUT", put, map[string]any{"allocation_pct": -5}, "占比必须在 0 到 100 之间"},
		{"update: planned_leave not a date", "PUT", put, map[string]any{"planned_leave": "not a date"}, "计划离开日期格式不正确，应为 YYYY-MM-DD"},
		{"adjust: adjusted_pct over 100", "POST", "/api/allocations/adjustments",
			map[string]any{"assignment_id": a, "month": "2024-04-01", "adjusted_pct": 101, "reason": "r"}, "调整后占比必须在 0 到 100 之间"},
		{"adjust: adjusted_pct below 0", "POST", "/api/allocations/adjustments",
			map[string]any{"assignment_id": a, "month": "2024-04-01", "adjusted_pct": -1, "reason": "r"}, "调整后占比必须在 0 到 100 之间"},
		{"adjust: month not a date", "POST", "/api/allocations/adjustments",
			map[string]any{"assignment_id": a, "month": "2024/04", "adjusted_pct": 50, "reason": "r"}, "调整月份格式不正确，应为 YYYY-MM-DD"},
		{"list adjustments: month", "GET", "/api/allocations/adjustments?month=2024/04", nil, "月份格式不正确，应为 YYYY-MM"},
		{"employee allocations: month", "GET", "/api/allocations/employee/" + itoa(f.emp) + "?month=April", nil, "月份格式不正确，应为 YYYY-MM"},
		{"project allocations: month", "GET", "/api/allocations/project/" + itoa(f.p1) + "?month=2024-13", nil, "月份格式不正确，应为 YYYY-MM"},
		{"unallocated: month", "GET", "/api/allocations/unallocated?month=x", nil, "月份格式不正确，应为 YYYY-MM"},
		{"project certification: certified_at", "POST", "/api/certifications",
			map[string]any{"employee_id": f.emp, "project_id": f.p1, "level": "L1", "certified_at": "yesterday"}, "认证日期格式不正确，应为 YYYY-MM-DD"},
		{"client certification: certified_at", "POST", "/api/client-certifications",
			map[string]any{"employee_id": f.emp, "client_id": client, "level": "L2", "certified_at": "2024-1-1"}, "认证日期格式不正确，应为 YYYY-MM-DD"},
		{"client certification update: certified_at", "PUT", "/api/client-certifications/" + itoa(cert),
			map[string]any{"certified_at": "01/01/2024"}, "认证日期格式不正确，应为 YYYY-MM-DD"},
	}
	before := fingerprint()
	for _, c := range cases {
		r := f.env.Do(t, testutil.Admin, c.method, c.path, c.body)
		if r.Status != 400 {
			t.Errorf("%s: want 400, got %s", c.name, r)
			continue
		}
		if msg := errorMessage(t, r); msg != c.message || !hasHan(msg) {
			t.Errorf("%s: message %q, want %q", c.name, msg, c.message)
		}
	}
	if after := fingerprint(); after != before {
		t.Fatal("a refused request must not change anything")
	}

	// the edges are valid: 0 and 100, and leaving on the join date itself
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/adjustments",
		map[string]any{"assignment_id": a, "month": "2024-04-01", "adjusted_pct": 0, "reason": "r"}), 201)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/adjustments",
		map[string]any{"assignment_id": a, "month": "2024-05-01", "adjusted_pct": 100, "reason": "r"}), 201)
	want(t, f.env.Do(t, testutil.Admin, "PUT", put, map[string]any{"allocation_pct": 100, "planned_leave": "2024-12-31"}), 200)
	want(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/employee/"+itoa(f.emp)+"?month=2024-03", nil), 200)
	want(t, f.env.Do(t, testutil.Admin, "POST", put+"/leave", map[string]any{"leave_date": "2024-03-01"}), 200)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND status='left' AND leave_date='2024-03-01'`, a); n != 1 {
		t.Fatal("leaving on the join date must be stored")
	}
}
