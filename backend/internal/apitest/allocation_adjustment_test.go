//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func (f *allocFixture) adjust(t *testing.T, who testutil.Identity, assignment int, pct int) *testutil.Resp {
	return f.env.Do(t, who, "POST", "/api/allocations/adjustments", map[string]any{
		"assignment_id": assignment, "month": "2024-03-15", "adjusted_pct": pct, "reason": "customer asked"})
}

func (f *allocFixture) approve(t *testing.T, who testutil.Identity, adjustment int) *testutil.Resp {
	return f.env.Do(t, who, "POST", "/api/allocations/adjustments/"+itoa(adjustment)+"/approve", nil)
}

// The adjustment records who made it: the logged-in user, not a placeholder.
func TestAdjustmentRecordsWhoCreatedIt(t *testing.T) {
	f := newAlloc(t)
	a := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")

	r := f.adjust(t, testutil.User("t-full"), a, 50)
	want(t, r, 201)
	var by string
	if err := f.env.Pool.QueryRow(context.Background(), `SELECT created_by FROM allocation_adjustments WHERE id=$1`, idOf(r.Map(t))).Scan(&by); err != nil {
		t.Fatal(err)
	}
	if by != "t-full" {
		t.Fatalf("created_by = %q, want the user id t-full", by)
	}
	r = f.adjust(t, testutil.Admin, a, 60)
	want(t, r, 201)
	if err := f.env.Pool.QueryRow(context.Background(), `SELECT created_by FROM allocation_adjustments WHERE id=$1`, idOf(r.Map(t))).Scan(&by); err != nil {
		t.Fatal(err)
	}
	if by != "dev_user" {
		t.Fatalf("created_by = %q, want dev_user", by)
	}
}

// Approving worked for nobody: the handler read the user id as an int, the middleware stores a string.
func TestAdjustmentApprove(t *testing.T) {
	f := newAlloc(t)
	a := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	adj := idOf(f.adjust(t, testutil.Admin, a, 50).Map(t))

	want(t, f.approve(t, testutil.Anonymous, adj), 401)
	want(t, f.approve(t, testutil.User("t-none"), adj), 403)
	want(t, f.approve(t, testutil.Admin, 99999), 404)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/adjustments/abc/approve", nil), 400)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM allocation_adjustments WHERE approved_at IS NOT NULL`); n != 0 {
		t.Fatal("a refused approval must change nothing")
	}

	// a user linked to an employee is recorded as that employee
	approver := f.env.CreateUser(t, "u-approver", f.emp, "t_full")
	want(t, f.approve(t, approver, adj), 204)
	var by *int
	if err := f.env.Pool.QueryRow(context.Background(),
		`SELECT approved_by FROM allocation_adjustments WHERE id=$1 AND approved_at IS NOT NULL`, adj).Scan(&by); err != nil {
		t.Fatalf("the adjustment must be approved: %v", err)
	}
	if by == nil || *by != f.emp {
		t.Fatalf("approved_by = %v, want employee %d", by, f.emp)
	}
	// approving again is a conflict and keeps the first approval
	want(t, f.approve(t, testutil.Admin, adj), 409)
	var still *int
	f.env.Pool.QueryRow(context.Background(), `SELECT approved_by FROM allocation_adjustments WHERE id=$1`, adj).Scan(&still)
	if still == nil || *still != f.emp {
		t.Fatalf("a second approval must not replace the first: %v", still)
	}

	// an account with no employee (the dev admin) can approve too; approved_by stays empty
	adj2 := idOf(f.adjust(t, testutil.Admin, a, 70).Map(t))
	want(t, f.approve(t, testutil.Admin, adj2), 204)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM allocation_adjustments WHERE id=$1 AND approved_at IS NOT NULL AND approved_by IS NULL`, adj2); n != 1 {
		t.Fatal("an approval without an employee must be stored with approved_by NULL")
	}
}
