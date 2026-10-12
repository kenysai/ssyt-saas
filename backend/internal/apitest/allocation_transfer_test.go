//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func (f *allocFixture) transfer(t *testing.T, who testutil.Identity, assignment int, body map[string]any) *testutil.Resp {
	t.Helper()
	return f.env.Do(t, who, "POST", "/api/allocations/assignments/"+itoa(assignment)+"/transfer", body)
}

// shares returns the person's percentage per project for one month, as the allocation view shows it.
func (f *allocFixture) shares(t *testing.T, month string) (map[int]int, periodRow) {
	t.Helper()
	row := f.period(t, "start_month="+month+"&end_month="+month)
	out := map[int]int{}
	for _, p := range row.Projects {
		out[p.ProjectID] = p.Percentage
	}
	return out, row
}

type assignmentRow struct {
	ID, Project, Pct  int
	Status, Join, End string
}

// rows returns all of the person's assignments (withdrawn ones excluded), oldest first.
func (f *allocFixture) rows(t *testing.T) []assignmentRow {
	t.Helper()
	r, err := f.env.Pool.Query(context.Background(), `
		SELECT id, project_id, allocation_pct, status, join_date::text, COALESCE(leave_date::text, '')
		FROM project_assignments WHERE employee_id=$1 AND deleted_at IS NULL ORDER BY id`, f.emp)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var out []assignmentRow
	for r.Next() {
		var a assignmentRow
		if err := r.Scan(&a.ID, &a.Project, &a.Pct, &a.Status, &a.Join, &a.End); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func TestTransferWholeAssignment(t *testing.T) {
	f := newAlloc(t)
	a1 := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")

	r := f.transfer(t, testutil.Admin, a1, map[string]any{"target_project_id": f.p2, "effective_date": "2024-03-01"})
	want(t, r, 200)
	res := r.Map(t)
	if res["remaining"] != nil {
		t.Fatalf("a whole transfer leaves nothing behind: %v", res["remaining"])
	}
	if to := res["to"].(map[string]any); int(to["project_id"].(float64)) != f.p2 || to["allocation_pct"] != 100.0 || to["status"] != "active" {
		t.Fatalf("to: %v", to)
	}

	// the old one ends on the effective date (the first day it no longer counts), the new one starts on it
	rows := f.rows(t)
	if len(rows) != 2 ||
		rows[0] != (assignmentRow{a1, f.p1, 100, "left", "2024-01-01", "2024-03-01"}) ||
		rows[1].Project != f.p2 || rows[1].Pct != 100 || rows[1].Status != "active" || rows[1].Join != "2024-03-01" || rows[1].End != "" {
		t.Fatalf("rows: %+v", rows)
	}

	// no day is lost or counted twice: Feb is all P1, Mar is all P2
	if s, row := f.shares(t, "2024-02"); len(s) != 1 || s[f.p1] != 100 || !row.IsValid {
		t.Fatalf("Feb: %v %+v", s, row)
	}
	if s, row := f.shares(t, "2024-03"); len(s) != 1 || s[f.p2] != 100 || !row.IsValid {
		t.Fatalf("Mar: %v %+v", s, row)
	}
}

func TestTransferPartOfTheShare(t *testing.T) {
	f := newAlloc(t)
	a1 := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")

	r := f.transfer(t, testutil.Admin, a1, map[string]any{"target_project_id": f.p2, "effective_date": "2024-03-01", "allocation_pct": 40, "role": "QA"})
	want(t, r, 200)
	res := r.Map(t)
	if rem := res["remaining"].(map[string]any); rem["allocation_pct"] != 60.0 || rem["status"] != "active" {
		t.Fatalf("remaining: %v", res["remaining"])
	}

	rows := f.rows(t)
	if len(rows) != 3 ||
		rows[0] != (assignmentRow{a1, f.p1, 100, "left", "2024-01-01", "2024-03-01"}) || // earlier months keep what they were
		rows[1].Project != f.p1 || rows[1].Pct != 60 || rows[1].Join != "2024-03-01" || rows[1].Status != "active" ||
		rows[2].Project != f.p2 || rows[2].Pct != 40 || rows[2].Join != "2024-03-01" || rows[2].Status != "active" {
		t.Fatalf("rows: %+v", rows)
	}
	var role string
	f.env.Pool.QueryRow(context.Background(), `SELECT COALESCE(role,'') FROM project_assignments WHERE id=$1`, rows[2].ID).Scan(&role)
	if role != "QA" {
		t.Fatalf("role on the new project: %q", role)
	}

	if s, _ := f.shares(t, "2024-02"); len(s) != 1 || s[f.p1] != 100 {
		t.Fatalf("Feb must stay as it was: %v", s)
	}
	if s, row := f.shares(t, "2024-03"); len(s) != 2 || s[f.p1] != 60 || s[f.p2] != 40 || row.TotalPct != 100 || !row.IsValid {
		t.Fatalf("Mar: %v %+v", s, row)
	}

	// the old assignment is over: it cannot be moved again, and the person cannot be added to P1 a second time
	want(t, f.transfer(t, testutil.Admin, a1, map[string]any{"target_project_id": f.p2, "effective_date": "2024-04-01"}), 400)
	// ... even with a perfectly valid split of the shares, so only the "already on this project" rule can refuse it
	dup := f.join(t, f.p1, "2024-06-01", 30, []map[string]any{
		{"assignment_id": rows[1].ID, "allocation_pct": 40}, {"assignment_id": rows[2].ID, "allocation_pct": 30},
	})
	want(t, dup, 400)
	if len(f.rows(t)) != 3 {
		t.Fatalf("a refused join created a row: %+v", f.rows(t))
	}
}

func TestTransferKeepsParallelTotal(t *testing.T) {
	f := newAlloc(t)
	p3 := f.env.Project(t, f.env.Client(t, "C3"), "P3", "P3")
	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	a1 := idOf(r.Map(t))
	r = f.join(t, p3, "2024-02-01", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}})
	want(t, r, 201)
	a3 := idOf(r.Map(t))

	// the P1 half moves to P2: the new one takes over exactly that half, so nobody needs rebalancing
	want(t, f.transfer(t, testutil.Admin, a1, map[string]any{"target_project_id": f.p2, "effective_date": "2024-04-01"}), 200)
	if s, row := f.shares(t, "2024-03"); s[f.p1] != 50 || s[p3] != 50 || row.TotalPct != 100 {
		t.Fatalf("Mar: %v %+v", s, row)
	}
	if s, row := f.shares(t, "2024-04"); s[f.p2] != 50 || s[p3] != 50 || s[f.p1] != 0 || row.TotalPct != 100 || !row.IsValid {
		t.Fatalf("Apr: %v %+v", s, row)
	}
	if f.pct(t, a3) != 50 {
		t.Fatalf("the parallel assignment was touched: %d", f.pct(t, a3))
	}
}

