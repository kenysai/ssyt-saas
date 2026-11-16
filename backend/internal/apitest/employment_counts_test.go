//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// companyOf reads one company of the list by id, so a count can be asserted without knowing the seed.
func companyOf(t *testing.T, env *testutil.Env, id int) map[string]any {
	t.Helper()
	r := env.Do(t, testutil.Admin, "GET", "/api/companies", nil)
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	for _, it := range items {
		if idOf(it) == id {
			return it
		}
	}
	t.Fatalf("company %d is not in the list", id)
	return nil
}

// workplaceOf reads one workplace of the list by id, for the same reason as companyOf.
func workplaceOf(t *testing.T, env *testutil.Env, id int) map[string]any {
	t.Helper()
	for _, it := range listWorkplaces(t, env, testutil.Admin, "") {
		if idOf(it) == id {
			return it
		}
	}
	t.Fatalf("workplace %d is not in the list", id)
	return nil
}

// The company card counts the people employed today, because that is what "this company" means. Its delete guard
// has to count every record instead: a former employee still points at the company, and a delete that let go of
// them would leave a record with a deleted company.
func TestCompanyCountsTodayWhileDeleteGuardCountsEveryRecord(t *testing.T) {
	env := testutil.New(t)
	cid := env.Company(t, "Staffed", "S", 3, 1)
	current := env.Employee(t, "Comp-Current")
	left := env.Employee(t, "Comp-Left")
	env.Exec(t, `UPDATE employees SET company_id = $1, hire_date = business_today() - 400 WHERE id = $2`, cid, current)
	env.Exec(t, `UPDATE employees SET company_id = $1, hire_date = business_today() - 400, status = 'resigned',
		resign_date = business_today() - 30 WHERE id = $2`, cid, left)

	if got := companyOf(t, env, cid)["employee_count"]; got != float64(1) {
		t.Fatalf("employee_count = %v, want 1 (the person employed today)", got)
	}

	// The resigned one still belongs to the company, so the delete is refused.
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(cid), nil), 409, "COMPANY_HAS_EMPLOYEES")

	// The guard cannot follow the count: a company whose only record is a former employee reads 0 and still may not
	// be deleted.
	former := env.Company(t, "Only-Former", "F", 3, 1)
	onlyLeft := env.Employee(t, "Comp-Only-Left")
	env.Exec(t, `UPDATE employees SET company_id = $1, hire_date = business_today() - 400, status = 'resigned',
		resign_date = business_today() - 30 WHERE id = $2`, former, onlyLeft)
	if got := companyOf(t, env, former)["employee_count"]; got != float64(0) {
		t.Fatalf("employee_count = %v, want 0 (nobody employed today)", got)
	}
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(former), nil), 409, "COMPANY_HAS_EMPLOYEES")
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(onlyLeft), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(former), nil), 204)

	// Only when the record is gone may the company go.
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(left), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(current), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(cid), nil), 204)
}

// The workplace count is the people employed today; the guard is not, for the same reason as the company's.
func TestWorkplaceCountsTodayWhileDeleteGuardCountsEveryRecord(t *testing.T) {
	env := testutil.New(t)
	wid := env.Workplace(t, env.DefaultCompanyID(t), "T-Workplace-Staffed")
	current := env.Employee(t, "Wp-Current")
	left := env.Employee(t, "Wp-Left")
	env.Exec(t, `UPDATE employees SET workplace_id = $1, hire_date = business_today() - 400 WHERE id = $2`, wid, current)
	env.Exec(t, `UPDATE employees SET workplace_id = $1, hire_date = business_today() - 400, status = 'resigned',
		resign_date = business_today() - 30 WHERE id = $2`, wid, left)

	if got := workplaceOf(t, env, wid)["employee_count"]; got != float64(1) {
		t.Fatalf("employee_count = %v, want 1 (the person employed today)", got)
	}
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(wid), nil), 409, "WORKPLACE_HAS_EMPLOYEES")

	// Like the company's, the guard cannot follow the displayed count: a workplace whose only record is a former
	// employee reads 0 and still may not be deleted.
	former := env.Workplace(t, env.DefaultCompanyID(t), "T-Workplace-Only-Former")
	onlyLeft := env.Employee(t, "Wp-Only-Left")
	env.Exec(t, `UPDATE employees SET workplace_id = $1, hire_date = business_today() - 400, status = 'resigned',
		resign_date = business_today() - 30 WHERE id = $2`, former, onlyLeft)
	if got := workplaceOf(t, env, former)["employee_count"]; got != float64(0) {
		t.Fatalf("employee_count = %v, want 0 (nobody employed today)", got)
	}
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(former), nil), 409, "WORKPLACE_HAS_EMPLOYEES")
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(onlyLeft), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(former), nil), 204)

	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(left), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/employees/"+itoa(current), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(wid), nil), 204)
}

