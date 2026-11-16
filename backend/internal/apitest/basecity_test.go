//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The list is a preference over the dictionary (migration 000241): a row names a district code, the name comes from
// the dictionary, and the text column is left for the rows production typed in by hand (a name the dictionary does
// not carry). Codes used here: 110000 北京, 310000 上海, 330000 浙江 (a province), 330100 杭州, 330200 宁波,
// 440100 广州, 510100 成都, 320500 苏州.

// emptyBaseCities clears the seeded list so a test works on a few cities of its own.
func emptyBaseCities(t *testing.T, env *testutil.Env) {
	t.Helper()
	env.Exec(t, `TRUNCATE base_cities RESTART IDENTITY`)
}

// legacyCity inserts a row of the kind production may still hold: a name the dictionary does not carry, so no code.
func legacyCity(t *testing.T, env *testutil.Env, name string, sortOrder int) {
	t.Helper()
	env.Exec(t, `INSERT INTO base_cities (name, sort_order) VALUES ($1, $2)`, name, sortOrder)
}

func createCity(t *testing.T, env *testutil.Env, body map[string]any) map[string]any {
	t.Helper()
	r := env.Do(t, testutil.Admin, "POST", "/api/base-cities", body)
	want(t, r, 201)
	return r.Map(t)
}

func listCities(t *testing.T, env *testutil.Env, id testutil.Identity, query string) []map[string]any {
	t.Helper()
	r := env.Do(t, id, "GET", "/api/base-cities"+query, nil)
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	return items
}

func cityNames(items []map[string]any) string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it["name"].(string))
	}
	return strings.Join(out, "|")
}

func cityBy(items []map[string]any, name string) map[string]any {
	for _, it := range items {
		if it["name"] == name {
			return it
		}
	}
	return nil
}

// The seeded list is a preference over the dictionary: every row points at a city, and the name it is served with is
// the dictionary's, not a text somebody kept in a second place.
func TestBaseCitySeededListIsServedInOrder(t *testing.T) {
	env := testutil.New(t)
	items := listCities(t, env, testutil.Admin, "")
	if len(items) < 70 {
		t.Fatalf("the seeded list has %d cities", len(items))
	}
	if !strings.HasPrefix(cityNames(items), "北京|上海|广州|深圳") {
		t.Fatalf("seed order lost: %s", cityNames(items)[:60])
	}
	for _, it := range items {
		if it["is_active"] != true || it["employee_count"] != float64(0) {
			t.Fatalf("unexpected seeded city %v", it)
		}
		if code, _ := it["district_code"].(string); code == "" {
			t.Fatalf("the seeded city %v carries no district code", it)
		}
		if level, _ := it["level"].(float64); level != 1 && level != 2 {
			t.Fatalf("the seeded city %v has no dictionary level", it)
		}
	}
	// a whole region (北京) is a row of its own; a city (广州) carries the province above it
	beijing := cityBy(items, "北京")
	if beijing["district_code"] != "110000" || beijing["level"] != float64(1) || beijing["parent_name"] != nil {
		t.Fatalf("北京 = %v", beijing)
	}
	guangzhou := cityBy(items, "广州")
	if guangzhou["district_code"] != "440100" || guangzhou["level"] != float64(2) || guangzhou["parent_name"] != "广东" {
		t.Fatalf("广州 = %v", guangzhou)
	}
}

