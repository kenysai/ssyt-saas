//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestEmployeeErrorCodes(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 4, 1)
	dept := env.Department(t, "研发", 0)
	pid := env.Project(t, env.Client(t, "客户"), "项目", "P1")
	wp := env.Workplace(t, cid, "上海")
	off := env.Workplace(t, cid, "停用")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, off)
	otherWp := env.Workplace(t, other, "Beta HQ")
	emp := env.Employee(t, "在职", dept)
	env.Exec(t, `UPDATE employees SET employee_no = 'LIVE-1', wecom_userid = 'wx-live' WHERE id = $1`, emp)
	gone := env.Employee(t, "已删除")
	env.Exec(t, `UPDATE employees SET employee_no = 'GONE-1', deleted_at = NOW() WHERE id = $1`, gone)
	resigned := env.Employee(t, "已离职")
	env.Exec(t, `UPDATE employees SET status = 'resigned', resign_date = business_today() - 30 WHERE id = $1`, resigned)
	outOfScope := env.Employee(t, "别的部门") // in no department: outside t-dept's scope

	create := func(change func(m map[string]any)) map[string]any {
		m := map[string]any{"name": "新人"}
		if change != nil {
			change(m)
		}
		return m
	}
	path := "/api/employees/" + itoa(emp)
	before := env.QueryInt(t, `SELECT count(*) FROM employees`)

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "POST", path: "/api/employees", body: create(nil), status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/employees", body: create(nil), status: 403, code: "FORBIDDEN"},
		{name: "name missing", method: "POST", path: "/api/employees", body: map[string]any{"employee_no": "X"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "company as text", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["company_id"] = "我司" }),
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "company_id"}},
		{name: "unknown company", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["company_id"] = 999999 }),
			status: 400, code: "EMPLOYEE_COMPANY_NOT_FOUND"},
		{name: "unknown project", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["project_id"] = 999999 }),
			status: 400, code: "EMPLOYEE_PROJECT_NOT_FOUND"},
		{name: "unknown workplace", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["workplace_id"] = 999999 }),
			status: 400, code: "EMPLOYEE_WORKPLACE_NOT_FOUND"},
		{name: "inactive workplace", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["workplace_id"] = off }),
			status: 400, code: "EMPLOYEE_WORKPLACE_INACTIVE"},
		{name: "base city too long", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["base_city"] = strings.Repeat("城", 51) }),
			status: 400, code: "EMPLOYEE_BASE_CITY_TOO_LONG", details: map[string]any{"max": float64(50)}},
		{name: "employee number taken", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["employee_no"] = "LIVE-1" }),
			status: 409, code: "EMPLOYEE_NO_TAKEN"},
		{name: "employee number of a deleted employee", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["employee_no"] = "GONE-1" }),
			status: 409, code: "EMPLOYEE_NO_TAKEN"},
		{name: "WeCom account taken", method: "POST", path: "/api/employees", body: create(func(m map[string]any) { m["wecom_userid"] = "wx-live" }),
			status: 409, code: "EMPLOYEE_WECOM_USERID_TAKEN"},

		{name: "id not a number", method: "GET", path: "/api/employees/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown", method: "GET", path: "/api/employees/999999", status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "get deleted", method: "GET", path: "/api/employees/" + itoa(gone), status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "outside the data scope", id: testutil.User("t-dept"), method: "GET", path: "/api/employees/" + itoa(outOfScope), status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "list company_id not a number", method: "GET", path: "/api/employees?company_id=abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "company_id"}},
		{name: "list department_id not a number", method: "GET", path: "/api/employees?department_id=x", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "department_id"}},
		{name: "list workplace_id not a number", method: "GET", path: "/api/employees?workplace_id=abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "workplace_id"}},

		{name: "update unknown", method: "PUT", path: "/api/employees/999999", body: map[string]any{"name": "x"}, status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "update to an unknown company", method: "PUT", path: path, body: map[string]any{"company_id": 999999}, status: 400, code: "EMPLOYEE_COMPANY_NOT_FOUND"},
		{name: "update to an unknown department", method: "PUT", path: path, body: map[string]any{"department_ids": []int{999999}},
			status: 400, code: "EMPLOYEE_DEPARTMENT_NOT_FOUND", details: map[string]any{"id": float64(999999)}},
		{name: "delete unknown", method: "DELETE", path: "/api/employees/999999", status: 404, code: "EMPLOYEE_NOT_FOUND"},

		{name: "assign without a department", method: "POST", path: path + "/departments", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "department_id"}},
		{name: "assign an unknown department", method: "POST", path: path + "/departments", body: map[string]any{"department_id": 999999},
			status: 400, code: "EMPLOYEE_DEPARTMENT_NOT_FOUND", details: map[string]any{"id": float64(999999)}},
		{name: "assign to an unknown employee", method: "POST", path: "/api/employees/999999/departments", body: map[string]any{"department_id": dept},
			status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "remove a department id not a number", method: "DELETE", path: path + "/departments/x", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "dept_id"}},

		{name: "resign without a date", method: "POST", path: path + "/resign", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "resign_date"}},
		{name: "resign with a bad date", method: "POST", path: path + "/resign", body: map[string]any{"resign_date": "2026/01/02"},
			status: 400, code: "EMPLOYEE_RESIGN_DATE_INVALID"},
		{name: "resign twice", method: "POST", path: "/api/employees/" + itoa(resigned) + "/resign", body: map[string]any{"resign_date": "2026-01-02"},
			status: 400, code: "EMPLOYEE_ALREADY_RESIGNED"},
		{name: "resign unknown", method: "POST", path: "/api/employees/999999/resign", body: map[string]any{"resign_date": "2026-01-02"},
			status: 404, code: "EMPLOYEE_NOT_FOUND"},

		{name: "salary records of an unknown employee", method: "GET", path: "/api/employees/999999/salary-records", status: 404, code: "EMPLOYEE_NOT_FOUND"},
		{name: "salary record with a bad date", method: "POST", path: path + "/salary-records", body: map[string]any{"salary": 100, "effective_date": "01-02-2026"},
			status: 400, code: "EMPLOYEE_EFFECTIVE_DATE_INVALID"},

		{name: "import without rows", method: "POST", path: "/api/employees/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM employees`); n != before {
		t.Errorf("refused requests wrote employees: %d, want %d", n, before)
	}
	// the refused department change must not have taken the employee out of their department
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_departments WHERE employee_id = $1 AND department_id = $2`, emp, dept); n != 1 {
		t.Error("a refused department change removed the employee's department")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND status = 'active' AND company_id = $2 AND workplace_id IS NULL`, emp, cid); n != 1 {
		t.Error("a refused update changed the employee")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_salary_records WHERE employee_id = $1`, emp); n != 0 {
		t.Error("a refused salary record was written")
	}

	// 000213 decoupled the workplace from the employee's own company: another company's active workplace is valid.
	created := env.Do(t, testutil.Admin, "POST", "/api/employees", create(func(m map[string]any) { m["workplace_id"] = otherWp }))
	if created.Status != 201 {
		t.Fatalf("an employee could not take another company's workplace: %s", created.String())
	}
	moved := env.Do(t, testutil.Admin, "PUT", path, map[string]any{"workplace_id": otherWp})
	if moved.Status != 200 {
		t.Errorf("an employee could not be moved to another company's workplace: %s", moved.String())
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE workplace_id = $1 AND deleted_at IS NULL`, otherWp); n != 2 {
		t.Errorf("employees in the other company's workplace: %d, want 2", n)
	}
	_, _ = pid, wp
}

