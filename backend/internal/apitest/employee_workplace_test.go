//go:build integration

package apitest

import (
	"strconv"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// empWorkplace reads an employee's stored workplace_id (0 = none) and base_city ("" = none).
func empWorkplace(t *testing.T, env *testutil.Env, id int) (int, string) {
	t.Helper()
	var wp int
	var city string
	if err := env.Pool.QueryRow(t.Context(),
		`SELECT COALESCE(workplace_id, 0), COALESCE(base_city, '') FROM employees WHERE id = $1`, id).Scan(&wp, &city); err != nil {
		t.Fatal(err)
	}
	return wp, city
}

func putEmp(t *testing.T, env *testutil.Env, id int, body map[string]any) *testutil.Resp {
	t.Helper()
	return env.Do(t, testutil.Admin, "PUT", "/api/employees/"+itoa(id), body)
}

func TestEmployeeCreateWithWorkplaceAndBaseCity(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	wp := env.Workplace(t, cid, "上海总部")
	otherWp := env.Workplace(t, other, "Beta HQ")
	inactive := env.Workplace(t, cid, "旧办公室")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, inactive)
	gone := env.Workplace(t, cid, "已删除")
	env.Exec(t, `UPDATE workplaces SET deleted_at = NOW() WHERE id = $1`, gone)

	e := createEmp(t, env, map[string]any{"name": "甲", "workplace_id": wp, "base_city": "  杭州 "})
	if e["workplace_id"] != float64(wp) || e["base_city"] != "杭州" {
		t.Fatalf("created %v", e)
	}
	if w, _ := e["workplace"].(map[string]any); w == nil || w["name"] != "上海总部" || len(w) != 2 {
		t.Fatalf("workplace info = %v, want just id and name", e["workplace"])
	}
	if gotWp, city := empWorkplace(t, env, idOf(e)); gotWp != wp || city != "杭州" {
		t.Fatalf("stored workplace=%d city=%q", gotWp, city)
	}
	got := env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(idOf(e)), nil)
	want(t, got, 200)
	if m := got.Map(t); m["base_city"] != "杭州" || m["workplace"].(map[string]any)["name"] != "上海总部" {
		t.Fatalf("GET = %v", m)
	}

	// 0 and blank mean none
	none := createEmp(t, env, map[string]any{"name": "乙", "workplace_id": 0, "base_city": "   "})
	if w, c := empWorkplace(t, env, idOf(none)); w != 0 || c != "" {
		t.Fatalf("stored workplace=%d city=%q, want none", w, c)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id=$1 AND workplace_id IS NULL AND base_city IS NULL`, idOf(none)); n != 1 {
		t.Fatal("none must be stored as NULL")
	}
	// the workplace no longer has to belong to the employee's company: any active one is fine
	b := createEmp(t, env, map[string]any{"name": "丙", "company_id": other, "workplace_id": otherWp})
	if w, _ := empWorkplace(t, env, idOf(b)); w != otherWp {
		t.Fatal("workplace of the given company not stored")
	}
	crossed := createEmp(t, env, map[string]any{"name": "戊", "workplace_id": otherWp})
	if w, _ := empWorkplace(t, env, idOf(crossed)); w != otherWp {
		t.Fatal("a workplace of another company not stored")
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/employees", map[string]any{"name": "己", "company_id": cid, "workplace_id": otherWp}), 201)
	// an on-site workplace belongs to a client, not a company: it can be picked too
	onsite := env.OnsiteWorkplace(t, env.Client(t, "AClient"), "客户现场")
	on := createEmp(t, env, map[string]any{"name": "驻场", "workplace_id": onsite})
	if w, _ := empWorkplace(t, env, idOf(on)); w != onsite {
		t.Fatal("an on-site workplace not stored")
	}
	if w := on["workplace"].(map[string]any); w["name"] != "客户现场" {
		t.Fatalf("workplace info = %v", w)
	}

	before := env.QueryInt(t, `SELECT count(*) FROM employees`)
	for name, body := range map[string]map[string]any{
		"inactive workplace": {"name": "x", "workplace_id": inactive},
		"unknown workplace":  {"name": "x", "workplace_id": 999999},
		"deleted workplace":  {"name": "x", "workplace_id": gone},
		"base city too long": {"name": "x", "base_city": strings.Repeat("城", 51)},
	} {
		t.Run(name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Admin, "POST", "/api/employees", body), 400)
		})
	}
	if after := env.QueryInt(t, `SELECT count(*) FROM employees`); after != before {
		t.Fatalf("a rejected create inserted %d employees", after-before)
	}
	createEmp(t, env, map[string]any{"name": "丁", "base_city": strings.Repeat("城", 50)}) // the limit itself is fine
}

func TestEmployeeUpdateWorkplaceAndBaseCityOmittedVersusCleared(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	wpA := env.Workplace(t, cid, "A 办公室")
	wpB := env.Workplace(t, cid, "B 办公室")
	otherWp := env.Workplace(t, other, "Beta HQ")
	id := env.Employee(t, "员工")
	env.Exec(t, `UPDATE employees SET workplace_id = $1, base_city = '上海' WHERE id = $2`, wpA, id)

	// omitted = unchanged, also when other fields change
	want(t, putEmp(t, env, id, map[string]any{"name": "员工改名"}), 200)
	if w, c := empWorkplace(t, env, id); w != wpA || c != "上海" {
		t.Fatalf("omitted fields changed: workplace=%d city=%q", w, c)
	}
	// JSON null is the same as omitted
	want(t, putEmp(t, env, id, map[string]any{"workplace_id": nil, "base_city": nil}), 200)
	if w, c := empWorkplace(t, env, id); w != wpA || c != "上海" {
		t.Fatalf("null changed the fields: workplace=%d city=%q", w, c)
	}
	// set, trimmed
	r := putEmp(t, env, id, map[string]any{"workplace_id": wpB, "base_city": " 北京 "})
	want(t, r, 200)
	if m := r.Map(t); m["workplace_id"] != float64(wpB) || m["base_city"] != "北京" || m["workplace"].(map[string]any)["name"] != "B 办公室" {
		t.Fatalf("update answer %v", m)
	}
	// 0 and "" clear
	r = putEmp(t, env, id, map[string]any{"workplace_id": 0, "base_city": ""})
	want(t, r, 200)
	if w, c := empWorkplace(t, env, id); w != 0 || c != "" {
		t.Fatalf("not cleared: workplace=%d city=%q", w, c)
	}
	if m := r.Map(t); m["workplace"] != nil || m["base_city"] != nil {
		t.Fatalf("cleared fields are still in the answer: %v", m)
	}
	// blank text clears too
	env.Exec(t, `UPDATE employees SET base_city = '上海' WHERE id = $1`, id)
	want(t, putEmp(t, env, id, map[string]any{"base_city": "   "}), 200)
	if _, c := empWorkplace(t, env, id); c != "" {
		t.Fatalf("blank did not clear: %q", c)
	}

	// the trail records workplace names and the city texts
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id=$1 AND field_name='workplace' AND old_value='A 办公室' AND new_value='B 办公室'`, id); n != 1 {
		t.Fatal("workplace change not in the trail")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id=$1 AND field_name='base_city' AND old_value='上海' AND new_value='北京'`, id); n != 1 {
		t.Fatal("base city change not in the trail")
	}

	// invalid choices are 400 and change nothing
	env.Exec(t, `UPDATE employees SET workplace_id = $1, base_city = '上海' WHERE id = $2`, wpA, id)
	inactive := env.Workplace(t, cid, "停用")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, inactive)
	for name, body := range map[string]map[string]any{
		"inactive workplace":          {"workplace_id": inactive},
		"unknown workplace":           {"workplace_id": 999999},
		"base city too long":          {"base_city": strings.Repeat("城", 51)},
		"valid city with a bad place": {"base_city": "广州", "workplace_id": 999999},
	} {
		t.Run(name, func(t *testing.T) {
			want(t, putEmp(t, env, id, body), 400)
			if w, c := empWorkplace(t, env, id); w != wpA || c != "上海" {
				t.Fatalf("a rejected update changed workplace=%d city=%q", w, c)
			}
		})
	}
	// a workplace of another company is fine now
	want(t, putEmp(t, env, id, map[string]any{"workplace_id": otherWp}), 200)
	if w, c := empWorkplace(t, env, id); w != otherWp || c != "上海" {
		t.Fatalf("a workplace of another company was refused: workplace=%d city=%q", w, c)
	}
	want(t, putEmp(t, env, 999999, map[string]any{"workplace_id": wpA}), 404)
}

// A workplace deactivated while someone works there stays valid for that person: saving them again (with or
// without the id) is fine; only newly picking it is refused.
func TestEmployeeKeepsAnInactiveWorkplace(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	wp := env.Workplace(t, cid, "将停用")
	id := env.Employee(t, "老员工")
	env.Exec(t, `UPDATE employees SET workplace_id = $1 WHERE id = $2`, wp, id)
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, wp)

	want(t, putEmp(t, env, id, map[string]any{"name": "老员工", "workplace_id": wp}), 200)
	want(t, putEmp(t, env, id, map[string]any{"position": "工程师"}), 200)
	if w, _ := empWorkplace(t, env, id); w != wp {
		t.Fatal("the inactive workplace was dropped")
	}
	// someone else cannot pick it
	other := env.Employee(t, "新员工")
	want(t, putEmp(t, env, other, map[string]any{"workplace_id": wp}), 400)
	// a workplace deleted after it was picked is still shown by name
	env.Exec(t, `UPDATE employees SET workplace_id = NULL WHERE id = $1`, id)
	wp2 := env.Workplace(t, cid, "将删除")
	env.Exec(t, `UPDATE employees SET workplace_id = $1 WHERE id = $2`, wp2, id)
	env.Exec(t, `UPDATE workplaces SET deleted_at = NOW() WHERE id = $1`, wp2)
	r := env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(id), nil)
	want(t, r, 200)
	if w, _ := r.Map(t)["workplace"].(map[string]any); w == nil || w["name"] != "将删除" {
		t.Fatalf("workplace info of a deleted workplace = %v", r.Map(t)["workplace"])
	}
}

// A workplace belongs to a company or a client, but an employee may work at any of them: changing the company keeps
// the workplace (it is no longer "stale").
func TestEmployeeCompanyChangeAndWorkplace(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	wp := env.Workplace(t, cid, "我司办公室")
	otherWp := env.Workplace(t, other, "Beta HQ")
	id := env.Employee(t, "调动")
	env.Exec(t, `UPDATE employees SET workplace_id = $1 WHERE id = $2`, wp, id)

	companyOf := func() int { return env.QueryInt(t, `SELECT company_id FROM employees WHERE id=$1`, id) }

	// the company alone keeps the workplace, whatever company the workplace belongs to
	want(t, putEmp(t, env, id, map[string]any{"company_id": other}), 200)
	if w, _ := empWorkplace(t, env, id); w != wp || companyOf() != other {
		t.Fatal("the company change dropped the workplace")
	}
	// another company's workplace and a clear, both with the company change
	want(t, putEmp(t, env, id, map[string]any{"company_id": cid, "workplace_id": otherWp}), 200)
	if w, _ := empWorkplace(t, env, id); w != otherWp || companyOf() != cid {
		t.Fatal("a workplace of another company not stored")
	}
	want(t, putEmp(t, env, id, map[string]any{"company_id": other, "workplace_id": 0}), 200)
	if w, _ := empWorkplace(t, env, id); w != 0 || companyOf() != other {
		t.Fatal("company change with a clear not stored")
	}
	// an employee without a workplace may change company freely
	free := env.Employee(t, "自由")
	want(t, putEmp(t, env, free, map[string]any{"company_id": other}), 200)
	// the database refuses a workplace that does not exist, and nothing else
	if _, err := env.Pool.Exec(t.Context(), `UPDATE employees SET workplace_id = 999999 WHERE id = $1`, id); err == nil {
		t.Fatal("fk_employees_workplace did not hold")
	}
	if _, err := env.Pool.Exec(t.Context(), `UPDATE employees SET workplace_id = $1 WHERE id = $2`, otherWp, id); err != nil {
		t.Fatalf("fk_employees_workplace refused another company's workplace: %v", err)
	}
}

func TestEmployeeListFilterByWorkplaceAndBaseCity(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	wpA := env.Workplace(t, cid, "A")
	wpB := env.Workplace(t, cid, "B")
	set := func(name string, wp any, city any) int {
		id := env.Employee(t, name)
		env.Exec(t, `UPDATE employees SET workplace_id = $1, base_city = $2 WHERE id = $3`, wp, city, id)
		return id
	}
	set("a-ny", wpA, "New York")
	set("a-ny2", wpA, "NEW YORK")
	set("b-ny", wpB, "newyork")
	set("b-bj", wpB, "北京")
	set("none", nil, nil)
	gone := set("gone", wpA, "New York")
	env.Exec(t, `UPDATE employees SET deleted_at = NOW() WHERE id = $1`, gone)

	get := func(q string) string {
		t.Helper()
		got := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=100&"+q, nil)))
		return strings.Join(got, ",")
	}
	cases := map[string]string{
		"workplace_id=" + itoa(wpA):                        "a-ny,a-ny2",
		"workplace_id=" + itoa(wpB):                        "b-bj,b-ny",
		"base_city=new+york":                               "a-ny,a-ny2,b-ny", // case and spacing ignored
		"base_city=" + "%20%E5%8C%97%20%E4%BA%AC%20":       "b-bj",            // " 北 京 "
		"base_city=%E5%8C%97%E4%BA%AC%E3%80%80":            "b-bj",            // full-width space
		"base_city=york":                                   "",                // the same city, not a substring
		"workplace_id=" + itoa(wpB) + "&base_city=NewYork": "b-ny",
		"workplace_id=999999":                              "",
		"base_city=":                                       "a-ny,a-ny2,b-bj,b-ny,none", // empty = no filter
		"base_city=%20":                                    "a-ny,a-ny2,b-bj,b-ny,none",
		"workplace_id=-1":                                  "none", // no workplace
		"no_base_city=true":                                "none", // no Base地
		"workplace_id=-1&no_base_city=true":                "none",
		"workplace_id=" + itoa(wpA) + "&no_base_city=true": "",
		"no_base_city=true&base_city=New+York":             "none", // the flag wins over a city text
		"no_base_city=false":                               "a-ny,a-ny2,b-bj,b-ny,none",
	}
	for q, exp := range cases {
		if got := get(q); got != exp {
			t.Errorf("?%s: got %q, want %q", q, got, exp)
		}
	}
}

// Regression: a workplace_id that is not an id used to be ignored, so the caller got everybody back as if
// the filter had matched.
func TestEmployeeListRejectsAnInvalidWorkplaceFilter(t *testing.T) {
	env := testutil.New(t)
	env.Employee(t, "someone")
	for _, v := range []string{"abc", "1.5", "0", "-3", "%20"} {
		r := env.Do(t, testutil.Admin, "GET", "/api/employees?workplace_id="+v, nil)
		want(t, r, 400)
		if !strings.Contains(string(r.Body), "workplace_id") {
			t.Errorf("?workplace_id=%s: the error does not name the field: %s", v, r)
		}
	}
	r := env.Do(t, testutil.Admin, "GET", "/api/employees?no_base_city=maybe", nil)
	want(t, r, 400)
	if !strings.Contains(string(r.Body), "no_base_city") {
		t.Errorf("?no_base_city=maybe: the error does not name the field: %s", r)
	}
}

func TestEmployeeBaseCitySuggestions(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	createCity(t, env, map[string]any{"name": "上海"})
	createCity(t, env, map[string]any{"name": "北京"})
	off := createCity(t, env, map[string]any{"name": "广州", "is_active": false})
	_ = off

	root, child, _ := env.DeptTree(t)
	sibling := env.Department(t, "T-Sibling", root)
	set := func(name, city string, dept int) int {
		id := env.Employee(t, name, dept)
		env.Exec(t, `UPDATE employees SET base_city = $1 WHERE id = $2`, city, id)
		return id
	}
	me := set("me", "北 京", child)
	set("c2", "北京", child)
	set("c3", "成都", child)
	set("s1", "上海", sibling)
	set("s2", "Wuxi", sibling)
	set("s3", "wuxi", sibling)
	set("s4", "广州", sibling) // listed but inactive: offered as a used text only
	gone := set("gone", "成都", child)
	env.Exec(t, `UPDATE employees SET deleted_at = NOW() WHERE id = $1`, gone)

	type sugg struct {
		Value  string `json:"value"`
		Count  int    `json:"count"`
		Listed bool   `json:"listed"`
	}
	fetch := func(id testutil.Identity) string {
		t.Helper()
		r := env.Do(t, id, "GET", "/api/employees/base-cities", nil)
		want(t, r, 200)
		var items []sugg
		r.Decode(t, &items)
		parts := make([]string, 0, len(items))
		for _, s := range items {
			p := s.Value + ":" + strconv.Itoa(s.Count)
			if s.Listed {
				p += "*"
			}
			parts = append(parts, p)
		}
		return strings.Join(parts, " ")
	}

	if got := fetch(testutil.Admin); got != "上海:1* 北京:2* Wuxi:2 广州:1 成都:1" {
		t.Fatalf("admin suggestions = %q", got)
	}
	// department scope counts only the user's departments (the child and below); the listed cities are always offered
	scoped := env.CreateUser(t, "t-dept", me, "t_dept")
	if got := fetch(scoped); got != "上海:0* 北京:2* 成都:1" {
		t.Fatalf("scoped suggestions = %q", got)
	}
	empty := env.CreateUser(t, "t-dept-empty", 0, "t_dept")
	if got := fetch(empty); got != "上海:0* 北京:0*" {
		t.Fatalf("suggestions for a user without departments = %q", got)
	}

	// who may read it: anyone who may view, create or edit employees
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/employees/base-cities", nil), 401)
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/employees/base-cities", nil), 403)
	want(t, env.Do(t, testutil.User("t-full"), "GET", "/api/employees/base-cities", nil), 200)
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_emp_create','t_emp_create','',false,'all') ON CONFLICT (code) DO NOTHING`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id)
		SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 't_emp_create' AND p.code = 'employee:create'
		AND NOT EXISTS (SELECT 1 FROM role_permissions x WHERE x.role_id = r.id AND x.permission_id = p.id)`)
	creator := env.CreateUser(t, "t-emp-create", 0, "t_emp_create")
	want(t, env.Do(t, creator, "GET", "/api/employees/base-cities", nil), 200)
	want(t, env.Do(t, creator, "GET", "/api/employees", nil), 403)
}

func TestEmployeeImportWorkplaceAndBaseCity(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	hq := env.Workplace(t, cid, "上海总部")
	betaHQ := env.Workplace(t, other, "Beta HQ")
	off := env.Workplace(t, cid, "停用职场")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, off)

	// an existing employee of the other company, overwritten by the import
	betaEmp := env.Employee(t, "Beta 员工")
	env.Exec(t, `UPDATE employees SET employee_no = 'B-1', company_id = $1, base_city = '杭州', workplace_id = NULL WHERE id = $2`, other, betaEmp)
	keep := env.Employee(t, "保持")
	env.Exec(t, `UPDATE employees SET employee_no = 'K-1', base_city = '苏州', workplace_id = $1 WHERE id = $2`, hq, keep)

	rows := []map[string]any{
		{"name": "新人甲", "employee_no": "N-1", "workplace": " 上海总部 ", "base_city": " 南京 "},
		{"name": "新人乙", "employee_no": "N-2", "workplace": "上海总部"},
		{"name": "新人丙", "employee_no": "N-3", "workplace": "Beta HQ"}, // another company's workplace
		{"name": "新人丁", "employee_no": "N-4", "workplace": "上海 总部"},   // case and spaces are ignored
		{"name": "错一", "employee_no": "E-1", "workplace": "不存在"},
		{"name": "错三", "employee_no": "E-3", "workplace": "停用职场"}, // inactive
		{"name": "错四", "employee_no": "E-4", "base_city": strings.Repeat("城", 51)},
		{"name": "Beta 员工", "employee_no": "B-1", "workplace": "上海总部"}, // overwrite: any workplace
		{"name": "保持", "employee_no": "K-1"},                           // overwrite with empty cells: unchanged
	}
	r := env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{"rows": rows, "overwrite": true})
	want(t, r, 200)
	var res struct {
		Created, Updated, Errors int
		Rows                     []struct {
			EmployeeNo string `json:"employee_no"`
			Action     string `json:"action"`
			Error      string `json:"error"`
		}
	}
	r.Decode(t, &res)
	if res.Created != 4 || res.Updated != 2 || res.Errors != 3 {
		t.Fatalf("import result %+v", res)
	}
	for _, row := range res.Rows {
		isErr := strings.HasPrefix(row.EmployeeNo, "E-")
		if isErr != (row.Action == "error") || isErr == (row.Error == "") {
			t.Errorf("row %s: action=%s error=%q", row.EmployeeNo, row.Action, row.Error)
		}
	}
	// the row errors are shown to the user as they are, so they are Chinese and name what was wrong
	errs := map[string]string{}
	for _, row := range res.Rows {
		errs[row.EmployeeNo] = row.Error
	}
	for no, exp := range map[string]string{
		"E-1": "找不到名为「不存在」的职场",
		"E-3": "职场「停用职场」已停用，不能再分配给员工",
		"E-4": "Base地不能超过 50 个字符", // the message of EMPLOYEE_BASE_CITY_TOO_LONG
	} {
		if errs[no] != exp {
			t.Errorf("row %s: error %q, want %q", no, errs[no], exp)
		}
	}

	byNo := func(no string) (int, string) {
		t.Helper()
		return empWorkplace(t, env, env.QueryInt(t, `SELECT id FROM employees WHERE employee_no=$1 AND deleted_at IS NULL`, no))
	}
	if w, c := byNo("N-1"); w != hq || c != "南京" {
		t.Errorf("N-1: workplace=%d city=%q", w, c)
	}
	if w, c := byNo("N-2"); w != hq || c != "" {
		t.Errorf("N-2: workplace=%d city=%q", w, c)
	}
	if w, _ := byNo("N-4"); w != hq {
		t.Errorf("N-4 resolved to %d, want %d", w, hq)
	}
	// the workplace is found by name across all workplaces, not only the row's own company's
	if w, _ := byNo("N-3"); w != betaHQ {
		t.Errorf("N-3 resolved to %d, want %d", w, betaHQ)
	}
	if w, c := byNo("B-1"); w != hq || c != "杭州" {
		t.Errorf("B-1: workplace=%d (want %d) city=%q", w, hq, c)
	}
	if w, c := byNo("K-1"); w != hq || c != "苏州" {
		t.Errorf("K-1 changed by empty cells: workplace=%d city=%q", w, c)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE employee_no LIKE 'E-%'`); n != 0 {
		t.Errorf("%d failed rows were imported", n)
	}
}

