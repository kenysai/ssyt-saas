//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// memberRows reads the project member list, which is where the 岗位 / TL ordering comes from.
func memberRows(t *testing.T, f *allocFixture) []map[string]any {
	t.Helper()
	return listPage(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/assignments?project_id="+itoa(f.p1)+"&page_size=100", nil)).Items
}

func memberByID(t *testing.T, rows []map[string]any, id int) map[string]any {
	t.Helper()
	for _, row := range rows {
		if int(row["id"].(float64)) == id {
			return row
		}
	}
	t.Fatalf("assignment %d missing from the member list: %+v", id, rows)
	return nil
}

// TestAllocationMemberListCarriesTLAndPosition: the member list sorts by 岗位 and lifts the TL of a 岗位 to the top, so
// the list has to say both who is a TL and what each person's 岗位 is. The mark is per assignment: it can be set, read
// back, and cleared.
func TestAllocationMemberListCarriesTLAndPosition(t *testing.T) {
	f := newAlloc(t)
	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	aid := idOf(r.Map(t))
	f.env.Exec(t, `UPDATE employees SET position = '研发工程师' WHERE id = $1`, f.emp)

	if got := memberByID(t, memberRows(t, f), aid)["is_tl"]; got != false {
		t.Fatalf("a new member must not be a TL, got %v", got)
	}

	// the 岗位 travels with the member, so the list can group by it without a second call
	emp, _ := memberByID(t, memberRows(t, f), aid)["employee"].(map[string]any)
	if emp["position"] != "研发工程师" {
		t.Fatalf("expected the member's 岗位 on the row, got %v", emp["position"])
	}

	want(t, f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/assignments/"+itoa(aid), map[string]any{"is_tl": true}), 200)
	if got := memberByID(t, memberRows(t, f), aid)["is_tl"]; got != true {
		t.Fatalf("the mark did not survive the round trip, got %v", got)
	}

	// clearing it is a real update, not a missing field
	want(t, f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/assignments/"+itoa(aid), map[string]any{"is_tl": false}), 200)
	if got := memberByID(t, memberRows(t, f), aid)["is_tl"]; got != false {
		t.Fatalf("the mark was not cleared, got %v", got)
	}
}

// TestAllocationTLSurvivesSplit: rebalancing a share from a date on ends the period and opens a new one on the same
// project. The new row is the same person in the same 岗位, so it carries the mark — otherwise every rebalance would
// silently drop it while the person stayed the TL.
func TestAllocationTLSurvivesSplit(t *testing.T) {
	env := testutil.New(t)
	c := env.Client(t, "C")
	f := &allocFixture{env: env, emp: env.Employee(t, "E")}
	f.p1 = env.Project(t, c, "P1", "P1")
	f.p2 = env.Project(t, c, "P2", "P2")
	p3 := env.Project(t, c, "P3", "P3")

	r := f.join(t, f.p1, "2024-01-01", 100, nil)
	want(t, r, 201)
	a1 := idOf(r.Map(t))

	// a second project from the same day: both are running, so a later rebalance has to split them rather than
	// rewrite the months already worked
	r = f.join(t, f.p2, "2024-01-01", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}})
	want(t, r, 201)
	a2 := idOf(r.Map(t))

	want(t, f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/assignments/"+itoa(a1), map[string]any{"is_tl": true}), 200)

	// a third project takes its share from 2024-06-15 on, which splits p1 and p2 there
	r = f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.emp, "project_id": p3, "join_date": "2024-06-15", "allocation_pct": 40,
		"rebalance": []map[string]any{{"assignment_id": a1, "allocation_pct": 30}, {"assignment_id": a2, "allocation_pct": 30}},
	})
	want(t, r, 201)

	active := []map[string]any{}
	for _, row := range memberRows(t, f) {
		if row["status"] == "active" {
			active = append(active, row)
		}
	}
	if len(active) != 1 {
		t.Fatalf("expected one running period on p1 after the split, got %+v", active)
	}
	row := active[0]
	if got := row["join_date"]; got == nil || !strings.HasPrefix(got.(string), "2024-06-15") {
		t.Fatalf("expected the new period from 2024-06-15, got %v", got)
	}
	if row["is_tl"] != true {
		t.Fatalf("the TL mark did not survive the split: %+v", row)
	}
	if left := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE employee_id=$1 AND project_id=$2 AND status='left'`, f.emp, f.p1); left != 1 {
		t.Fatalf("expected the earlier period to be closed, got %d left rows", left)
	}
}
