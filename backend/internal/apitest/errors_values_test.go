//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A date that is not YYYY-MM-DD, or a value outside a field's list (gender, base level), used to be accepted: the date
// was silently dropped (201/200 with no date) and the bad choice was stored. They are refused now, naming the field,
// and nothing changes.
func TestEmployeeRefusesBadDatesAndChoices(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	emp := env.Employee(t, "老员工")
	env.Exec(t, `UPDATE employees SET gender='female', base_level='senior', birth_date='1990-05-01' WHERE id=$1`, emp)
	body := func(k string, v any) map[string]any { return map[string]any{"name": "新员工", "company_id": cid, k: v} }

	cases := []struct {
		field, value, code string
	}{
		{"hire_date", "bad", "EMPLOYEE_DATE_INVALID"},
		{"hire_date", "2024-02-30", "EMPLOYEE_DATE_INVALID"},
		{"birth_date", "1990/01/01", "EMPLOYEE_DATE_INVALID"},
		{"gender", "zz", "EMPLOYEE_GENDER_INVALID"},
		{"base_level", "zz", "EMPLOYEE_BASE_LEVEL_INVALID"},
	}
	for _, c := range cases {
		r := env.Do(t, testutil.Admin, "POST", "/api/employees", body(c.field, c.value))
		wantErr(t, r, 400, c.code)
		if c.code == "EMPLOYEE_DATE_INVALID" && errDetails(t, r)["field"] != c.field {
			t.Errorf("%s: details %v", c.field, errDetails(t, r))
		}
		r = env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(emp), map[string]any{"name": "老员工", c.field: c.value})
		wantErr(t, r, 400, c.code)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE name = '新员工'`); n != 0 {
		t.Fatalf("%d refused employees stored", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id=$1 AND gender='female' AND base_level='senior'
		AND birth_date='1990-05-01' AND hire_date='2024-01-01'`, emp); n != 1 {
		t.Fatal("a refused update changed the employee")
	}

	// the good values are stored; 男/女 (what old imports wrote) are read as male/female
	r := env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": "新员工", "company_id": cid,
		"hire_date": "2024-02-29", "birth_date": "1990-01-01", "gender": "男", "base_level": "mid"})
	want(t, r, 201)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id=$1 AND hire_date='2024-02-29' AND birth_date='1990-01-01'
		AND gender='male' AND base_level='mid'`, idOf(r.Map(t))); n != 1 {
		t.Fatal("the valid values were not stored")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(emp), map[string]any{"name": "老员工", "gender": "女", "base_level": "expert"}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id=$1 AND gender='female' AND base_level='expert'`, emp); n != 1 {
		t.Fatal("the update was not stored")
	}
}

// The HR profile's pay period is one of the form's choices; its effective date must be a date.
func TestHRProfileRefusesABadPayPeriod(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "员工")
	path := "/api/employees/" + itoa(emp) + "/hr-profile"
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"salary": 100, "salary_frequency": "weekly"}), 400,
		"EMPLOYEE_SALARY_FREQUENCY_INVALID")
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"salary": 100, "effective_date": "bad"}), 400,
		"EMPLOYEE_EFFECTIVE_DATE_INVALID")
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_hr_profiles WHERE employee_id=$1`, emp); n != 0 {
		t.Fatal("a refused profile was stored")
	}
	for _, f := range []string{"monthly", "annual", "hourly"} {
		want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"salary": 100, "salary_frequency": f}), 200)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_hr_profiles WHERE employee_id=$1 AND salary_frequency='hourly'`, emp); n != 1 {
		t.Fatal("the profile was not stored")
	}
}