// The directory sync does not know Base地 or workplaces: approving a WeCom change keeps both.
func TestWeComSyncLeavesWorkplaceAndBaseCityAlone(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	cid := env.DefaultCompanyID(t)
	wp := env.Workplace(t, cid, "上海总部")
	dept := env.Department(t, "研发", 0)
	emp := env.Employee(t, "王五", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'wangwu', email = 'old@corp.com', wecom_status = 1, main_department_id = 1,
		workplace_id = $1, base_city = '上海' WHERE id = $2`, wp, emp)

	svc := newDirectoryService(t, env,
		`[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"wangwu","name":"王五","email":"new@corp.com","position":"架构师","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "employee", "wangwu")
	want(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+itoa(id)+"/approve", nil), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND email = 'new@corp.com'`, emp); n != 1 {
		t.Fatal("the reviewed change was not applied")
	}
	if w, c := empWorkplace(t, env, emp); w != wp || c != "上海" {
		t.Fatalf("the sync changed workplace=%d city=%q", w, c)
	}
}

// An employee without a company can still be given a workplace: the workplace no longer depends on the company.
func TestEmployeeImportWorkplaceForAnEmployeeWithoutCompany(t *testing.T) {
	env := testutil.New(t)
	hq := env.Workplace(t, env.DefaultCompanyID(t), "上海总部")
	id := env.Employee(t, "无公司")
	env.Exec(t, `UPDATE employees SET employee_no = 'X-1', company_id = NULL WHERE id = $1`, id)
	r := env.Do(t, testutil.Admin, "POST", "/api/employees/import", map[string]any{
		"overwrite": true, "rows": []map[string]any{{"name": "无公司", "employee_no": "X-1", "workplace": "上海总部"}},
	})
	want(t, r, 200)
	var res struct {
		Updated int
		Errors  int
		Rows    []struct{ Error string }
	}
	r.Decode(t, &res)
	if res.Errors != 0 || res.Updated != 1 {
		t.Fatalf("result %+v", res)
	}
	if w, _ := empWorkplace(t, env, id); w != hq {
		t.Fatalf("workplace = %d, want %d", w, hq)
	}
}
