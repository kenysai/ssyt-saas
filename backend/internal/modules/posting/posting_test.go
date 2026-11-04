//go:build integration

package posting_test

import (
	"context"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/posting"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/testutil"
)

// apply runs a change of a person's departments on the given day, the way the app does: in a transaction of its own.
func apply(t *testing.T, env *testutil.Env, ch posting.Change) error {
	t.Helper()
	ctx := context.Background()
	tx, err := env.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx)
	if err := posting.Apply(ctx, tx, ch); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return nil
}

// spans reads the record of one department, oldest first, as "from..to".
func spans(t *testing.T, env *testutil.Env, employeeID, departmentID int) []string {
	t.Helper()
	rows, err := env.Pool.Query(context.Background(), `
		SELECT to_char(valid_from, 'YYYY-MM-DD') || '..' ||
		       COALESCE(to_char(valid_to, 'YYYY-MM-DD'), '')
		  FROM employee_postings WHERE employee_id = $1 AND department_id = $2
		 ORDER BY valid_from`, employeeID, departmentID)
	if err != nil {
		t.Fatalf("read the record: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan the record: %v", err)
		}
		out = append(out, s)
	}
	return out
}

func day(t *testing.T, tm time.Time) string {
	t.Helper()
	return tm.Format("2006-01-02")
}

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// TestABackdatedChangeSplitsTheRecord: a change dated before today is allowed as long as it does not rewrite what is
// already recorded, and it splits the record on that day: one closed span, one open, no gap between them.
func TestABackdatedChangeSplitsTheRecord(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "原部门", 0)
	next := env.Department(t, "后来的部门", 0)
	// the person joined on 2024-01-01 and is still there today
	emp := env.Employee(t, "补录调动的人", home)

	// recorded late, but it happened on 2024-06-01
	if err := apply(t, env, posting.Change{
		EmployeeID: emp, Departments: []posting.Dept{{DepartmentID: next}}, PrimaryID: next,
		EffectiveDate: date(2024, time.June, 1), Source: posting.SourceManual, Reason: "补录",
	}); err != nil {
		t.Fatalf("a backdated change: %v", err)
	}

	if got := spans(t, env, emp, home); len(got) != 1 || got[0] != "2024-01-01..2024-06-01" {
		t.Fatalf("the department left: %v, want the day it ended, not the day it was recorded", got)
	}
	if got := spans(t, env, emp, next); len(got) != 1 || got[0] != "2024-06-01.." {
		t.Fatalf("the department joined: %v, want it open from the day of the move", got)
	}
}

// TestAChangeCannotRewriteWhatIsRecorded: a change dated between two recorded ones would make the record say two
// things about the same day, so it is refused — and nothing is written.
func TestAChangeCannotRewriteWhatIsRecorded(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "现在的部门", 0)
	mid := env.Department(t, "六月的部门", 0)
	early := env.Department(t, "三月的部门", 0)
	emp := env.Employee(t, "记录在前的人", home)

	move := func(deptID int, when time.Time) error {
		return apply(t, env, posting.Change{
			EmployeeID: emp, Departments: []posting.Dept{{DepartmentID: deptID}}, PrimaryID: deptID,
			EffectiveDate: when, Source: posting.SourceManual,
		})
	}
	if err := move(mid, date(2024, time.June, 1)); err != nil {
		t.Fatalf("the June move: %v", err)
	}

	err := move(early, date(2024, time.March, 1))
	var appErr *apperrors.AppError
	if !apperrors.As(err, &appErr) || appErr.Code != "REQUEST_FIELD_INVALID" {
		t.Fatalf("err = %v, want the field refusal", err)
	}
	if got := spans(t, env, emp, early); len(got) != 0 {
		t.Errorf("the refused change was written anyway: %v", got)
	}
	if got := spans(t, env, emp, home); len(got) != 1 || got[0] != "2024-01-01..2024-06-01" {
		t.Errorf("the department they left in June: %v, want it untouched", got)
	}
	if got := spans(t, env, emp, mid); len(got) != 1 || got[0] != "2024-06-01.." {
		t.Errorf("the department they are in since June: %v, want it untouched", got)
	}
}

// TestAnEarlierDateIsRecordedFromTheFirstDayOfTheRecord: a date before the record starts is not history to be
// rewritten — the person was not there yet. The change is the arrangement from the first day they are.
func TestAnEarlierDateIsRecordedFromTheFirstDayOfTheRecord(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "入职时的部门", 0)
	next := env.Department(t, "改成分到的部门", 0)
	emp := env.Employee(t, "被改了分配的人", home)

	if err := apply(t, env, posting.Change{
		EmployeeID: emp, Departments: []posting.Dept{{DepartmentID: next}}, PrimaryID: next,
		EffectiveDate: date(2023, time.March, 1), Source: posting.SourceManual,
	}); err != nil {
		t.Fatalf("a date before the record: %v", err)
	}
	if got := spans(t, env, emp, next); len(got) != 1 || got[0] != "2024-01-01.." {
		t.Fatalf("the department they are in: %v, want it from the first day of the record", got)
	}
	if got := spans(t, env, emp, home); len(got) != 0 {
		t.Errorf("the department they were never really in: %v, want nothing", got)
	}
}

// TestAChangeIsRefusedInTheFuture: moving a person next month is not a change, it is a plan; the current view would
// say it happened. A first record may be dated in the future (someone hired to start then), a later one may not.
func TestAChangeIsRefusedInTheFuture(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "将来的部门", 0)
	emp := env.Employee(t, "已有记录的人", home)
	tomorrow := bizdate.Today(time.Now()).AddDate(0, 0, 1)

	if err := apply(t, env, posting.Change{
		EmployeeID: emp, Departments: []posting.Dept{{DepartmentID: home}}, PrimaryID: home,
		EffectiveDate: tomorrow, Source: posting.SourceManual,
	}); err == nil {
		t.Fatal("a change dated tomorrow was accepted")
	}

	// someone who starts next month gets their first record then
	other := env.Department(t, "下月入职的部门", 0)
	hire := env.QueryInt(t, `INSERT INTO employees (name, employee_no, status, company_id, hire_date)
		VALUES ('下月入职的人', 'TST90001', 'pending', (SELECT id FROM companies where name='我司'), $1) RETURNING id`,
		tomorrow)
	if err := apply(t, env, posting.Change{
		EmployeeID: hire, Departments: []posting.Dept{{DepartmentID: other}}, PrimaryID: other,
		EffectiveDate: tomorrow, Source: posting.SourceManual,
	}); err != nil {
		t.Fatalf("the first record of a future hire: %v", err)
	}
	// and a change made before they start is their arrangement from the day they start, not from today
	if err := apply(t, env, posting.Change{
		EmployeeID: hire, Departments: []posting.Dept{{DepartmentID: home}}, PrimaryID: home,
		EffectiveDate: bizdate.Today(time.Now()), Source: posting.SourceManual,
	}); err != nil {
		t.Fatalf("a change before the person starts: %v", err)
	}
	if got := spans(t, env, hire, home); len(got) != 1 || got[0] != day(t, tomorrow)+".." {
		t.Errorf("the department of a person who has not started: %v, want it from their first day", got)
	}
	if got := spans(t, env, hire, other); len(got) != 0 {
		t.Errorf("the department they were moved out of before starting: %v, want nothing", got)
	}
}
