//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/testutil"
)

// logRow is one assignment_change_logs row as the tests read it back from the table.
type logRow struct {
	ID            int64
	Action        string
	EmployeeID    int
	EmployeeName  string
	EmployeeNo    *string
	ProjectID     *int
	ProjectName   *string
	ToProjectID   *int
	ToProjectName *string
	AssignmentID  *int
	Related       []int
	BatchID       *string
	Effective     *string
	Before, After map[string]any
	Remark        *string
	OperatorID    *string
	OperatorName  *string
	Source        string
}

// logs returns the log rows matching a WHERE clause (without the word WHERE), oldest first.
func (f *allocFixture) logs(t *testing.T, where string, args ...any) []logRow {
	t.Helper()
	if where == "" {
		where = "TRUE"
	}
	rows, err := f.env.Pool.Query(context.Background(), `
		SELECT id, action, employee_id, employee_name, employee_no, project_id, project_name, to_project_id, to_project_name,
			assignment_id, related_assignment_ids, batch_id::text, to_char(effective_date,'YYYY-MM-DD'), before, after,
			remark, operator_id, operator_name, source
		FROM assignment_change_logs WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []logRow
	for rows.Next() {
		var r logRow
		if err := rows.Scan(&r.ID, &r.Action, &r.EmployeeID, &r.EmployeeName, &r.EmployeeNo, &r.ProjectID, &r.ProjectName,
			&r.ToProjectID, &r.ToProjectName, &r.AssignmentID, &r.Related, &r.BatchID, &r.Effective, &r.Before, &r.After,
			&r.Remark, &r.OperatorID, &r.OperatorName, &r.Source); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func (f *allocFixture) logCount(t *testing.T) int {
	return f.env.QueryInt(t, `SELECT count(*) FROM assignment_change_logs`)
}

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func oneLog(t *testing.T, rows []logRow, action string) logRow {
	t.Helper()
	if len(rows) != 1 || rows[0].Action != action {
		t.Fatalf("want exactly one %q row, got %d: %+v", action, len(rows), rows)
	}
	return rows[0]
}

func TestChangeLogJoin(t *testing.T) {
	f := newAlloc(t)
	f.env.CreateUser(t, "u-hr", 0, "t_full")
	r := f.env.Do(t, testutil.User("u-hr"), "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.emp, "project_id": f.p1, "join_date": "2024-01-01", "role": "dev", "notes": "kick-off", "planned_leave": "2025-01-01"})
	want(t, r, 201)
	a := idOf(r.Map(t))

	l := oneLog(t, f.logs(t, ""), "join")
	if l.EmployeeID != f.emp || l.EmployeeName != "E" || l.EmployeeNo == nil || *l.EmployeeNo == "" {
		t.Fatalf("employee snapshot: %+v", l)
	}
	if l.ProjectID == nil || *l.ProjectID != f.p1 || str(l.ProjectName) != "P1" || l.ToProjectID != nil {
		t.Fatalf("project snapshot: %+v", l)
	}
	if l.AssignmentID == nil || *l.AssignmentID != a || str(l.Effective) != "2024-01-01" || str(l.Remark) != "kick-off" {
		t.Fatalf("assignment/date/remark: %+v", l)
	}
	if str(l.OperatorID) != "u-hr" || str(l.OperatorName) != "u-hr" || l.Source != "live" || l.Before != nil {
		t.Fatalf("operator/source: %+v", l)
	}
	if l.After["allocation_pct"] != float64(100) || l.After["role"] != "dev" || l.After["planned_leave"] != "2025-01-01" || l.After["notes"] != "kick-off" {
		t.Fatalf("after: %v", l.After)
	}
	if l.After["via"] != nil {
		t.Fatalf("a normal join has no via: %v", l.After)
	}
}

func TestChangeLogRejectedJoinWritesNothing(t *testing.T) {
	f := newAlloc(t)
	a1 := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))
	before := f.logCount(t)
	want(t, f.join(t, f.p2, "2024-06-15", 50, nil), 400)                                                           // needs a rebalance
	want(t, f.join(t, f.p2, "2024-06-15", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 60}}), 400) // sum 110
	want(t, f.join(t, f.p1, "2024-06-15", 100, nil), 400)                                                          // already on it
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{"employee_id": 99999, "project_id": f.p2, "join_date": "2024-06-15"}), 404)
	if f.logCount(t) != before {
		t.Fatalf("rejected joins must not leave log rows: %d -> %d", before, f.logCount(t))
	}
}

func TestChangeLogJoinWithRebalanceAndSplit(t *testing.T) {
	f := newAlloc(t)
	c := f.env.Client(t, "C3")
	p3 := f.env.Project(t, c, "P3", "P3")
	a1 := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))

	// a1 alone until the join date: it takes the new share as it is (no split)
	r := f.join(t, f.p2, "2024-03-01", 50, []map[string]any{{"assignment_id": a1, "allocation_pct": 50}})
	want(t, r, 201)
	a2 := idOf(r.Map(t))
	rows := f.logs(t, "action <> 'join' OR assignment_id = $1", a2)
	if len(rows) != 2 || rows[0].Action != "rebalance" || rows[1].Action != "join" {
		t.Fatalf("want a rebalance of a1 and the join of a2, got %+v", rows)
	}
	rb, jn := rows[0], rows[1]
	if rb.BatchID == nil || jn.BatchID == nil || *rb.BatchID != *jn.BatchID {
		t.Fatalf("one change shares one batch id: %v / %v", rb.BatchID, jn.BatchID)
	}
	if *rb.AssignmentID != a1 || rb.Before["allocation_pct"] != float64(100) || rb.After["allocation_pct"] != float64(50) || rb.After["split"] != nil {
		t.Fatalf("rebalance row: %+v", rb)
	}
	if str(rb.Effective) != "2024-03-01" || str(rb.ProjectName) != "P1" || jn.After["allocation_pct"] != float64(50) {
		t.Fatalf("rebalance/join rows: %+v / %+v", rb, jn)
	}

	// a1 and a2 have run side by side: a third project cuts both in two at its join date
	r = f.join(t, p3, "2024-06-01", 40, []map[string]any{{"assignment_id": a1, "allocation_pct": 30}, {"assignment_id": a2, "allocation_pct": 30}})
	want(t, r, 201)
	a3 := idOf(r.Map(t))
	jn = oneLog(t, f.logs(t, "assignment_id = $1", a3), "join")
	rbs := f.logs(t, "action = 'rebalance' AND batch_id = $1::uuid", *jn.BatchID)
	if len(rbs) != 2 {
		t.Fatalf("want a rebalance row per cut assignment, got %+v", rbs)
	}
	for _, rb := range rbs {
		if rb.After["split"] != true || rb.After["new_assignment_id"] == nil || rb.After["allocation_pct"] != float64(30) || rb.Before["allocation_pct"] != float64(50) {
			t.Fatalf("a split rebalance carries the new period: %+v", rb)
		}
		newID := int(rb.After["new_assignment_id"].(float64))
		if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND allocation_pct=30 AND join_date='2024-06-01'`, newID); n != 1 {
			t.Fatalf("new_assignment_id %d is not the new period", newID)
		}
	}
	// the batch of the first change is not the batch of the second
	if *rbs[0].BatchID == *rb.BatchID {
		t.Fatal("two changes must not share a batch id")
	}
}

