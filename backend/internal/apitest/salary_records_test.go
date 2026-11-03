//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

type salaryRow struct {
	ID        int     `json:"id"`
	Kind      string  `json:"kind"`
	Salary    float64 `json:"salary"`
	Frequency string  `json:"salary_frequency"`
	Status    string  `json:"status"`
	CreatedBy string  `json:"created_by"`
}

func salaryPath(emp int) string { return "/api/employees/" + itoa(emp) + "/salary-records" }

func listSalary(t *testing.T, env *testutil.Env, id testutil.Identity, emp int) []salaryRow {
	t.Helper()
	r := env.Do(t, id, "GET", salaryPath(emp), nil)
	want(t, r, 200)
	var rows []salaryRow
	r.Decode(t, &rows)
	return rows
}

func dayFromNow(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }

// The first record is the onboarding pay, the next ones are adjustments, and the status says which row is in force.
func TestSalaryRecordsHistoryAndCurrent(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "薪资员工")

	if rows := listSalary(t, env, testutil.Admin, emp); len(rows) != 0 {
		t.Fatalf("a new employee has no pay history: %v", rows)
	}
	want(t, env.Do(t, testutil.Admin, "POST", salaryPath(emp), map[string]any{"salary": 20000, "effective_date": "2024-01-01", "reason": "入职"}), 201)
	want(t, env.Do(t, testutil.Admin, "POST", salaryPath(emp), map[string]any{"salary": 24000, "salary_frequency": "monthly", "effective_date": "2025-01-01", "reason": "转正"}), 201)
	want(t, env.Do(t, testutil.Admin, "POST", salaryPath(emp), map[string]any{"salary": 30000, "effective_date": dayFromNow(30), "reason": "晋升"}), 201)

	rows := listSalary(t, env, testutil.Admin, emp)
	if len(rows) != 3 {
		t.Fatalf("rows: %v", rows)
	}
	// newest effective date first: pending, current, past
	if rows[0].Status != "pending" || rows[0].Salary != 30000 || rows[0].Kind != "adjustment" {
		t.Errorf("the future adjustment is pending: %+v", rows[0])
	}
	if rows[1].Status != "current" || rows[1].Salary != 24000 {
		t.Errorf("the latest one not in the future is the current pay: %+v", rows[1])
	}
	if rows[2].Status != "past" || rows[2].Kind != "onboarding" || rows[2].Salary != 20000 || rows[2].Frequency != "monthly" {
		t.Errorf("the first record is the onboarding pay, frequency defaults to monthly: %+v", rows[2])
	}
	if rows[2].CreatedBy == "" {
		t.Error("the recorder is kept")
	}
}

// An earlier effective date than the onboarding one is allowed (backfilling), a second row on the same date is not.
func TestSalaryRecordsRefuseBadInput(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "薪资校验")
	p := salaryPath(emp)
	want(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 20000, "effective_date": "2024-01-01"}), 201)

	wantErr(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 21000, "effective_date": "2024-01-01"}), 409, "EMPLOYEE_SALARY_DATE_TAKEN")
	wantErr(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 21000, "effective_date": "01/02/2024"}), 400, "EMPLOYEE_EFFECTIVE_DATE_INVALID")
	wantErr(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 21000, "salary_frequency": "weekly", "effective_date": "2024-02-01"}), 400, "EMPLOYEE_SALARY_FREQUENCY_INVALID")
	want(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 0, "effective_date": "2024-02-01"}), 400)
	want(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": -5, "effective_date": "2024-02-01"}), 400)
	want(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 21000}), 400)
	want(t, env.Do(t, testutil.Admin, "POST", p, map[string]any{"salary": 21000, "effective_date": "2024-02-01", "reason": string(make([]rune, 501))}), 400)
	wantErr(t, env.Do(t, testutil.Admin, "POST", salaryPath(999999), map[string]any{"salary": 1, "effective_date": "2024-02-01"}), 404, "EMPLOYEE_NOT_FOUND")

	if n := env.QueryInt(t, `SELECT count(*) FROM employee_salary_records WHERE employee_id = $1`, emp); n != 1 {
		t.Fatalf("a refused record was stored: %d rows", n)
	}
}

// A wrong entry is deleted and entered again; the audit row names the record but never the amount.
func TestSalaryRecordsDeleteAndAudit(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "薪资删除")
	r := env.Do(t, testutil.Admin, "POST", salaryPath(emp), map[string]any{"salary": 987654, "effective_date": "2024-01-01"})
	want(t, r, 201)
	id := idOf(r.Map(t))

	wantErr(t, env.Do(t, testutil.Admin, "DELETE", salaryPath(emp)+"/999999", nil), 404, "EMPLOYEE_SALARY_RECORD_NOT_FOUND")
	other := env.Employee(t, "别人")
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", salaryPath(other)+"/"+itoa(id), nil), 404, "EMPLOYEE_SALARY_RECORD_NOT_FOUND")

	want(t, env.Do(t, testutil.Admin, "DELETE", salaryPath(emp)+"/"+itoa(id), nil), 200)
	if rows := listSalary(t, env, testutil.Admin, emp); len(rows) != 0 {
		t.Fatalf("not deleted: %v", rows)
	}
	// entering it again is the onboarding pay again
	want(t, env.Do(t, testutil.Admin, "POST", salaryPath(emp), map[string]any{"salary": 20000, "effective_date": "2024-01-01"}), 201)
	if rows := listSalary(t, env, testutil.Admin, emp); len(rows) != 1 || rows[0].Kind != "onboarding" {
		t.Fatalf("re-entered: %v", rows)
	}

	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND field_name = 'salary_record'`, emp); n != 3 {
		t.Fatalf("add, delete, add are three audit rows, got %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND (remark LIKE '%987654%' OR old_value LIKE '%987654%' OR new_value LIKE '%987654%')`, emp); n != 0 {
		t.Fatal("the amount is in the employee audit log")
	}
}

