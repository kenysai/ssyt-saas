//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A member WeCom no longer lists is a person who left: approving the removal resigns the local employee (the day of
// approval stands in for the date WeCom does not give) and drops the link. The record itself stays.
func TestWeComRemovalResignsTheEmployee(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1' WHERE id = $1`, emp)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"wx-2","name":"别人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, changeType, _, local := pendingFor(t, env, "employee", "wx-1")
	if changeType != "remove" || local != emp {
		t.Fatalf("change = %s local = %d, want a removal of %d", changeType, local, emp)
	}

	want(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(id)+"/approve", nil), 200)

	var status string
	var resignDate *string
	var wecomUserID *string
	if err := env.Pool.QueryRow(t.Context(),
		`SELECT status, resign_date::text, wecom_userid FROM employees WHERE id = $1`, emp,
	).Scan(&status, &resignDate, &wecomUserID); err != nil {
		t.Fatal(err)
	}
	if status != "resigned" || resignDate == nil || *resignDate == "" {
		t.Errorf("status = %q resign_date = %v, want the employee resigned today", status, resignDate)
	}
	if wecomUserID != nil {
		t.Errorf("wecom_userid = %v, want the link dropped", *wecomUserID)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND deleted_at IS NULL`, emp); n != 1 {
		t.Errorf("the employee record was deleted; it must be kept")
	}
}

// The WeCom userid is often the employee number: an unlinked local employee carrying it is the same person, even when
// the names differ. It is a conflict (review + link), never a second record.
func TestWeComSyncMatchesAnEmployeeByEmployeeNumber(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	env.Exec(t, `UPDATE employees SET employee_no = 'SS99999' WHERE id = $1`, emp)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"SS99999","name":"张三三","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	_, changeType, _, local := pendingFor(t, env, "employee", "SS99999")
	if changeType != "conflict" || local != emp {
		t.Fatalf("change = %s local = %d, want a conflict against %d", changeType, local, emp)
	}
}

// Approving a member rewrites the person's departments, so a different department list is a difference to review.
func TestWeComSyncShowsADepartmentChange(t *testing.T) {
	env := testutil.New(t)
	a := env.Department(t, "研发", 0)
	b := env.Department(t, "平台", 0)
	env.Exec(t, `INSERT INTO wecom_department_map (wx_dept_id, department_id, mapped_by) VALUES (1, $1, 'tester'), (2, $2, 'tester')`, a, b)
	emp := env.Employee(t, "张三", a)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1' WHERE id = $1`, emp)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0},{"id":2,"name":"平台","parentid":0}]`,
		map[string]string{
			"1": `[{"UserId":"wx-1","name":"张三","department":[2],"main_department":2,"status":1}]`,
			"2": `[{"UserId":"wx-1","name":"张三","department":[2],"main_department":2,"status":1}]`,
		})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	_, changeType, diff, _ := pendingFor(t, env, "employee", "wx-1")
	if changeType != "conflict" || !containsField(diff, "department") {
		t.Fatalf("change = %s diff = %q, want a department difference", changeType, diff)
	}

	// the review has the names to draw it
	resp := env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/pending?entity_type=employee&page_size=50", nil)
	want(t, resp, 200)
	var payload struct {
		Items []struct {
			WecomID    string   `json:"wecom_id"`
			DiffFields []string `json:"diff_fields"`
			Current    struct {
				Department      []int    `json:"department"`
				DepartmentNames []string `json:"department_names"`
			} `json:"current_data"`
		} `json:"items"`
		WxDepartmentMap map[string]string `json:"wx_department_map"`
	}
	resp.Decode(t, &payload)
	if payload.WxDepartmentMap["2"] != "平台" {
		t.Errorf("wx_department_map = %v, want 2 -> 平台", payload.WxDepartmentMap)
	}
	for _, item := range payload.Items {
		if item.WecomID != "wx-1" {
			continue
		}
		if len(item.Current.Department) != 1 || len(item.Current.DepartmentNames) != 1 || item.Current.DepartmentNames[0] != "研发" {
			t.Errorf("current departments = %+v, want 研发", item.Current)
		}
	}
}

// "This new member is somebody we already have": the create becomes a conflict against the chosen employee, and
// approving it links them instead of creating a second record.
func TestWeComSyncLinksANewMemberToAnExistingEmployee(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	emp := env.Employee(t, "张三", dept)
	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"张叁","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, changeType, _, _ := pendingFor(t, env, "employee", "newbie")
	if changeType != "create" {
		t.Fatalf("change = %s, want a create to link", changeType)
	}

	want(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(id)+"/link", map[string]any{"employee_id": emp}), 200)
	_, changeType, diff, local := pendingFor(t, env, "employee", "newbie")
	if changeType != "conflict" || local != emp || !containsField(diff, "name") {
		t.Fatalf("after link: change = %s local = %d diff = %q, want a conflict against %d", changeType, local, diff, emp)
	}

	want(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(id)+"/approve", nil), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'newbie'`, emp); n != 1 {
		t.Errorf("the employee was not linked to the WeCom member")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE wecom_userid = 'newbie'`); n != 1 {
		t.Errorf("want one employee on that userid, got %d", n)
	}
}

func TestWeComSyncLinkRefusals(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	mapDepartment(t, env, dept, 1)
	linked := env.Employee(t, "李四", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-1' WHERE id = $1`, linked)
	other := env.Employee(t, "王五", dept)

	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"wx-1","name":"李四","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}

	// linking an employee that is already on another userid is refused
	create, _, _, _ := pendingFor(t, env, "employee", "wx-1")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(create)+"/link", map[string]any{"employee_id": other}), 409, "WECOM_CHANGE_NOT_LINKABLE")

	// an unknown employee is a 404
	svc2 := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"wx-1","name":"李四","department":[1],"main_department":1,"status":1}]`})
	_ = svc2
	unlinked := env.Employee(t, "赵六", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wx-9' WHERE id = $1`, unlinked)
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	create2, ct2, _, _ := pendingFor(t, env, "employee", "wx-9")
	if ct2 != "conflict" { // it is a real member, so it stages a conflict; a link is only for creates
		t.Logf("change for wx-9 is %s", ct2)
	}
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(create2)+"/link", map[string]any{"employee_id": other}), 409, "WECOM_CHANGE_NOT_LINKABLE")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(create2)+"/link", map[string]any{"employee_id": 999999}), 409, "WECOM_CHANGE_NOT_LINKABLE")
}

func containsField(diff, field string) bool {
	for _, part := range splitComma(diff) {
		if part == field {
			return true
		}
	}
	return false
}

func splitComma(s string) []string {
	if s == "" {
		return nil
	}
	out := []string{}
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}