func TestChangeLogRebalance(t *testing.T) {
	f := newAlloc(t)
	c := f.env.Client(t, "C3")
	p3 := f.env.Project(t, c, "P3", "P3")
	a1 := f.env.Assignment(t, f.emp, f.p1, 40, "2024-01-01", "")
	a2 := f.env.Assignment(t, f.emp, f.p2, 30, "2024-01-01", "")
	a3 := f.env.Assignment(t, f.emp, p3, 30, "2024-01-01", "")
	post := func(shares ...[2]int) *testutil.Resp {
		var s []map[string]any
		for _, sh := range shares {
			s = append(s, map[string]any{"assignment_id": sh[0], "allocation_pct": sh[1]})
		}
		return f.env.Do(t, testutil.Admin, "POST", "/api/allocations/rebalance", map[string]any{"employee_id": f.emp, "shares": s})
	}
	want(t, post([2]int{a1, 40}, [2]int{a2, 40}, [2]int{a3, 40}), 400) // sum 120
	if f.logCount(t) != 0 {
		t.Fatal("a rejected rebalance must not be logged")
	}
	want(t, post([2]int{a1, 40}, [2]int{a2, 40}, [2]int{a3, 20}), 200)
	rows := f.logs(t, "")
	if len(rows) != 2 {
		t.Fatalf("only the assignments whose share changed are logged, got %+v", rows)
	}
	if *rows[0].AssignmentID != a2 || *rows[1].AssignmentID != a3 || *rows[0].BatchID != *rows[1].BatchID {
		t.Fatalf("rows: %+v", rows)
	}
	for _, r := range rows {
		if r.Action != "rebalance" || r.Effective != nil || r.After["split"] != nil || str(r.OperatorID) != "dev_user" {
			t.Fatalf("rebalance row: %+v", r)
		}
	}
	if rows[1].Before["allocation_pct"] != float64(30) || rows[1].After["allocation_pct"] != float64(20) {
		t.Fatalf("before/after: %v -> %v", rows[1].Before, rows[1].After)
	}
	// the same shares again change nothing and log nothing
	want(t, post([2]int{a1, 40}, [2]int{a2, 40}, [2]int{a3, 20}), 200)
	if f.logCount(t) != 2 {
		t.Fatal("an unchanged rebalance must not be logged")
	}
}

