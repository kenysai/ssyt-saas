//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// wantTooLong checks a REQUEST_FIELD_TOO_LONG answer for the field and its limit.
func wantTooLong(t *testing.T, r *testutil.Resp, field string, max int) {
	t.Helper()
	wantErr(t, r, 400, "REQUEST_FIELD_TOO_LONG")
	if d := errDetails(t, r); d["field"] != field || d["max"] != float64(max) {
		t.Fatalf("details %v, want field %s max %d", d, field, max)
	}
}

// A value longer than its column is refused with 400 REQUEST_FIELD_TOO_LONG {field, max} (the database used to refuse
// it, answered as a 500), and nothing is stored. The limit counts characters: exactly max Chinese characters is fine.
func TestOverlongFieldsAreRefusedWithTheFieldAndItsLimit(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	dept := env.Department(t, "部门", 0)
	emp := env.Employee(t, "员工", dept)
	client := env.Client(t, "客户")
	project := env.Project(t, client, "项目", "P-1")
	asg := env.Assignment(t, emp, project, 50, "2024-01-01", "")
	env.Exec(t, `DELETE FROM roles WHERE code LIKE 'test_long%'`)
	long := func(n int) string { return strings.Repeat("长", n) }

	cases := []struct {
		method, path string
		body         map[string]any
		field        string
		max          int
		stored       string // a count that must stay 0
	}{
		{"POST", "/api/employees", map[string]any{"name": long(256), "company_id": cid}, "name", 255,
			`SELECT count(*) FROM employees WHERE length(name) > 255`},
		{"POST", "/api/employees", map[string]any{"name": "张", "email": long(250) + "@x.com", "company_id": cid}, "email", 255,
			`SELECT count(*) FROM employees WHERE name = '张'`},
		{"PUT", "/api/employees/" + itoa(emp), map[string]any{"name": "员工", "emergency_contact": long(256)}, "emergency_contact", 255,
			`SELECT count(*) FROM employees WHERE length(emergency_contact) > 255`},
		{"POST", "/api/departments", map[string]any{"name": long(256)}, "name", 255, `SELECT count(*) FROM departments WHERE length(name) > 255`},
		{"PUT", "/api/departments/" + itoa(dept), map[string]any{"name": long(256)}, "name", 255, `SELECT count(*) FROM departments WHERE length(name) > 255`},
		{"POST", "/api/clients", map[string]any{"name": long(256)}, "name", 255, `SELECT count(*) FROM clients WHERE length(name) > 255`},
		{"PUT", "/api/clients/" + itoa(client), map[string]any{"name": "客户", "contact_phone": long(51)}, "contact_phone", 50,
			`SELECT count(*) FROM clients WHERE length(contact_phone) > 50`},
		{"POST", "/api/projects", map[string]any{"client_id": client, "name": long(256)}, "name", 255, `SELECT count(*) FROM projects WHERE length(name) > 255`},
		{"PUT", "/api/projects/" + itoa(project), map[string]any{"name": "项目", "code": long(51)}, "code", 50, `SELECT count(*) FROM projects WHERE length(code) > 50`},
		{"POST", "/api/projects/" + itoa(project) + "/attachments", map[string]any{"name": "a", "file_path": long(501)}, "file_path", 500,
			`SELECT count(*) FROM project_attachments`},
		{"POST", "/api/users", map[string]any{"name": "U", "username": long(59)}, "username", 58,
			`SELECT count(*) FROM users WHERE name = 'U'`},
		{"POST", "/api/users", map[string]any{"name": long(101), "username": "u1"}, "name", 100,
			`SELECT count(*) FROM users WHERE username = 'u1'`},
		{"POST", "/api/roles", map[string]any{"code": "test_long_" + long(41), "name": "R", "data_scope": "all", "recruit_data_scope": "all", "menu_codes": []string{}},
			"code", 50, `SELECT count(*) FROM roles WHERE code LIKE 'test_long%'`},
		{"POST", "/api/position-configs", map[string]any{"name": "test-" + long(96)}, "name", 100, `SELECT count(*) FROM position_configs WHERE length(name) > 100`},
		{"POST", "/api/tech-stack-configs", map[string]any{"name": long(101)}, "name", 100, `SELECT count(*) FROM tech_stack_configs WHERE length(name) > 100`},
		{"POST", "/api/assets/categories", map[string]any{"name": long(101)}, "name", 100, `SELECT count(*) FROM asset_categories WHERE length(name) > 100`},
		{"POST", "/api/assets", map[string]any{"name": "电脑", "asset_type": "laptop", "purchase_channel": long(101)}, "purchase_channel", 100, `SELECT count(*) FROM assets`},
		{"POST", "/api/wecom/calendar/events", map[string]any{"title": long(256), "organizer_id": emp,
			"start_time": "2026-01-01T09:00:00Z", "end_time": "2026-01-01T10:00:00Z"}, "title", 255, `SELECT count(*) FROM calendar_events`},
		{"PUT", "/api/allocations/assignments/" + itoa(asg), map[string]any{"role": long(101)}, "role", 100,
			`SELECT count(*) FROM project_assignments WHERE length(role) > 100`},
		{"POST", "/api/certifications", map[string]any{"employee_id": emp, "project_id": project, "level": long(21), "certified_at": "2024-01-01"},
			"level", 20, `SELECT count(*) FROM employee_project_certifications`},
	}
	for _, c := range cases {
		r := env.Do(t, testutil.Admin, c.method, c.path, c.body)
		wantTooLong(t, r, c.field, c.max)
		if n := env.QueryInt(t, c.stored); n != 0 {
			t.Errorf("%s %s: %d rows stored", c.method, c.path, n)
		}
	}

	// at the limit, in characters (not bytes), the value is stored
	want(t, env.Do(t, testutil.Admin, "POST", "/api/departments", map[string]any{"name": long(255)}), 201)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": long(255), "company_id": cid}), 201)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"name": "U58", "username": long(58)}), 201)
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = 'local_' || $1`, long(58)); n != 1 {
		t.Fatal("a username of 58 characters must give the id local_<username> (64 characters)")
	}
}

// Import rows say which cell is too long (the row used to fail on the database as "IMPORT_ROW_FAILED"); the other
// rows are imported.
func TestImportRowsSayWhichCellIsTooLong(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `DELETE FROM tech_stack_configs WHERE name LIKE 'test-%'`)
	env.Exec(t, `DELETE FROM asset_categories WHERE name LIKE 'test-%'`)
	env.Client(t, "客户")
	long := func(n int) string { return strings.Repeat("长", n) }
	cases := []struct {
		path  string
		rows  []map[string]any
		field string
		max   int
		count string
	}{
		{"/api/clients/import", []map[string]any{{"name": "客户甲", "contact_phone": long(51)}, {"name": "客户乙"}}, "contact_phone", 50,
			`SELECT count(*) FROM clients WHERE name IN ('客户甲','客户乙')`},
		{"/api/position-configs/import", []map[string]any{{"name": "test-职位甲", "category": long(51)}, {"name": "test-职位乙"}}, "category", 50,
			`SELECT count(*) FROM position_configs WHERE name IN ('test-职位甲','test-职位乙')`},
		{"/api/tech-stack-configs/import", []map[string]any{{"name": "test-" + long(96)}, {"name": "test-技术乙"}}, "name", 100,
			`SELECT count(*) FROM tech_stack_configs WHERE name LIKE 'test-%'`},
		{"/api/assets/categories/import", []map[string]any{{"name": "test-" + long(96)}, {"name": "test-类别乙"}}, "name", 100,
			`SELECT count(*) FROM asset_categories WHERE name LIKE 'test-%'`},
		{"/api/departments/import", []map[string]any{{"name": long(256)}, {"name": "部门乙"}}, "name", 255,
			`SELECT count(*) FROM departments`},
		// the project rows name the BU the departments case above creates, so the case adds no department of its own
		{"/api/projects/import", []map[string]any{{"client_name": "客户", "name": "项目甲", "bu_name": "部门乙", "phase": long(51)}, {"client_name": "客户", "name": "项目乙", "bu_name": "部门乙"}},
			"phase", 50, `SELECT count(*) FROM projects`},
		{"/api/assets/import", []map[string]any{{"name": "测试超长职场甲", "asset_type": "laptop", "workplace_name": long(101)}, {"name": "测试超长职场乙", "asset_type": "laptop"}},
			"workplace_name", 100, `SELECT count(*) FROM assets WHERE name LIKE '测试超长职场%'`},
	}
	for _, c := range cases {
		r := env.Do(t, testutil.Admin, "POST", c.path, map[string]any{"rows": c.rows})
		want(t, r, 200)
		var res struct {
			Rows []struct {
				Action       string         `json:"action"`
				ErrorCode    string         `json:"error_code"`
				ErrorDetails map[string]any `json:"error_details"`
			} `json:"rows"`
		}
		r.Decode(t, &res)
		if len(res.Rows) != 2 || res.Rows[0].ErrorCode != "REQUEST_FIELD_TOO_LONG" || res.Rows[0].ErrorDetails["field"] != c.field ||
			res.Rows[0].ErrorDetails["max"] != float64(c.max) || res.Rows[1].Action != "created" {
			t.Fatalf("%s: %s", c.path, r)
		}
		if n := env.QueryInt(t, c.count); n != 1 {
			t.Errorf("%s: %d rows stored, want only the good one", c.path, n)
		}
	}
}

// The data restore refuses a text longer than its column, naming the table, the column and the limit, and restores
// nothing. (The list of kept base cities used to be the vehicle here; it is gone, so the companies table's name
// column -- 100 characters -- takes its place.)
func TestAdminImportRefusesATextLongerThanItsColumn(t *testing.T) {
	env := testutil.New(t)
	r := env.Do(t, testutil.Admin, "POST", "/api/admin/import", map[string]any{"data": map[string]any{
		"companies": []map[string]any{{"name": "好公司"}, {"name": strings.Repeat("长", 101)}},
	}})
	wantErr(t, r, 400, "ADMIN_IMPORT_VALUE_TOO_LONG")
	if d := errDetails(t, r); d["table"] != "companies" || d["column"] != "name" || d["max"] != float64(100) {
		t.Fatalf("details %v", d)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE name = '好公司'`); n != 0 {
		t.Fatal("part of the refused import was stored")
	}
}
