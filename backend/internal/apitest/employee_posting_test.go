//go:build integration

package apitest

import (
	"context"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/testutil"
)

// posting is one row of employee_postings.
type posting struct {
	DepartmentID int
	IsPrimary    bool
	ValidFrom    time.Time
	ValidTo      *time.Time
	Source       string
}

// postingsOf reads an employee's record, oldest first.
func postingsOf(t *testing.T, env *testutil.Env, employeeID int) []posting {
	t.Helper()
	rows, err := env.Pool.Query(context.Background(),
		`SELECT department_id, is_primary, valid_from, valid_to, source
		   FROM employee_postings WHERE employee_id = $1 ORDER BY valid_from, department_id`, employeeID)
	if err != nil {
		t.Fatalf("read employee_postings: %v", err)
	}
	defer rows.Close()
	var out []posting
	for rows.Next() {
		var p posting
		if err := rows.Scan(&p.DepartmentID, &p.IsPrimary, &p.ValidFrom, &p.ValidTo, &p.Source); err != nil {
			t.Fatalf("scan employee_postings: %v", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// today is the day a change made now is dated (the app's own calendar, not the test machine's).
func today() string {
	return bizdate.Today(time.Now()).Format("2006-01-02")
}

func day(t *testing.T, tm time.Time) string {
	t.Helper()
	return tm.Format("2006-01-02")
}

// only returns the record of one department, for a test that looks at a single one of them.
func only(t *testing.T, ps []posting, deptID int) []posting {
	t.Helper()
	var out []posting
	for _, p := range ps {
		if p.DepartmentID == deptID {
			out = append(out, p)
		}
	}
	return out
}

// TestADepartmentChangeKeepsItsDate: a transfer does not overwrite the past. The department someone leaves ends on
// the day of the move, the one they join starts on it, and the whole set stays readable afterwards — while the
// current view says exactly what it used to say.
func TestADepartmentChangeKeepsItsDate(t *testing.T) {
	env := testutil.New(t)
	from := env.Department(t, "离职前部门", 0)
	keep := env.Department(t, "留任部门", 0)
	join := env.Department(t, "赴任部门", 0)

	emp := createEmp(t, env, map[string]any{
		"name": "换了部门的人", "hire_date": "2024-03-01",
		"department_ids": []int{from, keep}, "primary_dept_id": keep,
	})
	id := idOf(emp)

	// from the hiring date on, as the person joined then
	for _, p := range postingsOf(t, env, id) {
		if got := day(t, p.ValidFrom); got != "2024-03-01" {
			t.Fatalf("posting of department %d starts %s, want the hiring date 2024-03-01", p.DepartmentID, got)
		}
		if p.ValidTo != nil {
			t.Fatalf("posting of department %d is already closed: %v", p.DepartmentID, p.ValidTo)
		}
		if p.Source != "manual" {
			t.Fatalf("posting of department %d has source %q, want manual", p.DepartmentID, p.Source)
		}
	}

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id),
		map[string]any{"department_ids": []int{keep, join}, "primary_dept_id": join}), 200)

	left := only(t, postingsOf(t, env, id), from)
	if len(left) != 1 || left[0].ValidTo == nil || day(t, *left[0].ValidTo) != today() {
		t.Fatalf("the department the person left: %+v, want one record closed today (%s)", left, today())
	}
	joined := only(t, postingsOf(t, env, id), join)
	if len(joined) != 1 || day(t, joined[0].ValidFrom) != today() || joined[0].ValidTo != nil {
		t.Fatalf("the department the person joined: %+v, want one open record from today", joined)
	}
	if !joined[0].IsPrimary {
		t.Error("the department the person joined is the main one, but the record does not say so")
	}
	kept := only(t, postingsOf(t, env, id), keep)
	if len(kept) != 2 {
		t.Fatalf("the department the person kept: %+v, want the record split where it stopped being the main one", kept)
	}
	if !kept[0].IsPrimary || kept[1].IsPrimary {
		t.Errorf("kept department: main before the move, not after; got %v then %v", kept[0].IsPrimary, kept[1].IsPrimary)
	}
	if day(t, *kept[0].ValidTo) != day(t, kept[1].ValidFrom) {
		t.Errorf("the split must leave no gap: %s closed, next opens %s",
			day(t, *kept[0].ValidTo), day(t, kept[1].ValidFrom))
	}

	// the current view is what every reader sees, and it says what it always said
	if got := primaryDept(t, env, id); got != join {
		t.Errorf("main department = %d, want %d", got, join)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id=$1`, id); n != 2 {
		t.Errorf("current view has %d departments, want 2", n)
	}
}

// TestTheSameDayItStartedIsTheDayItEnds: joining and leaving a department the same day leaves no record of it. A
// record of a day that never was would be a lie about the past, and a zero-length one the table refuses anyway.
func TestTheSameDayItStartedIsTheDayItEnds(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "常驻部门", 0)
	visit := env.Department(t, "同日来去", 0)

	id := env.Employee(t, "同日进出的人", home)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(id)+"/departments",
		map[string]any{"department_id": visit}), 204)
	if n := len(only(t, postingsOf(t, env, id), visit)); n != 1 {
		t.Fatalf("joining writes the record: got %d rows", n)
	}

	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(id)+"/departments/"+itoa(visit), nil), 204)
	if got := only(t, postingsOf(t, env, id), visit); len(got) != 0 {
		t.Fatalf("leaving the same day must leave nothing, got %+v", got)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id=$1`, id); n != 1 {
		t.Errorf("current view has %d departments, want the one they stayed in", n)
	}
}

// TestASyncThatChangesNothingWritesNothing: the WeCom sync and a repeated edit both write the whole set, so the
// unchanged case has to cost nothing — no row, no closed record, no moved date.
func TestAChangeThatChangesNothingWritesNothing(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "不变部门", 0)
	id := env.Employee(t, "没有变化的人", home)
	before := postingsOf(t, env, id)

	for i := 0; i < 2; i++ {
		want(t, env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(id)+"/departments",
			map[string]any{"department_id": home, "is_primary": true}), 204)
	}

	after := postingsOf(t, env, id)
	if len(after) != len(before) {
		t.Fatalf("record grew from %d to %d rows: %+v", len(before), len(after), after)
	}
	if day(t, after[0].ValidFrom) != day(t, before[0].ValidFrom) || after[0].ValidTo != nil {
		t.Errorf("record moved: %+v -> %+v", before[0], after[0])
	}
}

