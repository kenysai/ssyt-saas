//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func wpBody(companyID int, name string) map[string]any {
	return map[string]any{"company_id": companyID, "name": name, "is_active": true}
}

func createWorkplace(t *testing.T, env *testutil.Env, companyID int, name string) map[string]any {
	t.Helper()
	r := env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(companyID, name))
	want(t, r, 201)
	return r.Map(t)
}

func listWorkplaces(t *testing.T, env *testutil.Env, id testutil.Identity, query string) []map[string]any {
	t.Helper()
	r := env.Do(t, id, "GET", "/api/workplaces"+query, nil)
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	return items
}

func TestWorkplaceCRUD(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)

	r := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{
		"company_id": cid, "name": "  陆家嘴 ", "address": " 浦东新区世纪大道 100 号 ",
	})
	want(t, r, 201)
	w := r.Map(t)
	id := idOf(w)
	if w["name"] != "陆家嘴" || w["type"] != "own" || w["address"] != "浦东新区世纪大道 100 号" || w["is_active"] != true ||
		w["company_name"] != "我司" || w["employee_count"] != float64(0) {
		t.Fatalf("unexpected workplace %v", w)
	}
	for _, gone := range []string{"alias", "display_name", "sort_order"} {
		if _, ok := w[gone]; ok {
			t.Fatalf("the removed field %s is still in the answer: %v", gone, w)
		}
	}
	// stored trimmed; type defaults to 我司 (own), is_active to true
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id=$1 AND name='陆家嘴' AND type='own' AND is_active`, id); n != 1 {
		t.Fatal("workplace not stored as expected")
	}
	isv := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{"company_id": cid, "name": "客户现场", "type": "isv"})
	want(t, isv, 201)
	if isv.Map(t)["type"] != "isv" {
		t.Fatalf("type not taken: %v", isv.Map(t))
	}

	r = env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), map[string]any{
		"name": "上海总部", "type": "isv", "address": "新地址", "is_active": false,
	})
	want(t, r, 200)
	if got := r.Map(t); got["name"] != "上海总部" || got["type"] != "isv" || got["is_active"] != false || got["address"] != "新地址" {
		t.Fatalf("not updated: %v", got)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id=$1 AND name='上海总部' AND type='isv' AND NOT is_active`, id); n != 1 {
		t.Fatal("update not stored")
	}
	// an omitted type keeps the current one
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), map[string]any{"name": "上海总部", "address": "新地址", "is_active": false}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id=$1 AND type='isv'`, id); n != 1 {
		t.Fatal("an omitted type changed the type")
	}

	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(id), nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id=$1 AND deleted_at IS NOT NULL`, id); n != 1 {
		t.Fatal("delete must be soft")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), wpBody(cid, "x")), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(id), nil), 404)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/workplaces/999999", wpBody(cid, "x")), 404)
}

// Regression: a PUT that left out an optional field (the address) cleared it. Omitted optional fields now stay as
// they are; sending them, even empty, still changes them.
func TestWorkplaceUpdateKeepsOmittedFields(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	r := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{
		"company_id": cid, "name": "陆家嘴", "type": "isv", "address": "世纪大道 100 号",
	})
	want(t, r, 201)
	path := "/api/workplaces/" + itoa(idOf(r.Map(t)))
	stored := func() string {
		t.Helper()
		var s string
		if err := env.Pool.QueryRow(t.Context(), `SELECT name || '|' || type || '|' || address || '|' || is_active FROM workplaces WHERE id = $1`,
			idOf(r.Map(t))).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "陆家嘴园区", "is_active": true}), 200)
	if got := stored(); got != "陆家嘴园区|isv|世纪大道 100 号|true" {
		t.Fatalf("omitted fields changed: %s", got)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "陆家嘴园区", "type": nil, "address": nil, "is_active": false}), 200)
	if got := stored(); got != "陆家嘴园区|isv|世纪大道 100 号|false" {
		t.Fatalf("null fields changed: %s", got)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "陆家嘴园区", "type": "own", "address": "", "is_active": true}), 200)
	if got := stored(); got != "陆家嘴园区|own|"+"|true" {
		t.Fatalf("sent fields not applied: %s", got)
	}
	// a POST without an address stores none
	r2 := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{"company_id": cid, "name": "无地址"})
	want(t, r2, 201)
	if r2.Map(t)["address"] != "" {
		t.Fatalf("address = %v", r2.Map(t)["address"])
	}
}

