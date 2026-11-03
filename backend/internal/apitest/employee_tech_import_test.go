//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestEmployeeImportRoleMergesTechStack(t *testing.T) {
	env := testutil.New(t)
	byNo := env.Employee(t, "按工号")
	byName := env.Employee(t, "按姓名")
	merge := env.Employee(t, "已有技术栈")
	qa := env.Employee(t, "测试同学")
	suffixed := env.Employee(t, "带后缀")
	bigData := env.Employee(t, "数仓同学")
	env.Employee(t, "重名")
	env.Employee(t, "重名")
	env.Exec(t, `UPDATE employees SET tech_stack = ARRAY['Vue','java'] WHERE id = $1`, merge)
	before := env.QueryInt(t, `SELECT count(*) FROM employees`)
	str := func(sql string, args ...any) string {
		var v string
		if err := env.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{"overwrite": true, "rows": []any{
		map[string]any{"name": "按工号", "employee_no": "WB01838066", "role": "GO开发"}, // a project number: ignored, matched by name
		map[string]any{"name": "全新员工", "employee_no": "NEW-ROLE-1", "position": "研发工程师"}, // no role: a normal import row
		map[string]any{"name": "按姓名", "role": "DEV（React）"},
		map[string]any{"name": "已有技术栈", "role": "Dev-Java"},
		map[string]any{"name": "已有技术栈", "role": "iOS/Android研发工程师"},
		map[string]any{"name": "测试同学", "role": "QA"},
		map[string]any{"name": "重名", "role": "Java"},
		map[string]any{"name": "查无此人", "role": "Java"},
		map[string]any{"name": "带后缀-TL", "role": "IOS研发工程师"},
		map[string]any{"name": "数仓同学", "role": "数仓"},
		map[string]any{"name": "", "role": "Java"},
	}}))
	actions := []string{"updated", "created", "updated", "skipped", "updated", "skipped", "error", "error", "updated", "updated", "error"}
	for i, a := range actions {
		if rows[i]["action"] != a {
			t.Errorf("row %d: %v, want %s", i, rows[i], a)
		}
	}
	wantRowError(t, rows[6], "EMPLOYEE_IMPORT_NAME_AMBIGUOUS", "有多名员工叫「重名」，无法按姓名匹配")
	wantRowError(t, rows[7], "EMPLOYEE_IMPORT_EMPLOYEE_NOT_FOUND", "找不到姓名对应的员工")

	stack := func(id int) string {
		return str(`SELECT array_to_string(tech_stack, ',') FROM employees WHERE id = $1`, id)
	}
	for id, want := range map[int]string{
		suffixed: "iOS", bigData: "大数据", byNo: "Go", byName: "React,JavaScript,TypeScript", merge: "Vue,java,iOS,Android", qa: "",
	} {
		if got := stack(id); got != want {
			t.Errorf("employee %d tech_stack %q, want %q", id, got, want)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees`); n != before+1 {
		t.Errorf("only the row without a role may create an employee: %d, want %d", n, before+1)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id = $1 AND field_name = 'tech_stack'`, merge); n != 1 {
		t.Errorf("audit rows for the merged employee: %d, want 1", n)
	}
}