// TestAMergeRecordsTheMoveOfEveryPersonItMoves: a merge is a department change for the people in it, so each of them
// gets a dated record of it, in the same transaction that moves them.
func TestAMergeRecordsTheMoveOfEveryPersonItMoves(t *testing.T) {
	env := testutil.New(t)
	from := env.Department(t, "被合并的部门", 0)
	to := env.Department(t, "合并进的部门", 0)
	moved := env.Employee(t, "跟着合并走的人", from)

	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/departments/"+itoa(from)+"?move_to="+itoa(to), nil), 204)

	left := only(t, postingsOf(t, env, moved), from)
	if len(left) != 1 || left[0].ValidTo == nil || day(t, *left[0].ValidTo) != today() {
		t.Fatalf("the merged department's record: %+v, want closed today", left)
	}
	joined := only(t, postingsOf(t, env, moved), to)
	if len(joined) != 1 || day(t, joined[0].ValidFrom) != today() || joined[0].ValidTo != nil {
		t.Fatalf("the department they moved to: %+v, want one open record from today", joined)
	}
	if !joined[0].IsPrimary {
		t.Error("they were the main member of the merged department, so the target is their main one now")
	}
	if joined[0].Source != "manual" {
		t.Errorf("source = %q, want manual", joined[0].Source)
	}
}

// TestTheBaselineHoldsOneRecordPerCurrentDepartment: the migration's baseline is what the system always said, so
// the number of records equals the number of current departments and each of them is open.
func TestTheBaselineHoldsOneRecordPerCurrentDepartment(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "基线部门", 0)
	id := env.Employee(t, "基线里的人", home)

	ps := postingsOf(t, env, id)
	if len(ps) != 1 {
		t.Fatalf("want 1 record, got %+v", ps)
	}
	if ps[0].Source != "baseline" {
		t.Errorf("source = %q, want baseline", ps[0].Source)
	}
	if got := day(t, ps[0].ValidFrom); got != "2024-01-01" {
		t.Errorf("valid_from = %s, want the hiring date 2024-01-01", got)
	}
	if ps[0].ValidTo != nil {
		t.Errorf("the current department is open-ended, got valid_to %v", ps[0].ValidTo)
	}
}