func TestWorkplaceValidation400(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	mut := map[string]func(m map[string]any){
		"empty name":        func(m map[string]any) { m["name"] = "   " },
		"name too long":     func(m map[string]any) { m["name"] = strings.Repeat("名", 101) },
		"unknown type":      func(m map[string]any) { m["type"] = "partner" },
		"empty type":        func(m map[string]any) { m["type"] = "" },
		"type in Chinese":   func(m map[string]any) { m["type"] = "我司" },
		"address too long":  func(m map[string]any) { m["address"] = strings.Repeat("址", 256) },
		"company missing":   func(m map[string]any) { delete(m, "company_id") },
		"company not found": func(m map[string]any) { m["company_id"] = 999999 },
	}
	for name, f := range mut {
		t.Run(name, func(t *testing.T) {
			b := wpBody(cid, "ok")
			f(b)
			want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", b), 400)
		})
	}
	// the limits themselves are fine
	b := wpBody(cid, strings.Repeat("名", 100))
	b["address"] = strings.Repeat("址", 255)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", b), 201)

	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", "{not json"), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/workplaces?company_id=abc", nil), 400)

	// a soft-deleted company is not a company
	gone := env.Company(t, "Gone", "G", 3, 1)
	env.Exec(t, `UPDATE companies SET deleted_at = NOW() WHERE id = $1`, gone)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(gone, "x")), 400)

	w := createWorkplace(t, env, cid, "Upd")
	path := "/api/workplaces/" + itoa(idOf(w))
	for name, f := range mut {
		if name == "company missing" || name == "company not found" {
			continue
		}
		t.Run("update "+name, func(t *testing.T) {
			b := wpBody(cid, "Upd")
			f(b)
			want(t, env.Do(t, testutil.Admin, "PUT", path, b), 400)
		})
	}
	// is_active is required on PUT
	b = wpBody(cid, "Upd")
	delete(b, "is_active")
	want(t, env.Do(t, testutil.Admin, "PUT", path, b), 400)
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id=$1 AND name='Upd' AND type='own' AND is_active`, idOf(w)); n != 1 {
		t.Fatal("a rejected update changed the workplace")
	}
	// the company cannot be moved
	other := env.Company(t, "Other", "O", 3, 1)
	want(t, env.Do(t, testutil.Admin, "PUT", path, wpBody(other, "Upd")), 400)
	if env.QueryInt(t, `SELECT company_id FROM workplaces WHERE id=$1`, idOf(w)) != cid {
		t.Fatal("company must not change")
	}
	// the same company in the body is fine
	want(t, env.Do(t, testutil.Admin, "PUT", path, wpBody(cid, "Upd")), 200)
}

func TestWorkplacePermissions(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	w := createWorkplace(t, env, cid, "Perm")
	path := "/api/workplaces/" + itoa(idOf(w))

	// anonymous
	for _, c := range [][2]string{{"GET", "/api/workplaces"}, {"POST", "/api/workplaces"}, {"PUT", path}, {"DELETE", path}} {
		want(t, env.Do(t, testutil.Anonymous, c[0], c[1], wpBody(cid, "x")), 401)
	}
	// no config:edit: reads are open, writes are 403 and change nothing
	for _, who := range []string{"t-none", "t-dept"} {
		id := testutil.User(who)
		if got := listWorkplaces(t, env, id, ""); len(got) != 1 {
			t.Fatalf("%s should read the list, got %d", who, len(got))
		}
		want(t, env.Do(t, id, "POST", "/api/workplaces", wpBody(cid, "nope")), 403)
		want(t, env.Do(t, id, "PUT", path, wpBody(cid, "renamed")), 403)
		want(t, env.Do(t, id, "DELETE", path, nil), 403)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE name='Perm' AND deleted_at IS NULL`); n != 1 {
		t.Fatal("a forbidden write changed the workplace")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces`); n != 1 {
		t.Fatalf("a forbidden create inserted a row (%d rows)", n)
	}
	// config:edit may write
	want(t, env.Do(t, testutil.User("t-full"), "POST", "/api/workplaces", wpBody(cid, "ByFull")), 201)
}

func TestWorkplaceNameConflicts409(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	a := createWorkplace(t, env, cid, "上海 Office")
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(cid, "上海 Office")), 409)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(cid, "上海 OFFICE ")), 409) // case + padding
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(cid, "上海office")), 409)   // spacing
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(cid, "上海"+nbsp+"Office")), 409)
	// an inactive workplace still holds its name, a type does not make a name different
	isv := wpBody(cid, "上海 Office")
	isv["type"] = "isv"
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", isv), 409)
	// the same name in another company is fine
	want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", wpBody(other, "上海 Office")), 201)

	b := createWorkplace(t, env, cid, "深圳")
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(idOf(b)), wpBody(cid, "上海 office")), 409)
	// renaming to itself is not a conflict
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(idOf(a)), wpBody(cid, "上海 Office")), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE company_id=$1`, cid); n != 2 {
		t.Fatalf("want 2 workplaces in the company, got %d", n)
	}
}

