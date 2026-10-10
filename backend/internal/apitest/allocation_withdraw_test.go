//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func (f *allocFixture) withdraw(t *testing.T, who testutil.Identity, id int, reason string) *testutil.Resp {
	return f.env.Do(t, who, "POST", "/api/allocations/assignments/"+itoa(id)+"/withdraw", map[string]any{"reason": reason})
}

func TestWithdrawPermissions(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2026-01-01", 100, nil).Map(t))
	pm := f.env.CreateUser(t, "u-pm", 0, "project_manager")

	want(t, f.withdraw(t, testutil.Anonymous, a, "mistake"), 401)
	want(t, f.withdraw(t, testutil.User("t-none"), a, "mistake"), 403)
	// t-full may edit allocations (leave a project) but was not given the right to withdraw
	want(t, f.withdraw(t, testutil.User("t-full"), a, "mistake"), 403)
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND deleted_at IS NULL`, a); n != 1 {
		t.Fatal("a refused withdrawal must change nothing")
	}
	// the migration gave the right to the roles that could already edit: a project manager can
	want(t, f.withdraw(t, pm, a, "mistake"), 200)
}

func TestWithdrawRemovesTheAssignmentAndKeepsTheRecord(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))

	want(t, f.withdraw(t, testutil.Admin, a, "   "), 400) // a reason is required
	want(t, f.withdraw(t, testutil.Admin, a, strings.Repeat("x", 501)), 400)
	want(t, f.withdraw(t, testutil.Admin, 99999, "mistake"), 404)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments/abc/withdraw", map[string]any{"reason": "x"}), 400)

	if total, _ := f.monthly(t, "2024-03"); total != 100 {
		t.Fatalf("before: total %d", total)
	}
	r := f.withdraw(t, testutil.Admin, a, " entered on the wrong project ")
	want(t, r, 200)
	if m := r.Map(t); m["employee_id"] != float64(f.emp) || m["rebalance_needed"] != false {
		t.Fatalf("result: %v", m)
	}

	// it counts for no month any more, is gone from the lists, and the record says who and why
	if total, _ := f.monthly(t, "2024-03"); total != 0 {
		t.Fatalf("a withdrawn assignment must not count, total %d", total)
	}
	list := listPage(t, f.env.Do(t, testutil.Admin, "GET", "/api/allocations/assignments?employee_id="+itoa(f.emp), nil))
	if len(list.Items) != 0 {
		t.Fatalf("a withdrawn assignment must not be listed: %v", list.Items)
	}
	var by, why string
	if err := f.env.Pool.QueryRow(context.Background(),
		`SELECT withdrawn_by, withdrawn_reason FROM project_assignments WHERE id=$1 AND deleted_at IS NOT NULL`, a).Scan(&by, &why); err != nil {
		t.Fatalf("the withdrawn row must stay on record: %v", err)
	}
	if by != "dev_user" || why != "entered on the wrong project" {
		t.Fatalf("withdrawn_by=%q withdrawn_reason=%q", by, why)
	}
	want(t, f.withdraw(t, testutil.Admin, a, "again"), 404) // already gone
}

func TestWithdrawSaysWhenTheRestNoLongerTotals100(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2026-01-01", 100, nil).Map(t))
	b := idOf(f.join(t, f.p2, "2026-03-01", 40, []map[string]any{{"assignment_id": a, "allocation_pct": 60}}).Map(t))
	if f.pct(t, a) != 60 || f.pct(t, b) != 40 {
		t.Fatalf("setup shares: %d/%d", f.pct(t, a), f.pct(t, b))
	}
	// taking b back leaves a at 60 over the days they shared
	r := f.withdraw(t, testutil.Admin, b, "mistake")
	want(t, r, 200)
	if r.Map(t)["rebalance_needed"] != true {
		t.Fatalf("a at 60%% alone needs rebalancing: %v", r.Map(t))
	}
}

// The case that came up in production: a person was put on the wrong project, the wrong one was
// ended, and the right one added back to a date inside the wrong one's stint.
func TestWithdrawingTheWrongStintLetsTheRightOneBeAdded(t *testing.T) {
	f := newAlloc(t)
	wrong := idOf(f.join(t, f.p1, "2026-01-01", 100, nil).Map(t))
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments/"+itoa(wrong)+"/leave", map[string]any{"leave_date": "2026-10-10"}), 200)

	want(t, f.join(t, f.p2, "2025-08-01", 100, nil), 409) // the guard stops it

	want(t, f.withdraw(t, testutil.Admin, wrong, "assigned to the wrong project"), 200)
	want(t, f.join(t, f.p2, "2025-08-01", 100, nil), 201)
	for _, month := range []string{"2025-09", "2026-03", "2026-10"} {
		if total, valid := f.monthly(t, month); total != 100 || !valid {
			t.Fatalf("%s: total=%d valid=%v, want 100/true", month, total, valid)
		}
	}
}