func TestBaseCityCRUD(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)

	a := createCity(t, env, map[string]any{"district_code": "330100"})
	if a["name"] != "杭州" || a["district_code"] != "330100" || a["level"] != float64(2) || a["parent_name"] != "浙江" ||
		a["is_active"] != true || a["sort_order"] != float64(10) || a["employee_count"] != float64(0) {
		t.Fatalf("created %v", a)
	}
	// without a position a city goes to the end; an explicit one is kept; is_active can be false
	b := createCity(t, env, map[string]any{"district_code": "510100"})
	c := createCity(t, env, map[string]any{"district_code": "320500", "sort_order": 5, "is_active": false})
	if b["sort_order"] != float64(20) || c["sort_order"] != float64(5) || c["is_active"] != false {
		t.Fatalf("sort/active: %v %v", b, c)
	}
	// the name is the dictionary's: it is written from the dictionary, whatever spelling was typed
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE district_code='330100' AND name='杭州' AND sort_order=10 AND is_active AND deleted_at IS NULL`); n != 1 {
		t.Fatal("杭州 not stored with the dictionary name")
	}
	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "苏州|杭州|成都" {
		t.Fatalf("list order = %s", got)
	}
	if got := cityNames(listCities(t, env, testutil.Admin, "?active=true")); got != "杭州|成都" {
		t.Fatalf("active list = %s", got)
	}

	// update: sort_order omitted = unchanged, is_active applied; a name in the body is ignored (a city is not renamed)
	path := "/api/base-cities/" + itoa(idOf(a))
	r := env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "T-改名", "is_active": false})
	want(t, r, 200)
	if got := r.Map(t); got["name"] != "杭州" || got["sort_order"] != float64(10) || got["is_active"] != false {
		t.Fatalf("updated %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"is_active": true, "sort_order": 99}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE id=$1 AND name='杭州' AND sort_order=99 AND is_active`, idOf(a)); n != 1 {
		t.Fatal("update not stored")
	}

	// delete is soft, then the city is gone for every call and its code is free again
	want(t, env.Do(t, testutil.Admin, "DELETE", path, nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE id=$1 AND deleted_at IS NOT NULL`, idOf(a)); n != 1 {
		t.Fatal("delete must be soft")
	}
	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "苏州|成都" {
		t.Fatalf("a deleted city is still listed: %s", got)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"is_active": true}), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", path, nil), 404)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/999999", map[string]any{"is_active": true}), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/999999", nil), 404)
	again := createCity(t, env, map[string]any{"district_code": "330100"})
	if idOf(again) == idOf(a) {
		t.Fatal("a new row is expected")
	}
	if again["name"] != "杭州" || again["is_active"] != true {
		t.Fatalf("re-created %v", again)
	}
}

func TestBaseCityValidation400(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	for name, body := range map[string]any{
		"missing district":   map[string]any{},
		"blank district":     map[string]any{"district_code": "   "},
		"unknown district":   map[string]any{"district_code": "999999"},
		"district not six":   map[string]any{"district_code": "33010"},
		"district is a name": map[string]any{"district_code": "杭州"},
		"not json":           "{nope",
	} {
		t.Run("create "+name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities", body), 400)
		})
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 0 {
		t.Fatalf("a rejected create inserted %d rows", n)
	}

	c := createCity(t, env, map[string]any{"district_code": "320100"})
	path := "/api/base-cities/" + itoa(idOf(c))
	for name, body := range map[string]any{
		"is_active required": map[string]any{"sort_order": 3},
		"empty body":         map[string]any{},
		"is_active null":     map[string]any{"is_active": nil},
		"not json":           "{nope",
	} {
		t.Run("update "+name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Admin, "PUT", path, body), 400)
		})
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/abc", map[string]any{"is_active": true}), 400)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/abc", nil), 400)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE id=$1 AND name='南京' AND is_active`, idOf(c)); n != 1 {
		t.Fatal("a rejected update changed the city")
	}
}