func TestWorkplaceSoftDeleteFreesNameAndHidesFromList(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	w := createWorkplace(t, env, cid, "Temp")
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(idOf(w)), nil), 204)
	if got := listWorkplaces(t, env, testutil.Admin, ""); len(got) != 0 {
		t.Fatalf("a deleted workplace is still listed: %v", got)
	}
	// the name can be used again
	again := createWorkplace(t, env, cid, "Temp")
	if idOf(again) == idOf(w) {
		t.Fatal("a new row is expected")
	}
}

func TestWorkplaceDeleteBlockedByEmployees(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	w := createWorkplace(t, env, cid, "Busy")
	wid := idOf(w)
	emp := env.Employee(t, "someone")
	env.Exec(t, `UPDATE employees SET workplace_id = $1 WHERE id = $2`, wid, emp)

	r := env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(wid), nil)
	want(t, r, 409)
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE id=$1 AND deleted_at IS NULL`, wid); n != 1 {
		t.Fatal("the workplace must stay")
	}
	if got := listWorkplaces(t, env, testutil.Admin, ""); got[0]["employee_count"] != float64(1) {
		t.Fatalf("employee_count = %v", got[0]["employee_count"])
	}
	// a resigned or soft-deleted employee still blocks only if not deleted: resigned ones block
	env.Exec(t, `UPDATE employees SET status='resigned' WHERE id=$1`, emp)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(wid), nil), 409)
	// once the employee is deleted (soft) the workplace can go
	env.Exec(t, `UPDATE employees SET deleted_at = NOW() WHERE id=$1`, emp)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(wid), nil), 204)
}

func TestWorkplaceListFilters(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	createWorkplace(t, env, cid, "Alpha Office")
	b := createWorkplace(t, env, cid, "Beta Office")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, idOf(b))
	createWorkplace(t, env, other, "Other Co Office")

	namesOf := func(q string) []string {
		var out []string
		for _, w := range listWorkplaces(t, env, testutil.User("t-none"), q) {
			out = append(out, w["name"].(string))
		}
		return out
	}
	eq := func(got []string, exp ...string) {
		t.Helper()
		if strings.Join(got, "|") != strings.Join(exp, "|") {
			t.Fatalf("got %v, want %v", got, exp)
		}
	}
	eq(namesOf(""), "Alpha Office", "Beta Office", "Other Co Office")
	eq(namesOf("?company_id="+itoa(other)), "Other Co Office")
	eq(namesOf("?active=true"), "Alpha Office", "Other Co Office")
	eq(namesOf("?q=alpha"), "Alpha Office") // name, case-insensitive
	eq(namesOf("?q=office&company_id="+itoa(cid)), "Alpha Office", "Beta Office")
	eq(namesOf("?q=%25")) // a percent sign is literal, not a wildcard
}

// Every list shows the 我司 workplaces first, then the names in pinyin order (not in code point order, where 上海
// would come before 北京), across companies; the id breaks ties.
func TestWorkplaceListOrderOwnFirstThenPinyin(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	mk := func(company int, name, typ string) {
		b := wpBody(company, name)
		b["type"] = typ
		want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", b), 201)
	}
	mk(cid, "上海", "own")
	mk(cid, "阿里园区", "isv")
	mk(other, "北京", "own")
	mk(cid, "杭州", "own")
	mk(other, "成都", "isv")
	mk(cid, "Zeta", "own")
	mk(other, "上海", "own")

	var got []string
	for _, w := range listWorkplaces(t, env, testutil.Admin, "") {
		got = append(got, w["name"].(string)+"/"+w["type"].(string))
	}
	exp := "北京/own|杭州/own|上海/own|上海/own|Zeta/own|阿里园区/isv|成都/isv"
	if strings.Join(got, "|") != exp {
		t.Fatalf("order = %s\nwant    %s", strings.Join(got, "|"), exp)
	}
	// the two 上海 of different companies keep their creation order
	ws := listWorkplaces(t, env, testutil.Admin, "")
	if ws[2]["company_id"] != float64(cid) || ws[3]["company_id"] != float64(other) {
		t.Fatalf("tie not broken by id: %v / %v", ws[2], ws[3])
	}
	var own []string
	for _, w := range listWorkplaces(t, env, testutil.Admin, "?company_id="+itoa(cid)) {
		own = append(own, w["name"].(string))
	}
	if strings.Join(own, "|") != "杭州|上海|Zeta|阿里园区" {
		t.Fatalf("company list order = %v", own)
	}
}

func TestCompanyDeleteBlockedByWorkplaces(t *testing.T) {
	env := testutil.New(t)
	cid := env.Company(t, "HasPlaces", "H", 3, 1)
	w := createWorkplace(t, env, cid, "HQ")
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(cid), nil), 409)
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE id=$1 AND deleted_at IS NULL`, cid); n != 1 {
		t.Fatal("the company must stay")
	}
	// once the workplace is deleted the company can go
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/workplaces/"+itoa(idOf(w)), nil), 204)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(cid), nil), 204)
}

func TestAdminExportIncludesWorkplacesAndBaseCities(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	w := createWorkplace(t, env, cid, "Exported")
	emp := env.Employee(t, "exp")
	env.Exec(t, `UPDATE employees SET workplace_id=$1, base_city='杭州' WHERE id=$2`, idOf(w), emp)

	r := env.Do(t, testutil.Admin, "GET", "/api/admin/export", nil)
	want(t, r, 200)
	var tables map[string][]map[string]any
	r.Decode(t, &tables)
	if len(tables["workplaces"]) != 1 || tables["workplaces"][0]["name"] != "Exported" {
		t.Fatalf("workplaces not exported: %v", tables["workplaces"])
	}
	if len(tables["base_cities"]) < 100 {
		t.Fatalf("base_cities not exported: %d rows", len(tables["base_cities"]))
	}
	var found bool
	for _, e := range tables["employees"] {
		if e["name"] == "exp" {
			found = e["base_city"] == "杭州" && e["workplace_id"] == w["id"]
		}
	}
	if !found {
		t.Fatal("the employee's workplace_id/base_city are missing from the export")
	}
}
