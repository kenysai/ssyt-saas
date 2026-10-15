//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const backfillMarker = "-- ==== backfill ===="

// runBackfill runs the backfill part of the migration (everything after the marker line) on its own.
func runBackfill(t *testing.T, env *testutil.Env) {
	t.Helper()
	sql := testutil.ReadMigration(t, "*_assignment_change_logs.up.sql")
	i := strings.Index(sql, backfillMarker)
	if i < 0 {
		t.Fatalf("the migration lost its %q marker", backfillMarker)
	}
	if _, err := env.Pool.Exec(context.Background(), sql[i+len(backfillMarker):]); err != nil {
		t.Fatalf("backfill: %v", err)
	}
}

// Rows that existed before the log did are rebuilt from the tables, once, and marked as such.
func TestChangeLogBackfill(t *testing.T) {
	f := newAlloc(t)
	env := f.env
	approverEmp := env.Employee(t, "Approver")
	env.Exec(t, `UPDATE users SET name='Test Full' WHERE id='t-full'`)

	ins := func(status, join, leave, created, updated string, deleted, withdrawnBy, withdrawnReason any, project int) int {
		return env.QueryInt(t, `INSERT INTO project_assignments (employee_id, project_id, role, status, join_date, leave_date, allocation_pct,
				notes, created_at, updated_at, deleted_at, withdrawn_by, withdrawn_reason)
			VALUES ($1,$2,'dev',$3,$4,NULLIF($5,'')::date,60,'n',$6::timestamp,$7::timestamp,$8::timestamp,$9,$10) RETURNING id`,
			f.emp, project, status, join, leave, created, updated, deleted, withdrawnBy, withdrawnReason)
	}
	a1 := ins("active", "2024-01-01", "", "2024-01-02 03:04:05", "2024-01-02 03:04:05", nil, nil, nil, f.p1)
	a2 := ins("left", "2024-01-01", "2024-06-30", "2024-01-02 03:04:05", "2024-07-01 09:00:00", nil, nil, nil, f.p2)
	a3 := ins("active", "2024-02-01", "", "2024-02-02 00:00:00", "2024-03-01 00:00:00", "2024-03-01 00:00:00", "t-full", "entered twice", f.p1)
	a4 := ins("active", "2024-02-01", "", "2024-02-02 00:00:00", "2024-03-01 00:00:00", "2024-03-01 00:00:00", nil, nil, f.p2)
	a5 := ins("left", "2024-02-01", "2024-02-20", "2024-02-02 00:00:00", "2024-03-01 00:00:00", "2024-03-01 00:00:00", "t-full", "oops", f.p1)
	j1 := env.QueryInt(t, `INSERT INTO allocation_adjustments (assignment_id, employee_id, project_id, month, original_pct, adjusted_pct, reason, created_by, created_at)
		VALUES ($1,$2,$3,'2024-03-01',60,40,'before the fix','system','2024-03-05 10:00:00') RETURNING id`, a1, f.emp, f.p1)
	j2 := env.QueryInt(t, `INSERT INTO allocation_adjustments (assignment_id, employee_id, project_id, month, original_pct, adjusted_pct, reason, created_by,
			created_at, approved_by, approved_at)
		VALUES ($1,$2,$3,'2024-04-01',60,50,'agreed','t-full','2024-04-05 10:00:00',$4,'2024-04-06 11:00:00') RETURNING id`, a1, f.emp, f.p1, approverEmp)

	runBackfill(t, env)
	counts := func() map[string]int {
		out := map[string]int{}
		for _, l := range f.logs(t, "source = 'backfill'") {
			out[l.Action]++
		}
		return out
	}
	got := counts()
	for action, n := range map[string]int{"join": 5, "leave": 1, "withdraw": 3, "adjustment_create": 2, "adjustment_approve": 1} {
		if got[action] != n {
			t.Fatalf("backfilled %s rows: got %d, want %d (all: %v)", action, got[action], n, got)
		}
	}
	if len(got) != 5 {
		t.Fatalf("unexpected actions: %v", got)
	}
	by := func(key string) logRow {
		t.Helper()
		rows := f.logs(t, "backfill_key = $1", key)
		if len(rows) != 1 || rows[0].Source != "backfill" {
			t.Fatalf("%s: %+v", key, rows)
		}
		return rows[0]
	}

	j := by("a:" + itoa(a1) + ":join")
	if str(j.Effective) != "2024-01-01" || j.OperatorID != nil || j.OperatorName != nil || str(j.ProjectName) != "P1" || j.EmployeeName != "E" ||
		j.After["allocation_pct"] != float64(60) || j.After["role"] != "dev" || j.After["notes"] != "n" || j.Before != nil {
		t.Fatalf("join: %+v", j)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs WHERE backfill_key=$1 AND occurred_at = '2024-01-02 03:04:05'::timestamp::timestamptz`, "a:"+itoa(a1)+":join"); n != 1 {
		t.Fatal("a join happened when the row was created")
	}
	l := by("a:" + itoa(a2) + ":leave")
	if str(l.Effective) != "2024-06-30" || l.After["status"] != "left" || l.After["leave_date"] != "2024-06-30" || str(l.ProjectName) != "P2" {
		t.Fatalf("leave: %+v", l)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs WHERE backfill_key=$1`, "a:"+itoa(a5)+":leave"); n != 0 {
		t.Fatal("a withdrawn assignment was not left, it never existed: no leave row")
	}
	w := by("a:" + itoa(a3) + ":withdraw")
	if str(w.OperatorID) != "t-full" || str(w.OperatorName) != "Test Full" || str(w.Remark) != "entered twice" || w.Before["allocation_pct"] != float64(60) || w.Before["join_date"] != "2024-02-01" {
		t.Fatalf("withdraw: %+v", w)
	}
	if w4 := by("a:" + itoa(a4) + ":withdraw"); w4.OperatorID != nil || w4.OperatorName != nil || w4.Remark != nil {
		t.Fatalf("a withdrawal from before the reason was kept has no operator or remark: %+v", w4)
	}
	c1 := by("adj:" + itoa(j1) + ":create")
	if c1.OperatorID != nil || c1.OperatorName != nil || str(c1.Remark) != "before the fix" || c1.Before["pct"] != float64(60) || c1.After["pct"] != float64(40) ||
		c1.After["month"] != "2024-03" || c1.After["adjustment_id"] != float64(j1) || str(c1.Effective) != "2024-03-01" {
		t.Fatalf("a 'system' creator is an unknown one: %+v", c1)
	}
	c2 := by("adj:" + itoa(j2) + ":create")
	if str(c2.OperatorID) != "t-full" || str(c2.OperatorName) != "Test Full" {
		t.Fatalf("create by a user: %+v", c2)
	}
	ap := by("adj:" + itoa(j2) + ":approve")
	if str(ap.OperatorName) != "Approver" || ap.Before["approved"] != false || ap.After["approved"] != true || str(ap.Effective) != "2024-04-01" {
		t.Fatalf("approve: %+v", ap)
	}

	// running it again changes nothing; and a row written live in between is left alone
	f.env.Exec(t, `UPDATE project_assignments SET role='changed later' WHERE id=$1`, a1)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/changes/remarks", map[string]any{"employee_id": f.emp, "remark": "live"}), 201)
	total := f.logCount(t)
	runBackfill(t, env)
	runBackfill(t, env)
	if f.logCount(t) != total {
		t.Fatalf("the backfill must be idempotent: %d -> %d rows", total, f.logCount(t))
	}
	if again := by("a:" + itoa(a1) + ":join"); again.After["role"] != "dev" || again.ID != j.ID {
		t.Fatal("an already backfilled row must be left as it was")
	}
	if n := len(f.logs(t, "source = 'live'")); n != 1 {
		t.Fatalf("live rows: %d", n)
	}
}