func TestTransferValidation(t *testing.T) {
	f := newAlloc(t)
	a1 := f.env.Assignment(t, f.emp, f.p1, 100, "2024-02-01", "")
	body := func(over map[string]any) map[string]any {
		b := map[string]any{"target_project_id": f.p2, "effective_date": "2024-03-01"}
		for k, v := range over {
			b[k] = v
		}
		return b
	}
	for name, c := range map[string]struct {
		body   map[string]any
		status int
	}{
		"no target":               {map[string]any{"effective_date": "2024-03-01"}, 400},
		"no date":                 {map[string]any{"target_project_id": f.p2}, 400},
		"bad date":                {body(map[string]any{"effective_date": "03/01/2024"}), 400},
		"same project":            {body(map[string]any{"target_project_id": f.p1}), 400},
		"on the join date":        {body(map[string]any{"effective_date": "2024-02-01"}), 400},
		"before the join date":    {body(map[string]any{"effective_date": "2024-01-15"}), 400},
		"more than the own share": {body(map[string]any{"allocation_pct": 101}), 400},
		"negative share":          {body(map[string]any{"allocation_pct": -5}), 400},
		"unknown project":         {body(map[string]any{"target_project_id": 999999}), 404},
		"bad planned leave":       {body(map[string]any{"planned_leave": "soon"}), 400},
	} {
		if r := f.transfer(t, testutil.Admin, a1, c.body); r.Status != c.status {
			t.Fatalf("%s: want %d, got %s", name, c.status, r)
		}
	}
	want(t, f.transfer(t, testutil.Admin, 999999, body(nil)), 404)
	// nothing above changed anything
	if rows := f.rows(t); len(rows) != 1 || rows[0].Status != "active" || rows[0].End != "" {
		t.Fatalf("a refused transfer changed data: %+v", rows)
	}

	// already on the target project (in parallel): refused
	f2 := newAlloc(t)
	b1 := f2.env.Assignment(t, f2.emp, f2.p1, 100, "2024-01-01", "")
	r := f2.join(t, f2.p2, "2024-02-01", 50, []map[string]any{{"assignment_id": b1, "allocation_pct": 50}})
	want(t, r, 201)
	want(t, f2.transfer(t, testutil.Admin, b1, map[string]any{"target_project_id": f2.p2, "effective_date": "2024-04-01"}), 400)

	// a period that has ended on the target and shares days with the new one: refused, naming it
	f3 := newAlloc(t)
	c1 := f3.env.Assignment(t, f3.emp, f3.p1, 100, "2024-02-01", "")
	ended := f3.env.Assignment(t, f3.emp, f3.p2, 100, "2023-06-01", "2024-04-01")
	f3.env.Exec(t, `UPDATE project_assignments SET status='left' WHERE id=$1`, ended) // as LeaveProject leaves it
	r = f3.transfer(t, testutil.Admin, c1, map[string]any{"target_project_id": f3.p2, "effective_date": "2024-03-01"})
	want(t, r, 409)

	// an assignment that already ended cannot be moved
	f4 := newAlloc(t)
	d1 := f4.env.Assignment(t, f4.emp, f4.p1, 100, "2024-01-01", "2024-02-15")
	f4.env.Exec(t, `UPDATE project_assignments SET status='left' WHERE id=$1`, d1)
	want(t, f4.transfer(t, testutil.Admin, d1, map[string]any{"target_project_id": f4.p2, "effective_date": "2024-03-01"}), 400)

	// one with a planned leave date on or before the effective date has nothing left to move
	f5 := newAlloc(t)
	e1 := f5.env.Assignment(t, f5.emp, f5.p1, 100, "2024-01-01", "")
	f5.env.Exec(t, `UPDATE project_assignments SET planned_leave='2024-03-01' WHERE id=$1`, e1)
	want(t, f5.transfer(t, testutil.Admin, e1, map[string]any{"target_project_id": f5.p2, "effective_date": "2024-03-01"}), 400)
}

func TestTransferPermissionsAndScope(t *testing.T) {
	f := newScopeFixture(t)
	other := f.env.Project(t, f.env.Client(t, "C2"), "P2", "P2")
	body := map[string]any{"target_project_id": other, "effective_date": "2024-03-01"}
	path := func(id int) string { return "/api/allocations/assignments/" + itoa(id) + "/transfer" }

	want(t, f.env.Do(t, testutil.Anonymous, "POST", path(f.aMe), body), 401)
	want(t, f.env.Do(t, testutil.User("t-none"), "POST", path(f.aMe), body), 403)

	// someone outside the scoped user's departments is treated as not existing, and is left untouched
	want(t, f.env.Do(t, f.scoped, "POST", path(f.aSib), body), 404)
	want(t, f.env.Do(t, f.scoped, "POST", path(f.aRoot), body), 404)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id IN ($1,$2) AND status='active'`, f.aSib, f.aRoot); n != 2 {
		t.Fatalf("out-of-scope assignments were changed")
	}

	// their own department, including sub-departments, works
	want(t, f.env.Do(t, f.scoped, "POST", path(f.aMe), body), 200)
	want(t, f.env.Do(t, f.scoped, "POST", path(f.aSub), body), 200)
}