func TestChangeLogLeave(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))
	leave := func(body map[string]any) *testutil.Resp {
		return f.env.Do(t, testutil.User("t-full"), "POST", "/api/allocations/assignments/"+itoa(a)+"/leave", body)
	}
	base := f.logCount(t)
	want(t, leave(map[string]any{"leave_date": "2024-05-31", "reason": strings.Repeat("x", 501)}), 400)
	want(t, leave(map[string]any{"reason": "no date"}), 400)
	if f.logCount(t) != base || f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND status='active'`, a) != 1 {
		t.Fatal("a rejected leave changes and logs nothing")
	}

	want(t, leave(map[string]any{"leave_date": "2024-05-31", "reason": "  contract ended  "}), 200)
	l := oneLog(t, f.logs(t, "action = 'leave'"), "leave")
	if str(l.Remark) != "contract ended" || str(l.Effective) != "2024-05-31" || str(l.OperatorName) != "Test Full" {
		t.Fatalf("leave row: %+v", l)
	}
	if l.Before["status"] != "active" || l.After["status"] != "left" || l.After["leave_date"] != "2024-05-31" {
		t.Fatalf("before/after: %v -> %v", l.Before, l.After)
	}
	want(t, leave(map[string]any{"leave_date": "2024-06-30"}), 400) // already left
	if n := len(f.logs(t, "action = 'leave'")); n != 1 {
		t.Fatalf("a repeated leave must not log again, got %d rows", n)
	}
	if got := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND leave_date='2024-05-31'`, a); got != 1 {
		t.Fatal("the repeated leave must not change the leave date")
	}
}