// A Base地 in the list counts the people employed today who work from it.
func TestBaseCityCountsToday(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	legacyCity(t, env, "T-City-Count", 10) // a row the dictionary does not know: its count follows the texts
	current, left := env.Employee(t, "City-Current"), env.Employee(t, "City-Left")
	env.Exec(t, `UPDATE employees SET base_city = 'T-City-Count', hire_date = business_today() - 400 WHERE id = $1`, current)
	env.Exec(t, `UPDATE employees SET base_city = 'T-City-Count', hire_date = business_today() - 400, status = 'resigned',
		resign_date = business_today() - 30 WHERE id = $1`, left)

	if got := listCities(t, env, testutil.Admin, "")[0]["employee_count"]; got != float64(1) {
		t.Fatalf("employee_count = %v, want 1 (the person employed today)", got)
	}
}

// The department tree says how many people are in a department today; the usage the delete dialog shows counts
// every record, because deleting the department moves all of them.
func TestDepartmentCountsTodayWhileUsageCountsEveryRecord(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	env.Employee(t, "Dept-Current", child, root)
	left := env.Employee(t, "Dept-Left", child, root)
	env.Exec(t, `UPDATE employees SET status = 'resigned', resign_date = business_today() - 30 WHERE id = $1`, left)

	r := env.Do(t, testutil.Admin, "GET", "/api/departments/tree", nil)
	want(t, r, 200)
	var body struct {
		Departments []*treeNode `json:"departments"`
	}
	r.Decode(t, &body)
	counts := memberCounts(body.Departments, map[int]*int{})
	for id, expected := range map[int]int{root: 1, child: 1} {
		if got := counts[id]; got == nil || *got != expected {
			t.Errorf("department %d: member_count = %v, want %d", id, got, expected)
		}
	}

	r = env.Do(t, testutil.Admin, "GET", "/api/departments/"+itoa(child)+"/usage", nil)
	want(t, r, 200)
	if got := r.Map(t)["member_count"]; got != float64(2) {
		t.Fatalf("usage member_count = %v, want 2 (every record, the resigned one included)", got)
	}
}

// Every view that answers "how many people are here today" must give the same number: the dashboard, the employee
// list, the company card and the department tree. They are separate queries in separate modules, so the only thing
// keeping them together is that all four read employment.EmployedOn — this fails the moment one of them drifts back
// to status = 'active', which is what the whole change was about.
func TestTodaysHeadcountAgreesAcrossViews(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	root, child, _ := env.DeptTree(t)
	env.Employee(t, "Agree-Current", child, root)
	leaving := env.Employee(t, "Agree-Leaving", child, root)
	left := env.Employee(t, "Agree-Left", child, root)
	// A resignation next month is still on the payroll today; one a month ago is not.
	env.Exec(t, `UPDATE employees SET status = 'resigned', resign_date = business_today() + 30 WHERE id = $1`, leaving)
	env.Exec(t, `UPDATE employees SET status = 'resigned', resign_date = business_today() - 30 WHERE id = $1`, left)

	heads := float64(2)

	r := env.Do(t, testutil.Admin, "GET", "/api/reports/dashboard", nil)
	want(t, r, 200)
	if got := r.Map(t)["stats"].(map[string]any)["active_employees"]; got != heads {
		t.Errorf("dashboard active_employees = %v, want %v", got, heads)
	}

	r = env.Do(t, testutil.Admin, "GET", "/api/employees?employment=current", nil)
	want(t, r, 200)
	if got := r.Map(t)["total"]; got != heads {
		t.Errorf("employee list(employment=current) total = %v, want %v", got, heads)
	}

	if got := companyOf(t, env, cid)["employee_count"]; got != heads {
		t.Errorf("company %d employee_count = %v, want %v", cid, got, heads)
	}

	r = env.Do(t, testutil.Admin, "GET", "/api/departments/tree", nil)
	want(t, r, 200)
	var body struct {
		Departments []*treeNode `json:"departments"`
	}
	r.Decode(t, &body)
	if got := memberCounts(body.Departments, map[int]*int{})[child]; got == nil || *got != int(heads) {
		t.Errorf("department %d member_count = %v, want %v", child, got, heads)
	}
}