// Without a company in the request and no WeCom-synced company to fall back on, the user is asked to choose one.
func TestEmployeeCreateWithoutAnyCompanyAsksForOne(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `UPDATE companies SET is_wecom_synced = FALSE`)
	r := env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": "无公司"})
	wantCoded(t, r, 400, "EMPLOYEE_COMPANY_REQUIRED", nil)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE name = '无公司'`); n != 0 {
		t.Error("the employee was written")
	}
}

func TestEmployeeImportRowErrorCodes(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	off := env.Workplace(t, cid, "停用职场")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, off)
	env.Workplace(t, cid, "上海总部")

	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{"rows": []any{
		map[string]any{"name": "", "employee_no": "R-0"},
		map[string]any{"name": "错一", "employee_no": "R-1", "workplace": "不存在"},
		map[string]any{"name": "错二", "employee_no": "R-2", "workplace": "停用职场"},
		map[string]any{"name": "错三", "employee_no": "R-3", "base_city": strings.Repeat("城", 51)},
		map[string]any{"name": "对", "employee_no": "R-4", "workplace": "上海总部"},
	}}))
	byNo := map[string]map[string]any{}
	for _, r := range rows {
		byNo[r["employee_no"].(string)] = r
	}
	wantRowError(t, byNo["R-0"], "EMPLOYEE_NAME_REQUIRED", "员工姓名不能为空")
	wantRowError(t, byNo["R-1"], "EMPLOYEE_IMPORT_WORKPLACE_NOT_FOUND", "找不到名为「不存在」的职场")
	if d, _ := byNo["R-1"]["error_details"].(map[string]any); d["workplace"] != "不存在" {
		t.Errorf("R-1 details: %v", byNo["R-1"]["error_details"])
	}
	wantRowError(t, byNo["R-2"], "EMPLOYEE_IMPORT_WORKPLACE_INACTIVE", "职场「停用职场」已停用，不能再分配给员工")
	wantRowError(t, byNo["R-3"], "EMPLOYEE_BASE_CITY_TOO_LONG", "Base地不能超过 50 个字符")
	if byNo["R-4"]["action"] != "created" {
		t.Errorf("a good row: %v", byNo["R-4"])
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE employee_no IN ('R-0','R-1','R-2','R-3')`); n != 0 {
		t.Errorf("failed rows were written: %d", n)
	}
}

func TestEmployeeInternalErrorsDoNotLeak(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "在职")
	const secret = "secret-employee-detail-3301"
	failNextWrite(t, env, "employees", secret)

	r := env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": "x"})
	wantCoded(t, r, 500, "INTERNAL_ERROR", nil)
	noLeak(t, r, secret, "SQLSTATE", "failed to", "Failed to")

	r = env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(emp), map[string]any{"name": "y"})
	wantCoded(t, r, 500, "INTERNAL_ERROR", nil)
	noLeak(t, r, secret, "SQLSTATE", "failed to", "Failed to")

	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{"rows": []any{map[string]any{"name": "z", "employee_no": "Z-1"}}}))
	wantRowError(t, rows[0], "IMPORT_ROW_FAILED", "该行导入失败")
}
