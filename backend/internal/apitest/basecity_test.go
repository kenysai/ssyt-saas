//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// emptyBaseCities clears the seeded list so a test works on a few cities of its own.
func emptyBaseCities(t *testing.T, env *testutil.Env) {
	t.Helper()
	env.Exec(t, `TRUNCATE base_cities RESTART IDENTITY`)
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
	}
}

func TestBaseCityCRUD(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)

	a := createCity(t, env, map[string]any{"name": "  杭州 "})
	if a["name"] != "杭州" || a["is_active"] != true || a["sort_order"] != float64(10) || a["employee_count"] != float64(0) {
		t.Fatalf("created %v", a)
	}
	// without a position a city goes to the end; an explicit one is kept; is_active can be false
	b := createCity(t, env, map[string]any{"name": "成都"})
	c := createCity(t, env, map[string]any{"name": "苏州", "sort_order": 5, "is_active": false})
	if b["sort_order"] != float64(20) || c["sort_order"] != float64(5) || c["is_active"] != false {
		t.Fatalf("sort/active: %v %v", b, c)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE name='杭州' AND sort_order=10 AND is_active AND deleted_at IS NULL`); n != 1 {
		t.Fatal("杭州 not stored trimmed")
	}
	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "苏州|杭州|成都" {
		t.Fatalf("list order = %s", got)
	}
	if got := cityNames(listCities(t, env, testutil.Admin, "?active=true")); got != "杭州|成都" {
		t.Fatalf("active list = %s", got)
	}

	// update: name trimmed, sort_order omitted = unchanged, is_active applied
	path := "/api/base-cities/" + itoa(idOf(a))
	r := env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": " 杭州市 ", "is_active": false})
	want(t, r, 200)
	if got := r.Map(t); got["name"] != "杭州市" || got["sort_order"] != float64(10) || got["is_active"] != false {
		t.Fatalf("updated %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "杭州市", "is_active": true, "sort_order": 99}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE id=$1 AND name='杭州市' AND sort_order=99 AND is_active`, idOf(a)); n != 1 {
		t.Fatal("update not stored")
	}

	// delete is soft, then the city is gone for every call and its name is free again
	want(t, env.Do(t, testutil.Admin, "DELETE", path, nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE id=$1 AND deleted_at IS NOT NULL`, idOf(a)); n != 1 {
		t.Fatal("delete must be soft")
	}
	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "苏州|成都" {
		t.Fatalf("a deleted city is still listed: %s", got)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "x", "is_active": true}), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", path, nil), 404)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/999999", map[string]any{"name": "x", "is_active": true}), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/999999", nil), 404)
	again := createCity(t, env, map[string]any{"name": "杭州市"})
	if idOf(again) == idOf(a) {
		t.Fatal("a new row is expected")
	}
}

func TestBaseCityValidation400(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	for name, body := range map[string]any{
		"empty name":    map[string]any{"name": "   "},
		"missing name":  map[string]any{},
		"name too long": map[string]any{"name": strings.Repeat("城", 51)},
		"not json":      "{nope",
	} {
		t.Run("create "+name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities", body), 400)
		})
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 0 {
		t.Fatalf("a rejected create inserted %d rows", n)
	}
	createCity(t, env, map[string]any{"name": strings.Repeat("城", 50)}) // the limit itself is fine

	c := createCity(t, env, map[string]any{"name": "南京"})
	path := "/api/base-cities/" + itoa(idOf(c))
	for name, body := range map[string]any{
		"empty name":         map[string]any{"name": "", "is_active": true},
		"name too long":      map[string]any{"name": strings.Repeat("城", 51), "is_active": true},
		"is_active required": map[string]any{"name": "南京"},
		"not json":           "{nope",
	} {
		t.Run("update "+name, func(t *testing.T) {
			want(t, env.Do(t, testutil.Admin, "PUT", path, body), 400)
		})
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/abc", map[string]any{"name": "x", "is_active": true}), 400)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/abc", nil), 400)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE id=$1 AND name='南京' AND is_active`, idOf(c)); n != 1 {
		t.Fatal("a rejected update changed the city")
	}
}