// Two requests can both pass the "not left yet" check before either one writes; the guard in the statement is what
// keeps the second from leaving the person a second time (and from logging it).
func TestChangeLogLeaveGuardAgainstARace(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))
	repo := allocation.NewRepository(f.env.Pool)
	d1 := mustDate(t, "2024-05-31")
	d2 := mustDate(t, "2024-06-30")
	if err := repo.LeaveAssignment(context.Background(), a, d1, "first", "u1"); err != nil {
		t.Fatal(err)
	}
	if err := repo.LeaveAssignment(context.Background(), a, d2, "second", "u2"); err != allocation.ErrAssignmentAlreadyLeft {
		t.Fatalf("the second leave must be refused, got %v", err)
	}
	if n := len(f.logs(t, "action = 'leave'")); n != 1 {
		t.Fatalf("want one leave row, got %d", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND leave_date='2024-05-31'`, a); n != 1 {
		t.Fatal("the second leave must not overwrite the date")
	}
}

func TestChangeLogTransfer(t *testing.T) {
	f := newAlloc(t)
	a1 := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")

	// part of the share moves
	r := f.transfer(t, testutil.Admin, a1, map[string]any{"target_project_id": f.p2, "effective_date": "2024-03-01", "allocation_pct": 40, "role": "qa", "notes": "help out"})
	want(t, r, 200)
	res := r.Map(t)
	to := int(res["to"].(map[string]any)["id"].(float64))
	rem := int(res["remaining"].(map[string]any)["id"].(float64))
	l := oneLog(t, f.logs(t, ""), "transfer")
	if *l.AssignmentID != a1 || *l.ProjectID != f.p1 || *l.ToProjectID != f.p2 || str(l.ProjectName) != "P1" || str(l.ToProjectName) != "P2" {
		t.Fatalf("transfer row: %+v", l)
	}
	if str(l.Effective) != "2024-03-01" || str(l.Remark) != "help out" || l.Before["allocation_pct"] != float64(100) {
		t.Fatalf("transfer row: %+v", l)
	}
	if l.After["move_pct"] != float64(40) || l.After["keep_pct"] != float64(60) || l.After["to_assignment_id"] != float64(to) ||
		l.After["remaining_assignment_id"] != float64(rem) || l.After["role"] != "qa" {
		t.Fatalf("after: %v", l.After)
	}
	if len(l.Related) != 2 || l.Related[0] != rem || l.Related[1] != to {
		t.Fatalf("related assignments: %v", l.Related)
	}

	// the whole share moves
	r = f.transfer(t, testutil.Admin, to, map[string]any{"target_project_id": f.p1, "effective_date": "2024-04-01"})
	want(t, r, 400) // p1 is already running through the remaining part
	f.env.Exec(t, `DELETE FROM assignment_change_logs`)
	c := f.env.Client(t, "C3")
	p3 := f.env.Project(t, c, "P3", "P3")
	r = f.transfer(t, testutil.Admin, to, map[string]any{"target_project_id": p3, "effective_date": "2024-04-01"})
	want(t, r, 200)
	l = oneLog(t, f.logs(t, ""), "transfer")
	if l.After["move_pct"] != float64(40) || l.After["keep_pct"] != float64(0) || l.After["remaining_assignment_id"] != nil || len(l.Related) != 1 {
		t.Fatalf("whole transfer: %+v", l)
	}

	// refused transfers log nothing
	f.env.Exec(t, `DELETE FROM assignment_change_logs`)
	want(t, f.transfer(t, testutil.Admin, to, map[string]any{"target_project_id": p3, "effective_date": "2024-05-01"}), 400) // already moved
	want(t, f.transfer(t, testutil.Admin, rem, map[string]any{"target_project_id": f.p1, "effective_date": "2024-05-01"}), 400)
	want(t, f.transfer(t, testutil.Admin, rem, map[string]any{"target_project_id": 99999, "effective_date": "2024-05-01"}), 404)
	if f.logCount(t) != 0 {
		t.Fatal("refused transfers must not be logged")
	}
}

func TestChangeLogWithdraw(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))
	pm := f.env.CreateUser(t, "u-pm", 0, "project_manager")
	base := f.logCount(t)

	want(t, f.withdraw(t, testutil.Anonymous, a, "x"), 401)
	want(t, f.withdraw(t, testutil.User("t-full"), a, "x"), 403)
	want(t, f.withdraw(t, pm, a, "   "), 400)
	want(t, f.withdraw(t, pm, 99999, "x"), 404)
	if f.logCount(t) != base {
		t.Fatal("a refused withdrawal must not be logged")
	}

	want(t, f.withdraw(t, pm, a, "entered by mistake"), 200)
	l := oneLog(t, f.logs(t, "action = 'withdraw'"), "withdraw")
	if str(l.Remark) != "entered by mistake" || *l.AssignmentID != a || str(l.OperatorID) != "u-pm" || str(l.ProjectName) != "P1" {
		t.Fatalf("withdraw row: %+v", l)
	}
	if l.Before["allocation_pct"] != float64(100) || l.Before["join_date"] != "2024-01-01" || l.Before["status"] != "active" || l.After != nil {
		t.Fatalf("before/after: %v -> %v", l.Before, l.After)
	}
	want(t, f.withdraw(t, pm, a, "again"), 404)
	if n := len(f.logs(t, "action = 'withdraw'")); n != 1 {
		t.Fatal("withdrawing twice must log once")
	}
}

func TestChangeLogUpdate(t *testing.T) {
	f := newAlloc(t)
	a := idOf(f.join(t, f.p1, "2024-01-01", 100, nil).Map(t))
	f.env.Exec(t, `UPDATE project_assignments SET role='dev', notes='old note' WHERE id=$1`, a)
	f.env.Exec(t, `DELETE FROM assignment_change_logs`)
	put := func(body map[string]any) *testutil.Resp {
		return f.env.Do(t, testutil.User("t-full"), "PUT", "/api/allocations/assignments/"+itoa(a), body)
	}

	want(t, put(map[string]any{"role": "qa", "notes": "new note", "project_level": "L3"}), 200)
	l := oneLog(t, f.logs(t, ""), "update")
	if l.Before["role"] != "dev" || l.After["role"] != "qa" || l.Before["notes"] != "old note" || l.After["notes"] != "new note" {
		t.Fatalf("before/after: %v -> %v", l.Before, l.After)
	}
	if v, ok := l.Before["project_level"]; !ok || v != nil || l.After["project_level"] != "L3" {
		t.Fatalf("a field that was empty is recorded as null: %v -> %v", l.Before, l.After)
	}
	if _, ok := l.After["allocation_pct"]; ok || str(l.OperatorName) != "Test Full" || l.Effective != nil {
		t.Fatalf("only the changed fields belong in the row: %+v", l)
	}

	// the same values, or nothing, change nothing and log nothing
	want(t, put(map[string]any{"role": "qa", "notes": "new note"}), 200)
	want(t, put(map[string]any{}), 200)
	want(t, put(map[string]any{"allocation_pct": 100}), 200)
	if f.logCount(t) != 1 {
		t.Fatalf("no change must not be logged, got %d rows", f.logCount(t))
	}
	// refused edits log nothing
	want(t, put(map[string]any{"planned_leave": "not a date"}), 400)
	want(t, put(map[string]any{"allocation_pct": 101}), 400)
	want(t, f.env.Do(t, testutil.Admin, "PUT", "/api/allocations/assignments/99999", map[string]any{"role": "x"}), 404)
	if f.logCount(t) != 1 {
		t.Fatal("refused edits must not be logged")
	}
}

func TestChangeLogAdjustments(t *testing.T) {
	f := newAlloc(t)
	a := f.env.Assignment(t, f.emp, f.p1, 100, "2024-01-01", "")
	base := f.logCount(t)
	want(t, f.adjust(t, testutil.User("t-none"), a, 50), 403)
	want(t, f.adjust(t, testutil.Admin, 99999, 50), 404)
	want(t, f.env.Do(t, testutil.Admin, "POST", "/api/allocations/adjustments", map[string]any{"assignment_id": a, "month": "2024-03-01", "adjusted_pct": 50}), 400) // no reason
	if f.logCount(t) != base {
		t.Fatal("refused adjustments must not be logged")
	}

	adj := idOf(f.adjust(t, testutil.User("t-full"), a, 50).Map(t))
	l := oneLog(t, f.logs(t, "action = 'adjustment_create'"), "adjustment_create")
	if *l.AssignmentID != a || str(l.Effective) != "2024-03-01" || str(l.Remark) != "customer asked" || str(l.OperatorID) != "t-full" {
		t.Fatalf("create row: %+v", l)
	}
	if l.Before["pct"] != float64(100) || l.After["pct"] != float64(50) || l.After["adjustment_id"] != float64(adj) || l.After["month"] != "2024-03" {
		t.Fatalf("create before/after: %v -> %v", l.Before, l.After)
	}

	want(t, f.approve(t, testutil.User("t-none"), adj), 403)
	want(t, f.approve(t, testutil.Admin, 99999), 404)
	if len(f.logs(t, "action = 'adjustment_approve'")) != 0 {
		t.Fatal("a refused approval must not be logged")
	}
	approver := f.env.CreateUser(t, "u-approver", f.emp, "t_full")
	want(t, f.approve(t, approver, adj), 204)
	l = oneLog(t, f.logs(t, "action = 'adjustment_approve'"), "adjustment_approve")
	if str(l.OperatorID) != "u-approver" || str(l.Effective) != "2024-03-01" || l.Before["approved"] != false ||
		l.After["approved"] != true || l.After["adjustment_id"] != float64(adj) || l.After["month"] != "2024-03" {
		t.Fatalf("approve row: %+v", l)
	}
	want(t, f.approve(t, approver, adj), 409)
	if n := len(f.logs(t, "action = 'adjustment_approve'")); n != 1 {
		t.Fatal("a refused second approval must not be logged")
	}
}

func TestChangeLogEmployeeCreatedWithProject(t *testing.T) {
	env := testutil.New(t)
	c := env.Client(t, "C")
	p := env.Project(t, c, "PX", "PX")
	r := env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": "Newcomer", "hire_date": "2024-03-01", "project_id": p})
	want(t, r, 201)
	emp := idOf(r.Map(t))
	f := &allocFixture{env: env}
	l := oneLog(t, f.logs(t, ""), "join")
	if l.EmployeeID != emp || l.EmployeeName != "Newcomer" || str(l.ProjectName) != "PX" || str(l.Effective) != "2024-03-01" ||
		str(l.OperatorID) != "dev_user" || l.After["via"] != "employee_create" || l.After["allocation_pct"] != float64(100) {
		t.Fatalf("join row: %+v", l)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND employee_id=$2`, *l.AssignmentID, emp); n != 1 {
		t.Fatal("the row must point at the new assignment")
	}
	// without a project nothing is logged
	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": "Plain"}), 201)
	if f.logCount(t) != 1 {
		t.Fatal("an employee created without a project has no assignment history")
	}
}