// TestASingleDepartmentCanBeDatedBack: adding someone to one department is a move like any other, so it can be
// recorded on the day it happened — that is the point of the date, the month it lands in is the month it counts.
func TestASingleDepartmentCanBeDatedBack(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "T-补录原部门", 0)
	visit := env.Department(t, "T-补录驻场部门", 0)
	id := env.Employee(t, "补录加入的人", home) // the record starts at the hiring date, 2024-01-01

	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(id)+"/departments",
		map[string]any{"department_id": visit, "effective_date": "2024-03-01"}), 204)

	joined := only(t, postingsOf(t, env, id), visit)
	if len(joined) != 1 || day(t, joined[0].ValidFrom) != "2024-03-01" || joined[0].ValidTo != nil {
		t.Fatalf("the department joined back then: %+v, want one open record from 2024-03-01", joined)
	}
	if joined[0].IsPrimary {
		t.Error("joining a second department does not make it the main one")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id=$1`, id); n != 2 {
		t.Errorf("current view has %d departments, want 2", n)
	}
}

// TestARemovingDepartmentCanBeDatedBack: the same for leaving — a visit that ended in June ends in June, not today,
// so the record says where the person actually was that month.
func TestARemovingDepartmentCanBeDatedBack(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "T-补录原位部门", 0)
	visit := env.Department(t, "T-补录去过的部门", 0)
	id := env.Employee(t, "补录移出的人", home)

	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(id)+"/departments",
		map[string]any{"department_id": visit, "effective_date": "2024-03-01"}), 204)

	want(t, env.Do(t, testutil.Admin, "DELETE",
		"/api/employees/"+itoa(id)+"/departments/"+itoa(visit)+"?effective_date=2024-06-01", nil), 204)

	left := only(t, postingsOf(t, env, id), visit)
	if len(left) != 1 || left[0].ValidTo == nil || day(t, *left[0].ValidTo) != "2024-06-01" {
		t.Fatalf("the department left back then: %+v, want closed on 2024-06-01", left)
	}
	if got := day(t, left[0].ValidFrom); got != "2024-03-01" {
		t.Errorf("valid_from moved to %s, the start of the stretch is not the removal's business", got)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id=$1`, id); n != 1 {
		t.Errorf("current view has %d departments, want the one they stayed in", n)
	}
	if got := primaryDept(t, env, id); got != home {
		t.Errorf("main department = %d, want %d", got, home)
	}
}

// TestTheDateOnASingleDepartmentIsCheckedLikeEveryOtherDate: the day a single department starts or ends is the same
// kind of day an edit writes — a malformed one is the employee date error, one the record cannot hold is refused,
// and a refusal writes nothing.
func TestTheDateOnASingleDepartmentIsCheckedLikeEveryOtherDate(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "T-单条日期原部门", 0)
	visit := env.Department(t, "T-单条日期新部门", 0)
	id := env.Employee(t, "单条日期写错的人", home)

	join := func(date string) *testutil.Resp {
		return env.Do(t, testutil.Admin, "POST", "/api/employees/"+itoa(id)+"/departments",
			map[string]any{"department_id": visit, "effective_date": date})
	}
	leave := func(date string) *testutil.Resp {
		return env.Do(t, testutil.Admin, "DELETE",
			"/api/employees/"+itoa(id)+"/departments/"+itoa(visit)+"?effective_date="+date, nil)
	}

	wantCoded(t, join("2025-13-01"), 400, "EMPLOYEE_DATE_INVALID", map[string]any{"field": "effective_date"})
	wantCoded(t, join("2099-01-01"), 400, "REQUEST_FIELD_INVALID", map[string]any{"field": "effective_date"})
	wantCoded(t, leave("2024-13-01"), 400, "EMPLOYEE_DATE_INVALID", map[string]any{"field": "effective_date"})

	// nothing was written by any of the refusals
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_postings WHERE employee_id=$1 AND department_id=$2`, id, visit); n != 0 {
		t.Errorf("the refused department was recorded anyway: %d rows", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id=$1`, id); n != 1 {
		t.Errorf("current view has %d departments, want 1", n)
	}
}
