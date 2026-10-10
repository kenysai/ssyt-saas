//go:build integration

package apitest

import (
	"encoding/json"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// An assignment that has already ended still counts for the days it covered. Adding a new one that
// shares days with it used to go through at 100%: the person then showed more than 100% for those months.
func TestJoinRefusedWhenItOverlapsAnAssignmentThatAlreadyEnded(t *testing.T) {
	f := newAlloc(t)
	first := idOf(f.join(t, f.p1, "2026-01-01", 100, nil).Map(t))
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments/"+itoa(first)+"/leave", map[string]any{"leave_date": "2026-10-10"}), 200)

	// backdated onto the ended stint: 409, with the facts for the screen, and nothing stored
	r := f.join(t, f.p2, "2025-08-01", 100, nil)
	want(t, r, 409)
	var body struct {
		Error struct {
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	d := body.Error.Details
	if d["reason"] != "overlaps_ended_assignment" || d["project"] != "P1" || d["join_date"] != "2026-01-01" || d["end_date"] != "2026-10-10" {
		t.Fatalf("details: %v", d)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE project_id=$1`, f.p2); n != 0 {
		t.Fatalf("a refused join must store nothing, found %d", n)
	}

	// starting before the ended stint and running into it is also an overlap
	want(t, f.join(t, f.p2, "2025-12-01", 100, nil), 409)
	// a planned end that stops before the stint starts is not
	r = f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.emp, "project_id": f.p2, "join_date": "2025-08-01", "planned_leave": "2026-01-01", "allocation_pct": 100})
	want(t, r, 201)
}

// Moving a person from one project to the next, the new one starting the day the old one ends, is not an overlap.
func TestJoinOnTheDayAnAssignmentEndedIsAllowed(t *testing.T) {
	f := newAlloc(t)
	first := idOf(f.join(t, f.p1, "2026-01-01", 100, nil).Map(t))
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments/"+itoa(first)+"/leave", map[string]any{"leave_date": "2026-10-10"}), 200)
	want(t, f.join(t, f.p2, "2026-10-10", 100, nil), 201)
	if total, valid := f.monthly(t, "2026-11"); total != 100 || !valid {
		t.Fatalf("November total=%d valid=%v, want 100/true", total, valid)
	}
}