// If the log row cannot be written the change must not happen either: "a change without a record" is exactly what
// the log exists to rule out. Each kind of change is made twice, each time on fresh data: first as it is, to prove the
// request succeeds and writes its row (so the 500 below can only come from the log), then with the table made to
// refuse every insert, when it must answer 500 and leave everything as it was.
func TestChangeLogFailureRollsTheChangeBack(t *testing.T) {
	type data struct {
		f           *allocFixture
		p3, solo    int
		a1, a2, adj int
		pm          testutil.Identity
	}
	setup := func(t *testing.T) *data {
		f := newAlloc(t)
		d := &data{f: f}
		d.p3 = f.env.Project(t, f.env.Client(t, "C3"), "P3", "P3")
		d.solo = f.env.Employee(t, "Solo")
		d.a1 = f.env.Assignment(t, f.emp, f.p1, 50, "2024-01-01", "")
		d.a2 = f.env.Assignment(t, f.emp, f.p2, 50, "2024-01-01", "")
		d.adj = idOf(f.adjust(t, testutil.Admin, d.a1, 30).Map(t))
		f.env.Exec(t, `UPDATE project_assignments SET role='dev' WHERE id=$1`, d.a1)
		d.pm = f.env.CreateUser(t, "u-pm", 0, "project_manager")
		return d
	}
	fingerprint := func(t *testing.T, env *testutil.Env) string {
		var s string
		if err := env.Pool.QueryRow(context.Background(), `SELECT
			(SELECT COALESCE(md5(string_agg(a::text, ',' ORDER BY a.id)), '') FROM project_assignments a) || '/' ||
			(SELECT COALESCE(md5(string_agg(j::text, ',' ORDER BY j.id)), '') FROM allocation_adjustments j) || '/' ||
			(SELECT count(*) FROM employees)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	do := func(t *testing.T, d *data, method, path string, body map[string]any) *testutil.Resp {
		return d.f.env.Do(t, testutil.Admin, method, path, body)
	}
	cases := []struct {
		name   string
		status int
		action string // the row the change writes
		send   func(t *testing.T, d *data) *testutil.Resp
	}{
		{"join", 201, "join", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/assignments", map[string]any{"employee_id": d.solo, "project_id": d.f.p1, "join_date": "2024-01-01"})
		}},
		{"rebalance-join", 201, "join", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/assignments", map[string]any{"employee_id": d.f.emp, "project_id": d.p3, "join_date": "2024-06-01", "allocation_pct": 20,
				"rebalance": []map[string]any{{"assignment_id": d.a1, "allocation_pct": 40}, {"assignment_id": d.a2, "allocation_pct": 40}}})
		}},
		{"rebalance", 200, "rebalance", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/rebalance", map[string]any{"employee_id": d.f.emp,
				"shares": []map[string]any{{"assignment_id": d.a1, "allocation_pct": 70}, {"assignment_id": d.a2, "allocation_pct": 30}}})
		}},
		{"leave", 200, "leave", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/assignments/"+itoa(d.a1)+"/leave", map[string]any{"leave_date": "2024-05-31", "reason": "r"})
		}},
		{"transfer", 200, "transfer", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/assignments/"+itoa(d.a1)+"/transfer", map[string]any{"target_project_id": d.p3, "effective_date": "2024-03-01", "allocation_pct": 20})
		}},
		{"withdraw", 200, "withdraw", func(t *testing.T, d *data) *testutil.Resp { return d.f.withdraw(t, d.pm, d.a1, "mistake") }},
		{"update", 200, "update", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "PUT", "/api/allocations/assignments/"+itoa(d.a1), map[string]any{"role": "qa"})
		}},
		{"adjust", 201, "adjustment_create", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/adjustments", map[string]any{"assignment_id": d.a1, "month": "2024-04-01", "adjusted_pct": 10, "reason": "r"})
		}},
		{"approve", 204, "adjustment_approve", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/allocations/adjustments/"+itoa(d.adj)+"/approve", nil)
		}},
		{"employee", 201, "join", func(t *testing.T, d *data) *testutil.Resp {
			return do(t, d, "POST", "/api/employees", map[string]any{"name": "Nobody", "project_id": d.f.p1})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// as it is: the request succeeds, changes something and writes its row
			d := setup(t)
			before := fingerprint(t, d.f.env)
			lastLog := d.f.env.QueryInt(t, `SELECT COALESCE(max(id), 0) FROM assignment_change_logs`)
			if r := c.send(t, d); r.Status != c.status {
				t.Fatalf("without the injected failure: want %d, got %s", c.status, r)
			}
			if fingerprint(t, d.f.env) == before {
				t.Fatal("without the injected failure the request must change something")
			}
			if len(d.f.logs(t, "id > $1 AND action = $2", lastLog, c.action)) == 0 {
				t.Fatalf("without the injected failure the change must write a %q row", c.action)
			}

			// the same request on the same data, with the log refusing every insert
			d = setup(t)
			d.f.env.Exec(t, `ALTER TABLE assignment_change_logs ADD CONSTRAINT zz_refuse_all CHECK (false) NOT VALID`)
			t.Cleanup(func() {
				d.f.env.Exec(t, `ALTER TABLE assignment_change_logs DROP CONSTRAINT IF EXISTS zz_refuse_all`)
			})
			before, logs := fingerprint(t, d.f.env), d.f.logCount(t)
			if r := c.send(t, d); r.Status != 500 {
				t.Errorf("want 500 when the log cannot be written, got %s", r)
			}
			if fingerprint(t, d.f.env) != before || d.f.logCount(t) != logs {
				t.Error("the change must be rolled back with its log")
			}
		})
	}
}

// Long notes stay whole on the assignment and in the row's values; only the remark column is cut to its 500 characters
// (the join must not fail because of it).
func TestChangeLogLongNotesDoNotFailTheJoin(t *testing.T) {
	f := newAlloc(t)
	notes := strings.Repeat("备", 600)
	r := f.env.Do(t, testutil.Admin, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.emp, "project_id": f.p1, "join_date": "2024-01-01", "notes": notes})
	want(t, r, 201)
	l := oneLog(t, f.logs(t, ""), "join")
	if n := len([]rune(str(l.Remark))); n != 500 {
		t.Fatalf("remark length %d, want 500", n)
	}
	if l.After["notes"] != notes {
		t.Fatal("the notes in the values must stay whole")
	}
}
