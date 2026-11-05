//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// timelinePosting and timelineAssignment mirror the answer field by field, so a wrong tag is a failed test.
type timelinePosting struct {
	DepartmentID   int     `json:"department_id"`
	DepartmentName string  `json:"department_name"`
	IsPrimary      bool    `json:"is_primary"`
	From           string  `json:"from"`
	To             *string `json:"to"`
}

type timelineAssignment struct {
	ID           int     `json:"id"`
	ProjectID    int     `json:"project_id"`
	ProjectName  string  `json:"project_name"`
	Status       string  `json:"status"`
	Percentage   int     `json:"percentage"`
	JoinDate     string  `json:"join_date"`
	LeaveDate    *string `json:"leave_date"`
	PlannedLeave *string `json:"planned_leave"`
}

type timeline struct {
	Postings    []timelinePosting    `json:"postings"`
	Assignments []timelineAssignment `json:"assignments"`
}

// TestTheTimelineReadsTheRecordNotTodaysAnswer: the drawer has to say where a person was last month, so the answer is
// built from the record — a closed stretch, the open one, and the project stays beside them.
func TestTheTimelineReadsTheRecordNotTodaysAnswer(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "T-时间线原部门", 0)
	away := env.Department(t, "T-时间线新部门", 0)
	project := env.Project(t, env.Client(t, "时间线客户"), "T-时间线项目", "P-TL-001")

	// the record starts at the hiring date, so the employee is created with it
	id := idOf(createEmp(t, env, map[string]any{
		"name": "时间线上的人", "hire_date": "2024-03-01",
		"department_ids": []int{home}, "primary_dept_id": home,
	}))
	env.Assignment(t, id, project, 60, "2024-04-01", "")

	// a transfer that was decided late: it belongs to January, and the record must say so
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{
		"department_ids": []int{away}, "primary_dept_id": away, "effective_date": "2025-01-01",
	}), 200)
	// somebody else, so a timeline that forgets its filter is caught
	other := env.Employee(t, "时间线外的人", home)

	r := env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(id)+"/timeline", nil)
	want(t, r, 200)
	var tl timeline
	r.Decode(t, &tl)

	if len(tl.Postings) != 2 {
		t.Fatalf("want the stretch before the move and the one after it, got %+v", tl.Postings)
	}
	first, second := tl.Postings[0], tl.Postings[1]
	if first.DepartmentID != home || first.DepartmentName != "T-时间线原部门" || first.From != "2024-03-01" {
		t.Fatalf("first stretch: %+v", first)
	}
	if first.To == nil || *first.To != "2025-01-01" || !first.IsPrimary {
		t.Fatalf("the stretch of the department left: %+v", first)
	}
	if second.DepartmentID != away || second.From != "2025-01-01" || second.To != nil || !second.IsPrimary {
		t.Fatalf("the open stretch: %+v", second)
	}

	if len(tl.Assignments) != 1 {
		t.Fatalf("want the one project stay, got %+v", tl.Assignments)
	}
	a := tl.Assignments[0]
	if a.ProjectID != project || a.ProjectName != "T-时间线项目" || a.JoinDate != "2024-04-01" ||
		a.Percentage != 60 || a.Status != "active" || a.LeaveDate != nil || a.PlannedLeave != nil {
		t.Fatalf("project stay: %+v", a)
	}

	// the other person sees only their own history: one open stretch, no project
	r = env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(other)+"/timeline", nil)
	want(t, r, 200)
	r.Decode(t, &tl)
	if len(tl.Postings) != 1 || len(tl.Assignments) != 0 {
		t.Fatalf("another employee's history leaked in: %+v", tl)
	}
}