func TestBaseCityDuplicate409(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	createCity(t, env, map[string]any{"name": "北京"})
	ny := createCity(t, env, map[string]any{"name": "New York"})
	for _, dup := range []string{"北京", " 北 京 ", "北　京", "NEW YORK", "newyork"} {
		want(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities", map[string]any{"name": dup}), 409)
	}
	// renaming onto another city is a conflict, renaming to a variant of itself is not
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/"+itoa(idOf(ny)), map[string]any{"name": "北 京", "is_active": true}), 409)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/base-cities/"+itoa(idOf(ny)), map[string]any{"name": "NEW YORK", "is_active": true}), 200)
	// an inactive city still holds its name
	env.Exec(t, `UPDATE base_cities SET is_active = FALSE`)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/base-cities", map[string]any{"name": "北京"}), 409)
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 2 {
		t.Fatalf("want 2 cities, got %d", n)
	}
}

func TestBaseCityReorder(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	a := idOf(createCity(t, env, map[string]any{"name": "A"}))
	b := idOf(createCity(t, env, map[string]any{"name": "B"}))
	c := idOf(createCity(t, env, map[string]any{"name": "C", "is_active": false}))
	gone := idOf(createCity(t, env, map[string]any{"name": "Gone"}))
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/base-cities/"+itoa(gone), nil), 204)

	r := env.Do(t, testutil.Admin, "POST", "/api/base-cities/reorder", map[string]any{"ids": []int{c, a, b}})
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	if cityNames(items) != "C|A|B" {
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
	if got := cityNames(listCities(t, env, testutil.Admin, "")); got != "C|A|B" {
		t.Fatalf("a rejected reorder changed the order: %s", got)
	}
}

func TestBaseCityPermissions(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	c := createCity(t, env, map[string]any{"name": "广州"})
	path := "/api/base-cities/" + itoa(idOf(c))
	body := map[string]any{"name": "x", "is_active": true, "ids": []int{idOf(c)}}

	routes := [][2]string{{"POST", "/api/base-cities"}, {"PUT", path}, {"DELETE", path}, {"POST", "/api/base-cities/reorder"}}
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/base-cities", nil), 401)
	for _, rt := range routes {
		want(t, env.Do(t, testutil.Anonymous, rt[0], rt[1], body), 401)
	}
	// without config:edit: the list is readable (the employee form needs it), writes are 403
	for _, who := range []string{"t-none", "t-dept"} {
		id := testutil.User(who)
		if got := cityNames(listCities(t, env, id, "")); got != "广州" {
			t.Fatalf("%s reads %q", who, got)
		}
		for _, rt := range routes {
			want(t, env.Do(t, id, rt[0], rt[1], body), 403)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities WHERE name='广州' AND deleted_at IS NULL`); n != 1 {
		t.Fatal("a forbidden write changed the list")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 1 {
		t.Fatal("a forbidden create inserted a row")
	}
	// config:edit may write
	want(t, env.Do(t, testutil.User("t-full"), "POST", "/api/base-cities", map[string]any{"name": "深圳"}), 201)
	want(t, env.Do(t, testutil.User("t-full"), "PUT", path, map[string]any{"name": "广州", "is_active": false}), 200)
}

// The list is only a set of suggestions: the count follows the employees' free text (same city ignoring case
// and spacing), and renaming, deactivating or deleting an entry never touches an employee.
func TestBaseCityEmployeeCountAndIndependence(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	c := createCity(t, env, map[string]any{"name": "New York"})
	e1, e2, e3, e4 := env.Employee(t, "e1"), env.Employee(t, "e2"), env.Employee(t, "e3"), env.Employee(t, "e4")
	env.Exec(t, `UPDATE employees SET base_city = 'New York' WHERE id = $1`, e1)
	env.Exec(t, `UPDATE employees SET base_city = 'NEW YORK' WHERE id = $1`, e2)
	env.Exec(t, `UPDATE employees SET base_city = 'newyork', deleted_at = NOW() WHERE id = $1`, e3) // deleted: not counted
	env.Exec(t, `UPDATE employees SET base_city = 'York' WHERE id = $1`, e4)
	if got := listCities(t, env, testutil.Admin, "")[0]["employee_count"]; got != float64(2) {
		t.Fatalf("employee_count = %v, want 2", got)
	}

	path := "/api/base-cities/" + itoa(idOf(c))
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "NYC", "is_active": false}), 200)
	want(t, env.Do(t, testutil.Admin, "DELETE", path, nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE (id=$1 AND base_city='New York') OR (id=$2 AND base_city='NEW YORK')`, e1, e2); n != 2 {
		t.Fatal("changing the list changed an employee's Base地")
	}
}