// Import rows are checked like the form: a bad date, gender or base level, or a cell longer than its column, fails its
// row with the reason; the other rows are imported.
func TestEmployeeImportRowsAreCheckedLikeTheForm(t *testing.T) {
	env := testutil.New(t)
	rows := []map[string]any{
		{"name": "日期错", "hire_date": "bad"},
		{"name": "性别错", "gender": "x"},
		{"name": "职级错", "base_level": "boss"},
		{"name": strings.Repeat("长", 256)},
		{"name": "邮箱长", "email": strings.Repeat("a", 250) + "@x.com"},
		{"name": "好的", "gender": "女", "hire_date": "2024-03-01", "base_level": "junior"},
	}
	r := env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{"rows": rows})
	want(t, r, 200)
	var res struct {
		Created int `json:"created"`
		Rows    []struct {
			ErrorCode    string         `json:"error_code"`
			ErrorDetails map[string]any `json:"error_details"`
		} `json:"rows"`
	}
	r.Decode(t, &res)
	wantCodes := []string{"EMPLOYEE_DATE_INVALID", "EMPLOYEE_GENDER_INVALID", "EMPLOYEE_BASE_LEVEL_INVALID", "REQUEST_FIELD_TOO_LONG", "REQUEST_FIELD_TOO_LONG", ""}
	if res.Created != 1 || len(res.Rows) != len(wantCodes) {
		t.Fatalf("%s", r)
	}
	for i, code := range wantCodes {
		if res.Rows[i].ErrorCode != code {
			t.Errorf("row %d: %s, want %q", i, res.Rows[i].ErrorCode, code)
		}
	}
	if d := res.Rows[4].ErrorDetails; d["field"] != "email" || d["max"] != float64(255) {
		t.Errorf("too long row details %v", d)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE name='好的' AND gender='female' AND hire_date='2024-03-01'`); n != 1 {
		t.Fatal("the good row was not imported")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE name <> '好的' AND created_at > NOW() - interval '1 minute'
		AND employee_no NOT LIKE 'TST%'`); n != 0 {
		t.Fatalf("%d refused rows imported", n)
	}
}