// TestABackdatedTransferIsRecordedFromItsDay: the day the edit names is the day the record turns, which is what makes
// a month that is already closed correctable — the next close finds the difference and books an adjustment.
func TestABackdatedTransferIsRecordedFromItsDay(t *testing.T) {
	env := testutil.New(t)
	from := env.Department(t, "T-补录原部门", 0)
	to := env.Department(t, "T-补录新部门", 0)
	id := idOf(createEmp(t, env, map[string]any{
		"name": "补录调岗的人", "hire_date": "2024-03-01",
		"department_ids": []int{from}, "primary_dept_id": from,
	}))

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{
		"department_ids": []int{to}, "primary_dept_id": to, "effective_date": "2024-09-01",
	}), 200)

	left := only(t, postingsOf(t, env, id), from)
	if len(left) != 1 || left[0].ValidTo == nil || day(t, *left[0].ValidTo) != "2024-09-01" {
		t.Fatalf("the department left ends on the named day: %+v", left)
	}
	joined := only(t, postingsOf(t, env, id), to)
	if len(joined) != 1 || day(t, joined[0].ValidFrom) != "2024-09-01" {
		t.Fatalf("the department joined starts on the named day: %+v", joined)
	}
	if got := primaryDept(t, env, id); got != to {
		t.Errorf("main department = %d, want %d", got, to)
	}
}

// TestAnEffectiveDateTheRecordCannotTellApartIsRefused: a day in the future is a plan, and a day between two recorded
// changes would make the record say two things about the same stretch. Both are refused rather than guessed at.
func TestAnEffectiveDateTheRecordCannotTellApartIsRefused(t *testing.T) {
	env := testutil.New(t)
	from := env.Department(t, "T-生效日原部门", 0)
	to := env.Department(t, "T-生效日新部门", 0)
	third := env.Department(t, "T-生效日第三部门", 0)
	id := idOf(createEmp(t, env, map[string]any{
		"name": "生效日被拒的人", "hire_date": "2024-03-01",
		"department_ids": []int{from}, "primary_dept_id": from,
	}))

	move := func(dept int, date string) *testutil.Resp {
		return env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id),
			map[string]any{"department_ids": []int{dept}, "primary_dept_id": dept, "effective_date": date})
	}

	wantCoded(t, move(to, "2099-01-01"), 400, "REQUEST_FIELD_INVALID", map[string]any{"field": "effective_date"})

	// a recorded change in the middle of the year, then a day before it but after the hiring date
	want(t, move(to, "2025-01-01"), 200)
	wantCoded(t, move(third, "2024-09-01"), 400, "REQUEST_FIELD_INVALID", map[string]any{"field": "effective_date"})

	// the record did not move because of the refused edits
	if got := primaryDept(t, env, id); got != to {
		t.Errorf("main department = %d, want %d (a refused edit writes nothing)", got, to)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_postings WHERE employee_id = $1 AND department_id = $2`, id, third); n != 0 {
		t.Errorf("the refused department was recorded anyway: %d rows", n)
	}
}

// TestADayBeforeTheRecordStartsIsTheFirstDayOfIt: someone with a record from March who is said to have been elsewhere
// since January did not move in January — the arrangement is what it was from their first day.
func TestADayBeforeTheRecordStartsIsTheFirstDayOfIt(t *testing.T) {
	env := testutil.New(t)
	from := env.Department(t, "T-夹紧原部门", 0)
	to := env.Department(t, "T-夹紧新部门", 0)
	id := idOf(createEmp(t, env, map[string]any{
		"name": "夹紧生效日的人", "hire_date": "2024-03-01",
		"department_ids": []int{from}, "primary_dept_id": from,
	}))

	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{
		"department_ids": []int{to}, "primary_dept_id": to, "effective_date": "2023-01-01",
	}), 200)

	record := postingsOf(t, env, id)
	if len(record) != 1 || record[0].DepartmentID != to || day(t, record[0].ValidFrom) != "2024-03-01" {
		t.Fatalf("want one stretch in the new department from the hiring date, got %+v", record)
	}
}

// The date is a date: a malformed one is the employee date error, like every other date the form sends.
func TestAnEffectiveDateThatIsNotADateIsRefused(t *testing.T) {
	env := testutil.New(t)
	home := env.Department(t, "T-日期格式部门", 0)
	id := env.Employee(t, "日期写错的人", home)

	r := env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), map[string]any{
		"department_ids": []int{home}, "effective_date": "2025-13-01",
	})
	wantCoded(t, r, 400, "EMPLOYEE_DATE_INVALID", map[string]any{"field": "effective_date"})
}
