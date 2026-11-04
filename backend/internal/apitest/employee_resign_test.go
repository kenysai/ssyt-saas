//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// resignFixture is one employee on two running assignments who holds one asset.
type resignFixture struct {
	env    *testutil.Env
	emp    int
	p1, p2 int
	a1, a2 int
	asset  int
}

func newResign(t *testing.T) *resignFixture {
	env := testutil.New(t)
	c := env.Client(t, "C")
	f := &resignFixture{env: env, emp: env.Employee(t, "E")}
	f.p1 = env.Project(t, c, "P1", "P1")
	f.p2 = env.Project(t, c, "P2", "P2")
	f.a1 = env.Assignment(t, f.emp, f.p1, 60, "2024-01-01", "")
	f.a2 = env.Assignment(t, f.emp, f.p2, 40, "2024-06-01", "")
	f.asset = env.QueryInt(t, `INSERT INTO assets (name, asset_type, status, assigned_to) VALUES ('laptop','laptop','assigned',$1) RETURNING id`, f.emp)
	return f
}

func (f *resignFixture) resign(t *testing.T, body map[string]any) *testutil.Resp {
	return f.env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(f.emp)+"/resign", body)
}

func TestResignEndsAssignmentsAndReturnsAssetsInOneChange(t *testing.T) {
	f := newResign(t)
	want(t, f.resign(t, map[string]any{"resign_date": "2026-03-31", "reason": "personal", "return_assets": true}), 200)

	if n := f.env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND status = 'resigned' AND resign_date = '2026-03-31'`, f.emp); n != 1 {
		t.Fatal("the employee must be resigned on the given date")
	}
	// every running assignment ends on the resign date; none is left running
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE employee_id = $1 AND status = 'left' AND leave_date = '2026-03-31' AND deleted_at IS NULL`, f.emp); n != 2 {
		t.Fatalf("assignments ended on the resign date: %d, want 2", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE employee_id = $1 AND status <> 'left' AND deleted_at IS NULL`, f.emp); n != 0 {
		t.Fatalf("a resigned employee still has %d running assignments", n)
	}
	// the history says so: one leave row per assignment, all of one batch
	if n := f.env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs WHERE employee_id = $1 AND action = 'leave' AND effective_date = '2026-03-31'`, f.emp); n != 2 {
		t.Fatalf("leave log rows: %d, want 2", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(DISTINCT batch_id) FROM assignment_change_logs WHERE employee_id = $1 AND action = 'leave' AND batch_id IS NOT NULL`, f.emp); n != 1 {
		t.Fatalf("the leave rows of one resignation must share one batch, got %d batches", n)
	}
	// the asset is back in stock, with its lifecycle event
	if n := f.env.QueryInt(t, `SELECT count(*) FROM assets WHERE id = $1 AND status = 'in_stock' AND assigned_to IS NULL`, f.asset); n != 1 {
		t.Fatal("the asset must be returned to stock")
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM asset_lifecycle_events WHERE asset_id = $1 AND event_type = 'unassign'`, f.asset); n != 1 {
		t.Fatalf("unassign events: %d, want 1", n)
	}
}

func TestResignKeepsTheAssetWhenItIsNotReturned(t *testing.T) {
	f := newResign(t)
	want(t, f.resign(t, map[string]any{"resign_date": "2026-03-31", "return_assets": false}), 200)

	// assignments always end; only the asset is optional (the laptop may not be back yet)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE employee_id = $1 AND status = 'left'`, f.emp); n != 2 {
		t.Fatalf("assignments ended: %d, want 2", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM assets WHERE id = $1 AND status = 'assigned' AND assigned_to = $2`, f.asset, f.emp); n != 1 {
		t.Fatal("an asset that was not returned must stay with the employee")
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM asset_lifecycle_events WHERE asset_id = $1 AND event_type = 'unassign'`, f.asset); n != 0 {
		t.Fatal("no unassign event for an asset that was not returned")
	}
}

func TestResignIsRefusedWhileAnAssignmentStartsAfterTheResignDate(t *testing.T) {
	f := newResign(t)
	future := f.env.Assignment(t, f.emp, f.p1, 0, "2026-05-01", "")

	r := f.resign(t, map[string]any{"resign_date": "2026-03-31", "return_assets": true})
	want(t, r, 409)
	if !strings.Contains(r.String(), "EMPLOYEE_RESIGN_FUTURE_ASSIGNMENT") {
		t.Fatalf("want code EMPLOYEE_RESIGN_FUTURE_ASSIGNMENT, got %s", r.String())
	}

	// a refused resignation changes nothing at all
	if n := f.env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND status = 'active' AND resign_date IS NULL`, f.emp); n != 1 {
		t.Fatal("a refused resignation must leave the employee active")
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id IN ($1, $2, $3) AND status <> 'left'`, f.a1, f.a2, future); n != 3 {
		t.Fatal("a refused resignation must not end any assignment")
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM assets WHERE id = $1 AND status = 'assigned'`, f.asset); n != 1 {
		t.Fatal("a refused resignation must not return the asset")
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs WHERE employee_id = $1 AND action = 'leave'`, f.emp); n != 0 {
		t.Fatal("a refused resignation must write no history")
	}
}