// Who may read and who may write the pay, by the roles the migrations seed:
// admin and hr_director write it (they held employee:edit with scope all), bu_leader and finance read it, hr
// reads nothing.
func TestSalaryRecordsPermissionMatrix(t *testing.T) {
	env := testutil.New(t)
	root, child, _ := env.DeptTree(t)
	inDept := env.Employee(t, "部门内", child)
	outside := env.Employee(t, "部门外", root)
	want(t, env.Do(t, testutil.Admin, "POST", salaryPath(inDept), map[string]any{"salary": 20000, "effective_date": "2024-01-01"}), 201)
	want(t, env.Do(t, testutil.Admin, "POST", salaryPath(outside), map[string]any{"salary": 30000, "effective_date": "2024-01-01"}), 201)
	body := map[string]any{"salary": 22000, "effective_date": "2025-01-01"}

	hrDirector := env.CreateUser(t, "u-hrd", 0, "hr_director")
	want(t, env.Do(t, hrDirector, "GET", salaryPath(outside), nil), 200)
	want(t, env.Do(t, hrDirector, "POST", salaryPath(outside), body), 201)

	// hr: no pay at all
	hr := env.CreateUser(t, "u-hr", 0, "hr")
	want(t, env.Do(t, hr, "GET", salaryPath(inDept), nil), 403)
	want(t, env.Do(t, hr, "POST", salaryPath(inDept), body), 403)

	// manager: no pay
	mgr := env.CreateUser(t, "u-mgr", inDept, "manager")
	want(t, env.Do(t, mgr, "GET", salaryPath(inDept), nil), 403)

	// bu_leader reads inside the department subtree only, and never writes
	bu := env.CreateUser(t, "u-bu", inDept, "bu_leader")
	want(t, env.Do(t, bu, "GET", salaryPath(inDept), nil), 200)
	want(t, env.Do(t, bu, "GET", salaryPath(outside), nil), 404)
	want(t, env.Do(t, bu, "POST", salaryPath(inDept), body), 403)
	want(t, env.Do(t, bu, "DELETE", salaryPath(inDept)+"/1", nil), 403)

	// a role with view-salary but not edit-salary reads and cannot write
	roleWithScope(t, env, "t_fin_pay", "all", "employee:view", "employee:view-salary")
	fin := env.CreateUser(t, "u-fin-pay", 0, "t_fin_pay")
	want(t, env.Do(t, fin, "GET", salaryPath(outside), nil), 200)
	want(t, env.Do(t, fin, "POST", salaryPath(outside), body), 403)

	// edit-salary inside a department scope writes inside that scope only
	env.Exec(t, `UPDATE roles SET data_scope = 'department' WHERE code = 't_dept_pay'`)
	roleWithScope(t, env, "t_dept_pay", "all", "employee:view", "employee:view-salary", "employee:edit-salary")
	env.Exec(t, `UPDATE roles SET data_scope = 'department' WHERE code = 't_dept_pay'`)
	dp := env.CreateUser(t, "u-dept-pay", inDept, "t_dept_pay")
	want(t, env.Do(t, dp, "POST", salaryPath(inDept), map[string]any{"salary": 25000, "effective_date": "2026-01-01"}), 201)
	want(t, env.Do(t, dp, "POST", salaryPath(outside), map[string]any{"salary": 25000, "effective_date": "2026-01-01"}), 404)

	// own scope never sees pay, even when granted the permission
	roleWithScope(t, env, "t_own_pay", "all", "employee:view", "employee:view-salary", "employee:edit-salary")
	env.Exec(t, `UPDATE roles SET data_scope = 'own' WHERE code = 't_own_pay'`)
	own := env.CreateUser(t, "u-own-pay", inDept, "t_own_pay")
	want(t, env.Do(t, own, "GET", salaryPath(inDept), nil), 404)
	want(t, env.Do(t, own, "POST", salaryPath(inDept), body), 404)

	// nobody signed in / no permission
	want(t, env.Do(t, testutil.Anonymous, "GET", salaryPath(inDept), nil), 401)
	none := env.CreateUser(t, "u-none-pay", 0, "t_none")
	want(t, env.Do(t, none, "GET", salaryPath(inDept), nil), 403)
}

// The migration gives employee:edit-salary to the roles that could write the pay before it existed, and to no
// other.
func TestSalaryEditPermissionSeededLikeTheOldRule(t *testing.T) {
	env := testutil.New(t)
	for _, c := range []struct {
		role string
		want int
	}{{"admin", 1}, {"hr_director", 1}, {"hr", 0}, {"bu_leader", 0}, {"manager", 0}, {"finance", 0}} {
		n := env.QueryInt(t, `SELECT count(*) FROM role_permissions rp JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
			WHERE r.code = $1 AND p.code = 'employee:edit-salary'`, c.role)
		if n != c.want {
			t.Errorf("%s holds employee:edit-salary = %d, want %d", c.role, n, c.want)
		}
	}
}
