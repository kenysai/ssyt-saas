//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// coded is one request and the error it must be answered with.
type coded struct {
	name         string
	id           testutil.Identity
	method, path string
	body         any
	status       int
	code         string
	details      map[string]any
}

func runCoded(t *testing.T, env *testutil.Env, cases []coded) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			id := c.id
			if id == (testutil.Identity{}) {
				id = testutil.Admin
			}
			r := env.Do(t, id, c.method, c.path, c.body)
			wantCoded(t, r, c.status, c.code, c.details)
			noLeak(t, r, "Key: '", "json: cannot unmarshal", "invalid character", "SQLSTATE", "pgx", "strconv")
		})
	}
}

func TestCompanyErrorCodes(t *testing.T) {
	env := testutil.New(t)
	synced := env.DefaultCompanyID(t)
	taken := env.Company(t, "已存在", "Y", 4, 1)
	withEmployee := env.Company(t, "有人", "P", 4, 1)
	env.Exec(t, `UPDATE employees SET company_id = $1 WHERE id = $2`, withEmployee, env.Employee(t, "员工"))
	withWorkplace := env.Company(t, "有职场", "W", 4, 1)
	env.Workplace(t, withWorkplace, "上海")
	body := func(change func(m map[string]any)) map[string]any {
		m := map[string]any{"name": "新公司", "employee_no_prefix": "N", "employee_no_width": 4, "employee_no_next": 1}
		if change != nil {
			change(m)
		}
		return m
	}
	before := env.QueryInt(t, `SELECT count(*) FROM companies`)

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "POST", path: "/api/companies", body: body(nil), status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/companies", body: body(nil), status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: "/api/companies", body: "{not json", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "a number sent as text", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["employee_no_width"] = "four" }),
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "employee_no_width"}},
		{name: "name blank", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["name"] = "  " }),
			status: 400, code: "COMPANY_NAME_REQUIRED"},
		{name: "name too long", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["name"] = strings.Repeat("n", 101) }),
			status: 400, code: "COMPANY_NAME_TOO_LONG", details: map[string]any{"max": float64(100)}},
		{name: "prefix", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["employee_no_prefix"] = "A-B!" }),
			status: 400, code: "COMPANY_EMPLOYEE_NO_PREFIX_INVALID", details: map[string]any{"max": float64(20)}},
		{name: "width", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["employee_no_width"] = 13 }),
			status: 400, code: "COMPANY_EMPLOYEE_NO_WIDTH_INVALID", details: map[string]any{"min": float64(1), "max": float64(12)}},
		{name: "next", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["employee_no_next"] = -1 }),
			status: 400, code: "COMPANY_EMPLOYEE_NO_NEXT_INVALID"},
		{name: "name taken", method: "POST", path: "/api/companies", body: body(func(m map[string]any) { m["name"] = "已存在" }),
			status: 409, code: "COMPANY_NAME_TAKEN"},
		{name: "id not a number", method: "PUT", path: "/api/companies/abc", body: body(nil), status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "update unknown", method: "PUT", path: "/api/companies/999999", body: body(nil), status: 404, code: "COMPANY_NOT_FOUND"},
		{name: "rename onto another", method: "PUT", path: "/api/companies/" + itoa(withEmployee), body: body(func(m map[string]any) { m["name"] = "已存在" }),
			status: 409, code: "COMPANY_NAME_TAKEN"},
		{name: "delete unknown", method: "DELETE", path: "/api/companies/999999", status: 404, code: "COMPANY_NOT_FOUND"},
		{name: "delete with employees", method: "DELETE", path: "/api/companies/" + itoa(withEmployee), status: 409, code: "COMPANY_HAS_EMPLOYEES"},
		{name: "delete with workplaces", method: "DELETE", path: "/api/companies/" + itoa(withWorkplace), status: 409, code: "COMPANY_HAS_WORKPLACES"},
		{name: "delete the synced one", method: "DELETE", path: "/api/companies/" + itoa(synced), status: 409, code: "COMPANY_IS_SYNCED"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM companies`); n != before {
		t.Errorf("refused requests wrote companies: %d, want %d", n, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE deleted_at IS NOT NULL`); n != 0 {
		t.Errorf("a refused delete deleted %d companies", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE name = '已存在' AND id = $1`, taken); n != 1 {
		t.Error("the taken company changed")
	}
}

func TestWorkplaceErrorCodes(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 4, 1)
	wp := env.Workplace(t, cid, "上海")
	used := env.Workplace(t, cid, "北京")
	env.Workplace(t, other, "广州") // names are global: another company's workplace holds its name too
	env.Exec(t, `UPDATE employees SET workplace_id = $1 WHERE id = $2`, used, env.Employee(t, "员工"))
	body := func(change func(m map[string]any)) map[string]any {
		m := map[string]any{"company_id": cid, "name": "深圳", "is_active": true}
		if change != nil {
			change(m)
		}
		return m
	}
	path := "/api/workplaces/" + itoa(wp)
	before := env.QueryInt(t, `SELECT count(*) FROM workplaces`)

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/workplaces", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/workplaces", body: body(nil), status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: "/api/workplaces", body: "{not json", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "company_id filter not a number", method: "GET", path: "/api/workplaces?company_id=abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "company_id"}},
		{name: "name blank", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { m["name"] = " " }),
			status: 400, code: "WORKPLACE_NAME_REQUIRED"},
		{name: "name too long", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { m["name"] = strings.Repeat("n", 101) }),
			status: 400, code: "WORKPLACE_NAME_TOO_LONG", details: map[string]any{"max": float64(100)}},
		{name: "address too long", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { m["address"] = strings.Repeat("a", 256) }),
			status: 400, code: "WORKPLACE_ADDRESS_TOO_LONG", details: map[string]any{"max": float64(255)}},
		{name: "type", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { m["type"] = "partner" }),
			status: 400, code: "WORKPLACE_TYPE_INVALID"},
		{name: "no company", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { delete(m, "company_id") }),
			status: 400, code: "WORKPLACE_COMPANY_REQUIRED"},
		{name: "unknown company", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { m["company_id"] = 999999 }),
			status: 400, code: "WORKPLACE_COMPANY_NOT_FOUND"},
		{name: "name taken", method: "POST", path: "/api/workplaces", body: body(func(m map[string]any) { m["name"] = " 上 海 " }),
			status: 409, code: "WORKPLACE_NAME_TAKEN"},
		{name: "update without is_active", method: "PUT", path: path, body: body(func(m map[string]any) { delete(m, "is_active") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "is_active"}},
		{name: "on-site without a client", method: "PUT", path: path, body: body(func(m map[string]any) { m["type"] = "onsite" }),
			status: 400, code: "WORKPLACE_CLIENT_REQUIRED"},
		{name: "on-site with an unknown client", method: "PUT", path: path, body: body(func(m map[string]any) {
			m["type"], m["client_id"] = "onsite", 999999
		}), status: 400, code: "WORKPLACE_CLIENT_NOT_FOUND"},
		{name: "rename onto another", method: "PUT", path: path, body: body(func(m map[string]any) { m["name"] = "北京" }),
			status: 409, code: "WORKPLACE_NAME_TAKEN"},
		{name: "rename onto another company's", method: "PUT", path: path, body: body(func(m map[string]any) { m["name"] = "广州" }),
			status: 409, code: "WORKPLACE_NAME_TAKEN"},
		{name: "id not a number", method: "PUT", path: "/api/workplaces/abc", body: body(nil), status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "update unknown", method: "PUT", path: "/api/workplaces/999999", body: body(nil), status: 404, code: "WORKPLACE_NOT_FOUND"},
		{name: "delete unknown", method: "DELETE", path: "/api/workplaces/999999", status: 404, code: "WORKPLACE_NOT_FOUND"},
		{name: "delete in use", method: "DELETE", path: "/api/workplaces/" + itoa(used), status: 409, code: "WORKPLACE_HAS_EMPLOYEES"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces`); n != before {
		t.Errorf("refused requests wrote workplaces: %d, want %d", n, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id = $1 AND name = '上海' AND company_id = $2`, wp, cid); n != 1 {
		t.Error("a refused update changed the workplace")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE deleted_at IS NOT NULL`); n != 0 {
		t.Error("a refused delete deleted a workplace")
	}
}

func TestBaseCityErrorCodes(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	a := idOf(createCity(t, env, map[string]any{"district_code": "310000"}))
	b := idOf(createCity(t, env, map[string]any{"district_code": "110000"}))
	path := "/api/base-cities/" + itoa(a)

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/base-cities", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/base-cities", body: map[string]any{"district_code": "330100"}, status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: "/api/base-cities", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "district missing", method: "POST", path: "/api/base-cities", body: map[string]any{}, status: 400, code: "BASE_CITY_DISTRICT_REQUIRED"},
		{name: "district blank", method: "POST", path: "/api/base-cities", body: map[string]any{"district_code": "　"}, status: 400, code: "BASE_CITY_DISTRICT_REQUIRED"},
		{name: "district unknown", method: "POST", path: "/api/base-cities", body: map[string]any{"district_code": "999999"}, status: 400, code: "BASE_CITY_DISTRICT_UNKNOWN"},
		{name: "district not a code", method: "POST", path: "/api/base-cities", body: map[string]any{"district_code": "33010"}, status: 400, code: "BASE_CITY_DISTRICT_UNKNOWN"},
		{name: "district taken", method: "POST", path: "/api/base-cities", body: map[string]any{"district_code": " 310000 "}, status: 400, code: "BASE_CITY_DISTRICT_TAKEN"},
		{name: "update without is_active", method: "PUT", path: path, body: map[string]any{"sort_order": 5},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "is_active"}},
		{name: "id not a number", method: "DELETE", path: "/api/base-cities/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "update unknown", method: "PUT", path: "/api/base-cities/999999", body: map[string]any{"is_active": true}, status: 404, code: "BASE_CITY_NOT_FOUND"},
		{name: "delete unknown", method: "DELETE", path: "/api/base-cities/999999", status: 404, code: "BASE_CITY_NOT_FOUND"},
		{name: "reorder missing one", method: "POST", path: "/api/base-cities/reorder", body: map[string]any{"ids": []int{a}}, status: 400, code: "BASE_CITY_ORDER_MISMATCH"},
		{name: "reorder twice the same", method: "POST", path: "/api/base-cities/reorder", body: map[string]any{"ids": []int{a, a}}, status: 400, code: "BASE_CITY_ORDER_MISMATCH"},
	})

	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "上海|北京" {
		t.Errorf("refused requests changed the list: %s", got)
	}
	_ = b
}

// An internal error (here: the database refuses the write) is a 500 INTERNAL_ERROR whose answer says nothing of it.
func TestConfigListsInternalErrorsDoNotLeak(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	const secret = "secret-internal-detail-7731"
	for _, c := range []struct {
		table, path string
		body        map[string]any
	}{
		{"companies", "/api/companies", map[string]any{"name": "X", "employee_no_prefix": "X", "employee_no_width": 4, "employee_no_next": 1}},
		{"workplaces", "/api/workplaces", map[string]any{"company_id": cid, "name": "X", "is_active": true}},
		{"base_cities", "/api/base-cities", map[string]any{"district_code": "130700"}},
	} {
		t.Run(c.table, func(t *testing.T) {
			failNextWrite(t, env, c.table, secret)
			r := env.Do(t, testutil.Admin, "POST", c.path, c.body)
			wantCoded(t, r, 500, "INTERNAL_ERROR", nil)
			noLeak(t, r, secret, "ERROR:", "SQLSTATE", c.table)
		})
	}
}