func TestBaseCityDuplicateDistrict400(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	createCity(t, env, map[string]any{"district_code": "110000"})
	hangzhou := createCity(t, env, map[string]any{"district_code": "330100"})
	// the same city twice is refused with the code the settings page shows
	r := env.Do(t, testutil.Admin, "POST", "/api/base-cities", map[string]any{"district_code": "330100"})
	wantCoded(t, r, 400, "BASE_CITY_DISTRICT_TAKEN", nil)
	wantCoded(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities", map[string]any{"district_code": " 330100 "}),
		400, "BASE_CITY_DISTRICT_TAKEN", nil)
	// an inactive city still holds its code
	env.Exec(t, `UPDATE base_cities SET is_active = FALSE WHERE id = $1`, idOf(hangzhou))
	wantCoded(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities", map[string]any{"district_code": "330100"}),
		400, "BASE_CITY_DISTRICT_TAKEN", nil)
	// a legacy row holds its name, so the same text cannot be taken by a second row either
	legacyCity(t, env, "T-Other", 30)
	if _, err := env.Pool.Exec(t.Context(), `INSERT INTO base_cities (name, sort_order) VALUES ('T-OTHER', 40)`); err == nil {
		t.Fatal("a legacy name was taken twice")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 3 {
		t.Fatalf("want 3 cities, got %d", n)
	}
}

func TestBaseCityReorder(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	a := idOf(createCity(t, env, map[string]any{"district_code": "330100"}))
	b := idOf(createCity(t, env, map[string]any{"district_code": "510100"}))
	c := idOf(createCity(t, env, map[string]any{"district_code": "320500", "is_active": false}))
	gone := idOf(createCity(t, env, map[string]any{"district_code": "440100"}))
	legacyCity(t, env, "T-Legacy", 90) // a row without a code is ordered like any other
	legacy := env.QueryInt(t, `SELECT id FROM base_cities WHERE name = 'T-Legacy'`)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/"+itoa(gone), nil), 204)

	r := env.Do(t, testutil.Admin, "POST", "/api/base-cities/reorder", map[string]any{"ids": []int{c, a, b, legacy}})
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	if cityNames(items) != "苏州|杭州|成都|T-Legacy" {
		t.Fatalf("reorder answer = %s", cityNames(items))
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE (id=$1 AND sort_order=10) OR (id=$2 AND sort_order=20) OR (id=$3 AND sort_order=30)`, c, a, b); n != 3 {
		t.Fatal("sort_order not stored as 10, 20, 30")
	}

	// every live city exactly once, nothing else: anything else is 400 and changes nothing
	for name, ids := range map[string][]int{
		"one missing":    {a, b},
		"a duplicate":    {a, b, b},
		"an unknown id":  {a, b, 999999},
		"a deleted city": {a, b, gone},
		"empty":          {},
		"extra":          {a, b, c, gone},
	} {
		t.Run(name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities/reorder", map[string]any{"ids": ids}), 400)
		})
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities/reorder", "{nope"), 400)
	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "苏州|杭州|成都|T-Legacy" {
		t.Fatalf("a rejected reorder changed the order: %s", got)
	}
}

func TestBaseCityPermissions(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	c := createCity(t, env, map[string]any{"district_code": "440100"})
	path := "/api/base-cities/" + itoa(idOf(c))
	body := map[string]any{"district_code": "330100", "is_active": true, "ids": []int{idOf(c)}}

	routes := [][2]string{{"POST", "/api/base-cities"}, {"PUT", path}, {"DELETE", path}, {"POST", "/api/base-cities/reorder"}}
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/base-cities", nil), 401)
	for _, rt := range routes {
		want(t, env.Do(t, testutil.Anonymous, rt[0], rt[1], body), 401)
	}
	// without config:edit: the list is readable (the settings page shows it), writes are 403
	for _, who := range []string{"t-none", "t-dept"} {
		id := testutil.User(who)
		if got := cityNames(listCities(t, env, id, "")); got != "广州" {
			t.Fatalf("%s reads %q", who, got)
		}
		for _, rt := range routes {
			want(t, env.Do(t, id, rt[0], rt[1], body), 403)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE district_code='440100' AND deleted_at IS NULL`); n != 1 {
		t.Fatal("a forbidden write changed the list")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 1 {
		t.Fatal("a forbidden create inserted a row")
	}
	// config:edit may write
	want(t, env.Do(t, testutil.User("t-full"), "POST", "/api/base-cities", map[string]any{"district_code": "440300"}), 201)
	want(t, env.Do(t, testutil.User("t-full"), "PUT", path, map[string]any{"is_active": false}), 200)
}

// The count is the people employed today whose Base地 is the city: by code, and a province counts the cities under
// it -- the reason the list points at the dictionary at all. A row the dictionary does not know still counts the
// texts employees wrote (its own semantics, kept).
func TestBaseCityEmployeeCount(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	createCity(t, env, map[string]any{"district_code": "330100"}) // 杭州, a city
	createCity(t, env, map[string]any{"district_code": "330000"}) // 浙江, the province above it
	legacyCity(t, env, "T-Legacy", 0)

	e1, e2, e3, e4, e5 := env.Employee(t, "e1"), env.Employee(t, "e2"), env.Employee(t, "e3"), env.Employee(t, "e4"), env.Employee(t, "e5")
	// the dictionary channel: which city a person sits in
	for _, c := range []struct {
		code     string
		employee int
	}{{"330100", e1}, {"330200", e2}, {"330100", e3}, {"110000", e4}} {
		env.Exec(t, `UPDATE employees SET district_code = $1, base_city = NULL WHERE id = $2`, c.code, c.employee)
	}
	// e3 left 30 days ago: nobody employed today, so no city and no province counts them
	env.Exec(t, `UPDATE employees SET status='resigned', resign_date = business_today() - 30 WHERE id = $1`, e3)
	// someone whose Base地 is a hand-typed text: the legacy row counts it, the coded rows do not
	env.Exec(t, `UPDATE employees SET base_city = 'T-Legacy' WHERE id = $1`, e5)

	items := listCities(t, env, testutil.Admin, "")
	count := func(name string) float64 {
		it := cityBy(items, name)
		if it == nil {
			t.Fatalf("%s is not in %v", name, cityNames(items))
		}
		return it["employee_count"].(float64)
	}
	if got := count("杭州"); got != 1 {
		t.Fatalf("杭州 counts %v, want 1 (the person employed today, not the one who left)", got)
	}
	if got := count("浙江"); got != 2 {
		t.Fatalf("浙江 counts %v, want 2 (杭州 and 宁波, its cities)", got)
	}
	if got := count("T-Legacy"); got != 1 {
		t.Fatalf("a row without a code counts %v, want 1 (the text)", got)
	}

	// deleting a row of the list never touches a person
	path := "/api/base-cities/" + itoa(idOf(cityBy(items, "杭州")))
	want(t, env.Do(t, testutil.Admin, "DELETE", path, nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id IN ($1, $2) AND district_code='330100'`, e1, e3); n != 2 {
		t.Fatal("deleting a city changed an employee's Base地")
	}
}

// A row production typed in by hand (a name the dictionary does not carry) is served, counted and deletable -- it is
// shown as "not in the dictionary" -- and no write may invent another one: the list takes codes only.
func TestBaseCityLegacyRowIsServedAndOnlyDeletable(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	legacyCity(t, env, "T-Not-In-Dictionary", 10)

	items := listCities(t, env, testutil.Admin, "")
	if len(items) != 1 {
		t.Fatalf("items = %v", items)
	}
	it := items[0]
	if it["district_code"] != nil || it["name"] != "T-Not-In-Dictionary" || it["level"] != nil || it["parent_name"] != nil {
		t.Fatalf("a row without a code is served as %v", it)
	}
	// it can still be switched off, so it can be taken out of the suggestions
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/"+itoa(idOf(it)), map[string]any{"is_active": false}), 200)
	if got := listCities(t, env, testutil.Admin, "?active=true"); len(got) != 0 {
		t.Fatalf("a switched-off legacy row is still active: %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/"+itoa(idOf(it)), nil), 204)
	if got := listCities(t, env, testutil.Admin, ""); len(got) != 0 {
		t.Fatalf("a deleted legacy row is still listed: %v", got)
	}
}
