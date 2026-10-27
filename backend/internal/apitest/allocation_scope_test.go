//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// "Department" data scope: a role limited to its own department sees only the employees of that department and
// of its sub-departments, and their assignments, adjustments and allocation figures. The department comes from
// the account's employee (users.employee_id -> employee_departments), not from the account.
type scopeFixture struct {
	env                    *testutil.Env
	scoped, everyone       testutil.Identity
	me, sub, outsideRoot   int // the scoped user's own employee, one in a sub-department, one elsewhere
	outsideSibling         int
	project                int
	aMe, aSub, aRoot, aSib int // their assignments
}

func newScopeFixture(t *testing.T) *scopeFixture {
	env := testutil.New(t)
	root, child, grand := env.DeptTree(t)
	sibling := env.Department(t, "T-Sibling", root)
	f := &scopeFixture{env: env}
	f.me = env.Employee(t, "me", child)
	f.sub = env.Employee(t, "in-sub-department", grand)
	f.outsideRoot = env.Employee(t, "outside-root", root)
	f.outsideSibling = env.Employee(t, "outside-sibling", sibling)
	f.project = env.Project(t, env.Client(t, "C"), "P1", "P1")
	f.aMe = env.Assignment(t, f.me, f.project, 100, "2024-01-01", "")
	f.aSub = env.Assignment(t, f.sub, f.project, 100, "2024-01-01", "")
	f.aRoot = env.Assignment(t, f.outsideRoot, f.project, 100, "2024-01-01", "")
	f.aSib = env.Assignment(t, f.outsideSibling, f.project, 100, "2024-01-01", "")

	// a role that may view, edit and withdraw allocations, limited to its department
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_alloc_dept','t_alloc_dept','',false,'department')
		ON CONFLICT (code) DO UPDATE SET data_scope='department'`)
	env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code='t_alloc_dept')`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code='t_alloc_dept' AND p.code IN ('allocation:view','allocation:edit','allocation:withdraw','project:view','report:view')`)
	f.scoped = env.CreateUser(t, "u-scoped", f.me, "t_alloc_dept")
	f.everyone = env.CreateUser(t, "u-everyone", 0, "project_manager") // scope all
	return f
}

func employeeIDs(rows []map[string]any) map[int]bool {
	out := map[int]bool{}
	for _, r := range rows {
		out[int(r["employee_id"].(float64))] = true
	}
	return out
}

func (f *scopeFixture) monthlyEmployees(t *testing.T, who testutil.Identity) map[int]bool {
	t.Helper()
	r := f.env.Do(t, who, "GET", "/api/allocations/monthly?month=2024-03", nil)
	want(t, r, 200)
	var rows []map[string]any
	r.Decode(t, &rows)
	return employeeIDs(rows)
}

func TestDepartmentScopeLimitsWhoseAllocationsAreSeen(t *testing.T) {
	f := newScopeFixture(t)
	env := f.env

	// assignments: own department and sub-department only
	list := listPage(t, env.Do(t, f.scoped, "GET", "/api/allocations/assignments?page_size=100", nil))
	if got := employeeIDs(list.Items); list.Total != 2 || !got[f.me] || !got[f.sub] || got[f.outsideRoot] || got[f.outsideSibling] {
		t.Fatalf("scoped assignments: total=%d %v", list.Total, got)
	}
	if all := listPage(t, env.Do(t, f.everyone, "GET", "/api/allocations/assignments?page_size=100", nil)); all.Total != 4 {
		t.Fatalf("a role with scope all sees everyone, total=%d", all.Total)
	}

	// the monthly figures, the anomalies and who is unallocated cover the same people
	if got := f.monthlyEmployees(t, f.scoped); len(got) != 2 || !got[f.me] || !got[f.sub] {
		t.Fatalf("scoped monthly view: %v", got)
	}
	if got := f.monthlyEmployees(t, f.everyone); len(got) != 4 {
		t.Fatalf("monthly view for everyone: %v", got)
	}
	env.Exec(t, `INSERT INTO project_assignments (employee_id, project_id, status, join_date, allocation_pct)
		VALUES ($1, $2, 'active', '2024-01-01', 100)`, f.outsideRoot, env.Project(t, env.Client(t, "C2"), "P2", "P2")) // outside-root now over-allocated
	anomalies := func(who testutil.Identity) []map[string]any {
		r := env.Do(t, who, "GET", "/api/allocations/anomalies?month=2024-03", nil)
		want(t, r, 200)
		var res struct {
			Issues []map[string]any `json:"issues"`
		}
		r.Decode(t, &res)
		return res.Issues
	}
	if n := len(anomalies(f.everyone)); n != 1 {
		t.Fatalf("setup: anomalies for everyone: %d", n)
	}
	if n := len(anomalies(f.scoped)); n != 0 {
		t.Fatalf("an anomaly outside the scope must not be shown: %d", n)
	}
	outside := env.Employee(t, "unallocated-outside", env.Department(t, "T-Elsewhere", 0))
	var rootDept int
	_ = env.Pool.QueryRow(t.Context(), `SELECT department_id FROM employee_departments WHERE employee_id=$1`, f.me).Scan(&rootDept)
	inside := env.Employee(t, "unallocated-inside", rootDept)
	r := env.Do(t, f.scoped, "GET", "/api/allocations/unallocated?month=2024-03", nil)
	want(t, r, 200)
	var un struct {
		Employees []map[string]any `json:"employees"`
	}
	r.Decode(t, &un)
	seen := map[int]bool{}
	for _, e := range un.Employees {
		seen[int(e["id"].(float64))] = true
	}
	if seen[outside] || !seen[inside] {
		t.Fatalf("unallocated: outside=%v inside=%v (want false/true)", seen[outside], seen[inside])
	}

	// one employee's figures, one project's members
	want(t, env.Do(t, f.scoped, "GET", "/api/allocations/employee/"+itoa(f.sub)+"?month=2024-03", nil), 200)
	want(t, env.Do(t, f.scoped, "GET", "/api/allocations/employee/"+itoa(f.outsideRoot)+"?month=2024-03", nil), 404)
	pr := env.Do(t, f.scoped, "GET", "/api/allocations/project/"+itoa(f.project)+"?month=2024-03", nil)
	want(t, pr, 200)
	var members []map[string]any
	pr.Decode(t, &members)
	if got := employeeIDs(members); len(got) != 2 || got[f.outsideRoot] || got[f.outsideSibling] {
		t.Fatalf("project members in the scope: %v", got)
	}
}

func TestDepartmentScopeHidesOtherDepartmentsAssignmentsFromChanges(t *testing.T) {
	f := newScopeFixture(t)
	env := f.env
	id := itoa(f.aRoot)

	// reading and every kind of change: an assignment outside the scope does not exist for this role
	want(t, env.Do(t, f.scoped, "GET", "/api/allocations/assignments/"+id, nil), 404)
	want(t, env.Do(t, f.scoped, "PUT", "/api/allocations/assignments/"+id, map[string]any{"role": "x"}), 404)
	want(t, env.Do(t, f.scoped, "POST", "/api/allocations/assignments/"+id+"/leave", map[string]any{"leave_date": "2024-06-01"}), 404)
	want(t, env.Do(t, f.scoped, "POST", "/api/allocations/assignments/"+id+"/withdraw", map[string]any{"reason": "x"}), 404)
	want(t, env.Do(t, f.scoped, "POST", "/api/allocations/assignments", map[string]any{
		"employee_id": f.outsideSibling, "project_id": f.project, "join_date": "2025-01-01", "allocation_pct": 100}), 404)
	want(t, env.Do(t, f.scoped, "POST", "/api/allocations/rebalance", map[string]any{
		"employee_id": f.outsideRoot, "shares": []map[string]any{{"assignment_id": f.aRoot, "allocation_pct": 100}}}), 404)
	want(t, env.Do(t, f.scoped, "POST", "/api/allocations/adjustments", map[string]any{
		"assignment_id": f.aRoot, "month": "2024-03", "adjusted_pct": 50, "reason": "x"}), 404)
	if n := env.QueryInt(t, `SELECT count(*) FROM project_assignments WHERE id=$1 AND status='active' AND deleted_at IS NULL AND role IS NULL`, f.aRoot); n != 1 {
		t.Fatal("a refused change must leave the assignment as it was")
	}

	// the same calls on an assignment inside the scope work
	own := itoa(f.aSub)
	want(t, env.Do(t, f.scoped, "GET", "/api/allocations/assignments/"+own, nil), 200)
	want(t, env.Do(t, f.scoped, "POST", "/api/allocations/assignments/"+own+"/withdraw", map[string]any{"reason": "mistake"}), 200)
}

func TestDepartmentScopeHeadcountAndAnAccountWithoutADepartment(t *testing.T) {
	f := newScopeFixture(t)
	env := f.env
	count := func(who testutil.Identity) int {
		r := env.Do(t, who, "GET", "/api/projects", nil)
		want(t, r, 200)
		for _, p := range listPage(t, r).Items {
			if p["name"] == "P1" {
				return int(p["member_count"].(float64))
			}
		}
		t.Fatal("project P1 missing")
		return -1
	}
	// the headcount agrees with the member list the same request gets
	if n := count(f.scoped); n != 2 {
		t.Fatalf("scoped headcount: %d, want 2", n)
	}
	if n := count(f.everyone); n != 4 {
		t.Fatalf("headcount for everyone: %d, want 4", n)
	}

	// an account whose employee has no department, or no employee at all, sees nobody (never everybody)
	lonely := env.Employee(t, "no-department")
	noDept := env.CreateUser(t, "u-no-dept", lonely, "t_alloc_dept")
	noLink := env.CreateUser(t, "u-no-link", 0, "t_alloc_dept")
	for name, who := range map[string]testutil.Identity{"employee without department": noDept, "account without employee": noLink} {
		if p := listPage(t, env.Do(t, who, "GET", "/api/allocations/assignments", nil)); p.Total != 0 {
			t.Errorf("%s: assignments %d, want none", name, p.Total)
		}
		if got := f.monthlyEmployees(t, who); len(got) != 0 {
			t.Errorf("%s: monthly view %v, want none", name, got)
		}
		if n := count(who); n != 0 {
			t.Errorf("%s: headcount %d, want 0", name, n)
		}
	}
}

func TestDepartmentScopeAlsoLimitsTheEmployeeAllocationReport(t *testing.T) {
	f := newScopeFixture(t)
	names := func(who testutil.Identity) map[string]bool {
		r := f.env.Do(t, who, "GET", "/api/reports/employee-allocation?month=2024-03&page_size=100", nil)
		want(t, r, 200)
		out := map[string]bool{}
		for _, it := range items(t, r.Map(t)) {
			out[it["employee_name"].(string)] = true
		}
		return out
	}
	got := names(f.scoped)
	if len(got) != 2 || !got["me"] || !got["in-sub-department"] {
		t.Fatalf("scoped report: %v", got)
	}
	if all := names(f.everyone); len(all) != 4 {
		t.Fatalf("report for everyone: %v", all)
	}
}

func TestHRProfileScopeAndPermissionEnforcement(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	empInDept := env.Employee(t, "emp-in-dept", child)
	empOutside := env.Employee(t, "emp-outside", root)

	admin := env.CreateUser(t, "u-admin-hr", 0, "admin")
	// Admin sets salary for both employees
	want(t, env.Do(t, admin, "PUT", "/api/employees/"+itoa(empInDept)+"/hr-profile", map[string]any{
		"salary": 25000, "salary_frequency": "monthly", "effective_date": "2025-01-01",
	}), 200)
	want(t, env.Do(t, admin, "PUT", "/api/employees/"+itoa(empOutside)+"/hr-profile", map[string]any{
		"salary": 30000, "salary_frequency": "monthly", "effective_date": "2025-01-01",
	}), 200)

	// 1. System 'manager' role (data_scope = department, NO employee:view-salary) cannot view salary
	sysMgrUser := env.CreateUser(t, "u-sys-mgr", empInDept, "manager")
	want(t, env.Do(t, sysMgrUser, "GET", "/api/employees/"+itoa(empInDept)+"/hr-profile", nil), 403)

	// The recruiter role onboards people - the birth date comes with it - but reads no pay (000209, 000210).
	env.Exec(t, `UPDATE employees SET birth_date='1990-05-01' WHERE id=$1`, empInDept)
	hrUser := env.CreateUser(t, "u-sys-hr", 0, "hr")
	want(t, env.Do(t, hrUser, "GET", "/api/employees/"+itoa(empInDept)+"/hr-profile", nil), 403)
	if emp := env.Do(t, hrUser, "GET", "/api/employees/"+itoa(empInDept), nil).Map(t); emp["birth_date"] == nil {
		t.Error("hr lost the personal fields it onboards with")
	}
	roleWithScope(t, env, "t_fields_all", "all", "employee:view")
	fieldsUser := env.CreateUser(t, "u-fields", 0, "t_fields_all")
	if emp := env.Do(t, fieldsUser, "GET", "/api/employees/"+itoa(empInDept), nil).Map(t); emp["birth_date"] != nil {
		t.Errorf("a role without employee:view-sensitive read a personal field: %v", emp["birth_date"])
	}

	// 2. System 'bu_leader' role (业务线负责人: data_scope = department, has employee:view-salary + employee:edit)
	buLeaderUser := env.CreateUser(t, "u-bu-leader", empInDept, "bu_leader")

	// Business line leader can view own department/subtree employee's salary
	want(t, env.Do(t, buLeaderUser, "GET", "/api/employees/"+itoa(empInDept)+"/hr-profile", nil), 200)
	// Business line leader cannot view outside department employee's salary (404 due to checkScopeAccess)
	want(t, env.Do(t, buLeaderUser, "GET", "/api/employees/"+itoa(empOutside)+"/hr-profile", nil), 404)
	// Business line leader cannot edit salary even though they hold employee:edit (403 FORBIDDEN because data_scope != 'all')
	want(t, env.Do(t, buLeaderUser, "PUT", "/api/employees/"+itoa(empInDept)+"/hr-profile", map[string]any{
		"salary": 28000, "salary_frequency": "monthly",
	}), 403)

	// 2. Finance director (data_scope = all, has employee:view + employee:view-salary, no employee:edit)
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_fin_hr','t_fin_hr','',false,'all')
		ON CONFLICT (code) DO UPDATE SET data_scope='all'`)
	env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code='t_fin_hr')`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code='t_fin_hr' AND p.code IN ('employee:view','employee:view-salary')`)
	finUser := env.CreateUser(t, "u-fin-hr", 0, "t_fin_hr")

	// Finance director can view all employees' salaries
	want(t, env.Do(t, finUser, "GET", "/api/employees/"+itoa(empInDept)+"/hr-profile", nil), 200)
	want(t, env.Do(t, finUser, "GET", "/api/employees/"+itoa(empOutside)+"/hr-profile", nil), 200)
	// Finance director cannot edit salary (403 FORBIDDEN)
	want(t, env.Do(t, finUser, "PUT", "/api/employees/"+itoa(empInDept)+"/hr-profile", map[string]any{
		"salary": 28000, "salary_frequency": "monthly",
	}), 403)

	// 3. Project manager with own scope (even if accidentally given employee:view-salary, own scope is rejected)
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_pm_hr','t_pm_hr','',false,'own')
		ON CONFLICT (code) DO UPDATE SET data_scope='own'`)
	env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code='t_pm_hr')`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code='t_pm_hr' AND p.code IN ('employee:view','employee:view-salary')`)
	pmUser := env.CreateUser(t, "u-pm-hr", empInDept, "t_pm_hr")

	want(t, env.Do(t, pmUser, "GET", "/api/employees/"+itoa(empInDept)+"/hr-profile", nil), 404)
}