// The same silent acceptance in the other modules: an asset type, an assignment type, an outbound reason, a billing
// type or frequency, a client status and a position category outside their lists, and a date that is not a date, were
// stored (or answered with a 500 when the column was too short for them). They are refused with a code and nothing
// changes.
func TestOtherModulesRefuseBadDatesAndChoices(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "员工")
	client := env.Client(t, "客户")
	project := env.Project(t, client, "项目", "P-1")
	asset := func() int {
		return env.QueryInt(t, `INSERT INTO assets (asset_no, name, asset_type, status) VALUES ('V-'||nextval('assets_id_seq'), '电脑', 'laptop', 'in_stock') RETURNING id`)
	}
	a1, a2 := asset(), asset()
	position := env.QueryInt(t, `INSERT INTO position_configs (name, category) VALUES ('test-职位', 'tech') RETURNING id`)

	cases := []struct {
		method, path string
		body         map[string]any
		code, field  string
	}{
		{"POST", "/api/assets", map[string]any{"name": "电脑", "asset_type": "car"}, "ASSET_TYPE_INVALID", ""},
		{"POST", "/api/assets", map[string]any{"name": "电脑", "asset_type": "laptop", "purchase_date": "bad"}, "ASSET_DATE_INVALID", "purchase_date"},
		{"POST", "/api/assets", map[string]any{"name": "电脑", "asset_type": "laptop", "warranty_expiry": "2027-02-30"}, "ASSET_DATE_INVALID", "warranty_expiry"},
		{"PUT", "/api/assets/" + itoa(a1), map[string]any{"name": "电脑", "asset_type": "car"}, "ASSET_TYPE_INVALID", ""},
		{"PUT", "/api/assets/" + itoa(a1), map[string]any{"name": "电脑", "purchase_date": "2024/01/01"}, "ASSET_DATE_INVALID", "purchase_date"},
		{"POST", "/api/assets/" + itoa(a1) + "/assign", map[string]any{"employee_id": emp, "assign_type": "rent"}, "ASSET_ASSIGN_TYPE_INVALID", ""},
		{"POST", "/api/assets/" + itoa(a1) + "/assign", map[string]any{"employee_id": emp, "assign_type": "borrow", "borrow_due_date": "bad"}, "ASSET_DATE_INVALID", "borrow_due_date"},
		{"POST", "/api/assets/" + itoa(a1) + "/assign", map[string]any{"employee_id": 999999}, "ASSET_EMPLOYEE_NOT_FOUND", ""},
		{"POST", "/api/assets/" + itoa(a2) + "/outbound", map[string]any{"outbound_reason": "burnt"}, "ASSET_OUTBOUND_REASON_INVALID", ""},
		{"POST", "/api/projects", map[string]any{"client_id": client, "name": "新项目", "billing_type": "free"}, "PROJECT_BILLING_TYPE_INVALID", ""},
		{"POST", "/api/projects", map[string]any{"client_id": client, "name": "新项目", "billing_frequency": "daily"}, "PROJECT_BILLING_FREQUENCY_INVALID", ""},
		{"PUT", "/api/projects/" + itoa(project), map[string]any{"name": "项目", "billing_type": "free"}, "PROJECT_BILLING_TYPE_INVALID", ""},
		{"PUT", "/api/clients/" + itoa(client), map[string]any{"name": "客户", "status": "gone"}, "PROJECT_CLIENT_STATUS_INVALID", ""},
		{"POST", "/api/position-configs", map[string]any{"name": "test-新职位", "category": "dev"}, "POSITION_CATEGORY_INVALID", ""},
		{"PUT", "/api/position-configs/" + itoa(position), map[string]any{"category": "dev"}, "POSITION_CATEGORY_INVALID", ""},
		{"POST", "/api/wecom/approvals", map[string]any{"initiator_id": emp, "title": "申请", "business_id": 1, "business_type": "party"}, "WECOM_APPROVAL_TYPE_INVALID", ""},
		{"POST", "/api/wecom/notifications", map[string]any{"content": "你好", "to_userids": []string{"u1"}, "notification_type": "fax"}, "WECOM_NOTIFICATION_TYPE_INVALID", ""},
	}
	for _, c := range cases {
		r := env.Do(t, testutil.Admin, c.method, c.path, c.body)
		wantErr(t, r, 400, c.code)
		if c.field != "" && errDetails(t, r)["field"] != c.field {
			t.Errorf("%s %s: details %v, want field %s", c.method, c.path, errDetails(t, r), c.field)
		}
	}
	for _, check := range []string{
		`SELECT count(*) FROM assets WHERE id NOT IN (` + itoa(a1) + `,` + itoa(a2) + `)`,
		`SELECT count(*) FROM assets WHERE status <> 'in_stock' OR asset_type <> 'laptop' OR purchase_date IS NOT NULL`,
		`SELECT count(*) FROM asset_lifecycle_events`,
		`SELECT count(*) FROM projects WHERE name = '新项目' OR billing_type IS NOT NULL`,
		`SELECT count(*) FROM clients WHERE status <> 'active'`,
		`SELECT count(*) FROM position_configs WHERE name LIKE 'test-%' AND category <> 'tech'`,
		`SELECT count(*) FROM approval_instances`,
		`SELECT count(*) FROM notifications`,
	} {
		if n := env.QueryInt(t, check); n != 0 {
			t.Errorf("%s = %d: a refused request changed something", check, n)
		}
	}

	// the choices of the forms are accepted (a position category may also be written as its Chinese label in an import)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(a1)+"/assign", map[string]any{"employee_id": emp, "assign_type": "borrow", "borrow_due_date": "2026-12-31"}), 200)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/assets/"+itoa(a2)+"/outbound", map[string]any{"outbound_reason": "sold"}), 200)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(project), map[string]any{"name": "项目", "billing_type": "time_materials", "billing_frequency": "quarterly"}), 200)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/clients/"+itoa(client), map[string]any{"name": "客户", "status": "inactive"}), 200)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/position-configs/"+itoa(position), map[string]any{"category": "operation"}), 200)
	r := env.Do(t, testutil.Admin, "POST", "/api/position-configs/import", map[string]any{"rows": []map[string]any{
		{"name": "test-导入甲", "category": "管理"}, {"name": "test-导入乙", "category": "dev"}}})
	want(t, r, 200)
	if !strings.Contains(string(r.Body), "POSITION_CATEGORY_INVALID") ||
		env.QueryInt(t, `SELECT count(*) FROM position_configs WHERE name='test-导入甲' AND category='management'`) != 1 ||
		env.QueryInt(t, `SELECT count(*) FROM position_configs WHERE name='test-导入乙'`) != 0 {
		t.Fatalf("import: %s", r)
	}
}
