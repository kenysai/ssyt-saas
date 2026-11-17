//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// the place a test's own dictionary rows use, cleaned up again: districts are seeded by a migration and survive
// reset.sql, so a test that adds one must take it away.
func tempDistricts(t *testing.T, env *testutil.Env) {
	t.Helper()
	t.Cleanup(func() { env.Exec(t, `DELETE FROM districts WHERE code LIKE '33900%'`) })
}

func districtList(t *testing.T, env *testutil.Env, id testutil.Identity) []map[string]any {
	t.Helper()
	r := env.Do(t, id, "GET", "/api/districts", nil)
	want(t, r, 200)
	var items []map[string]any
	r.Decode(t, &items)
	return items
}

// The dictionary is reference data a form caches: the whole tree in one flat array, by code, live and in-use rows
// only, and any signed-in user may read it (the Base地 of an employee is not in it).
func TestDistrictsListIsTheWholeDictionary(t *testing.T) {
	env := testutil.New(t)
	tempDistricts(t, env)
	env.Exec(t, `INSERT INTO districts (code, name, level, parent_code, is_active) VALUES ('339001', '测试城一', 2, '330000', FALSE)`)
	env.Exec(t, `INSERT INTO districts (code, name, level, parent_code, deleted_at) VALUES ('339002', '测试城二', 2, '330000', NOW())`)

	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/districts", nil), 401)
	// any signed-in user: it is the picker of the employee, candidate, vacancy and workplace forms alike
	r := env.Do(t, testutil.User("t-none"), "GET", "/api/districts", nil)
	want(t, r, 200)
	// a province carries an explicit null (the frontend builds the tree from it)
	if !strings.Contains(string(r.Body), `"parent_code":null`) {
		t.Errorf("a province must carry parent_code null: %s", r)
	}

	items := districtList(t, env, testutil.Admin)
	if got, wantN := len(items), env.QueryInt(t, `SELECT count(*) FROM districts WHERE deleted_at IS NULL AND is_active`); got != wantN {
		t.Fatalf("%d rows, want the %d live in-use ones", got, wantN)
	}
	byCode := map[string]map[string]any{}
	provinces := 0
	for _, it := range items {
		byCode[it["code"].(string)] = it
		if it["level"].(float64) == 1 {
			provinces++
			if it["parent_code"] != nil {
				t.Errorf("province %v carries a parent: %v", it["code"], it["parent_code"])
			}
		}
	}
	// sorted by code: that is the order the frontend relies on to build the tree
	for i := 1; i < len(items); i++ {
		if items[i-1]["code"].(string) >= items[i]["code"].(string) {
			t.Fatalf("not sorted by code: %v before %v", items[i-1]["code"], items[i]["code"])
		}
	}
	// every city hangs under a province of the same list, and its code names it (the first two digits)
	cities := 0
	for _, it := range items {
		if it["level"].(float64) != 2 {
			continue
		}
		cities++
		parent, ok := it["parent_code"].(string)
		if !ok {
			t.Fatalf("city %v has no province", it["code"])
		}
		p := byCode[parent]
		if p == nil || p["level"].(float64) != 1 {
			t.Fatalf("city %v hangs under %v, which is not a province", it["code"], parent)
		}
		if !strings.HasPrefix(it["code"].(string), parent[:2]) {
			t.Errorf("city %v does not sit in province %v", it["code"], parent)
		}
	}
	if provinces != 34 || cities < 300 {
		t.Errorf("the tree has %d provinces and %d cities, want 34 and at least 300", provinces, cities)
	}
	if hz := byCode["330100"]; hz == nil || hz["name"] != "杭州" || hz["parent_code"] != "330000" {
		t.Errorf("杭州: %v", hz)
	}
	if zj := byCode["330000"]; zj == nil || zj["name"] != "浙江" || zj["level"].(float64) != 1 {
		t.Errorf("浙江: %v", zj)
	}
	// what a form must not offer is what a write refuses: neither an entry switched off nor a deleted one
	if byCode["339001"] != nil || byCode["339002"] != nil {
		t.Error("an entry that is switched off or deleted was offered")
	}
}

// The Base地 of an employee is either a dictionary city or the "other" text, never both, and a code must name a
// live row of the dictionary. What is stored is the code: the name it is shown by is read from the dictionary.
func TestEmployeeDistrictCodeCreateAndUpdate(t *testing.T) {
	env := testutil.New(t)
	tempDistricts(t, env)
	env.Exec(t, `INSERT INTO districts (code, name, level, parent_code, deleted_at) VALUES ('339003', '测试城三', 2, '330000', NOW())`)

	stored := func(id int) (string, string) {
		t.Helper()
		var code, city *string
		if err := env.Pool.QueryRow(t.Context(), `SELECT district_code, base_city FROM employees WHERE id = $1`, id).Scan(&code, &city); err != nil {
			t.Fatal(err)
		}
		return str(code), str(city)
	}

	// a city: the display name is "省 / 市", and the text channel is empty
	e := createEmp(t, env, map[string]any{"name": "甲", "district_code": "330100"})
	if e["district_code"] != "330100" || e["district_name"] != "浙江 / 杭州" || e["base_city"] != nil {
		t.Fatalf("created %v", e)
	}
	// the English name is the same 省 / 市 with the English names of the two rows
	if e["district_name_en"] != "Zhejiang / Hangzhou" {
		t.Fatalf("created %v", e)
	}
	if code, city := stored(idOf(e)); code != "330100" || city != "<nil>" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// a part whose English column is empty keeps its Chinese name inside the English name (阿坝藏族羌族自治州 is one)
	ab := createEmp(t, env, map[string]any{"name": "己", "district_code": "513200"})
	if ab["district_name"] != "四川 / 阿坝藏族羌族自治州" || ab["district_name_en"] != "Sichuan / 阿坝藏族羌族自治州" {
		t.Fatalf("created %v", ab)
	}
	// a province on its own (香港 has no city level): the name is the province
	hk := createEmp(t, env, map[string]any{"name": "乙", "district_code": "810000"})
	if hk["district_name"] != "香港" || hk["district_code"] != "810000" || hk["district_name_en"] != "Hong Kong" {
		t.Fatalf("created %v", hk)
	}
	// the "other" channel
	other := createEmp(t, env, map[string]any{"name": "丙", "base_city": "  太平洋某岛 "})
	if other["base_city"] != "太平洋某岛" || other["district_code"] != nil || other["district_name"] != nil {
		t.Fatalf("created %v", other)
	}
	// no code: the English name is there and empty (a screen falls back to the text above, not to a missing field)
	if other["district_name_en"] != "" {
		t.Fatalf("created %v", other)
	}
	if code, city := stored(idOf(other)); code != "<nil>" || city != "太平洋某岛" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// neither
	none := createEmp(t, env, map[string]any{"name": "丁"})
	if none["district_code"] != nil || none["base_city"] != nil {
		t.Fatalf("created %v", none)
	}

	// both channels at once is refused, and writes nothing
	before := env.QueryInt(t, `SELECT count(*) FROM employees`)
	for _, c := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"a code and a text", map[string]any{"name": "x", "district_code": "330100", "base_city": "杭州"}, "EMPLOYEE_CITY_CONFLICT"},
		{"an unknown code", map[string]any{"name": "x", "district_code": "999999"}, "EMPLOYEE_DISTRICT_UNKNOWN"},
		{"a code too short", map[string]any{"name": "x", "district_code": "3301"}, "EMPLOYEE_DISTRICT_UNKNOWN"},
		{"a code that is not a code", map[string]any{"name": "x", "district_code": "hangzhou"}, "EMPLOYEE_DISTRICT_UNKNOWN"},
		{"a deleted entry", map[string]any{"name": "x", "district_code": "339003"}, "EMPLOYEE_DISTRICT_UNKNOWN"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantCoded(t, env.Do(t, testutil.Admin, "POST", "/api/employees", c.body), 400, c.code, nil)
		})
	}
	if after := env.QueryInt(t, `SELECT count(*) FROM employees`); after != before {
		t.Fatalf("a refused create wrote %d employees", after-before)
	}

	// updating to a code clears the text, and the other way round
	id := idOf(other)
	r := putEmp(t, env, id, map[string]any{"district_code": "330200"})
	want(t, r, 200)
	if m := r.Map(t); m["district_code"] != "330200" || m["district_name"] != "浙江 / 宁波" || m["base_city"] != nil {
		t.Fatalf("update answer %v", m)
	}
	if code, city := stored(id); code != "330200" || city != "<nil>" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// the trail records the Base地 by display name, so a code and a text read as one field
	if n := env.QueryInt(t, `SELECT count(*) FROM employee_audit_logs WHERE employee_id=$1 AND field_name='base_city' AND old_value='太平洋某岛' AND new_value='浙江 / 宁波'`, id); n != 1 {
		t.Error("the Base地 change is not in the trail")
	}
	r = putEmp(t, env, id, map[string]any{"base_city": "拉萨"})
	want(t, r, 200)
	if m := r.Map(t); m["base_city"] != "拉萨" || m["district_code"] != nil || m["district_name"] != nil {
		t.Fatalf("update answer %v", m)
	}
	if code, city := stored(id); code != "<nil>" || city != "拉萨" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// an empty code is "none": both channels clear
	r = putEmp(t, env, id, map[string]any{"district_code": ""})
	want(t, r, 200)
	if code, city := stored(id); code != "<nil>" || city != "<nil>" {
		t.Fatalf("not cleared: district_code=%q base_city=%q", code, city)
	}
	// a code going in over a text, and a refused change leaving everything alone
	pair := func() string {
		t.Helper()
		var s string
		if err := env.Pool.QueryRow(t.Context(), `SELECT COALESCE(district_code, '-') || '|' || COALESCE(base_city, '-') FROM employees WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	env.Exec(t, `UPDATE employees SET district_code = NULL, base_city = '拉萨' WHERE id = $1`, id)
	left := pair()
	for name, body := range map[string]map[string]any{
		"both channels":   {"district_code": "330100", "base_city": "杭州"},
		"an unknown code": {"district_code": "999999"},
	} {
		t.Run("update "+name, func(t *testing.T) {
			want(t, putEmp(t, env, id, body), 400)
			if got := pair(); got != left {
				t.Fatalf("a refused update changed the Base地 from %q to %q", left, got)
			}
		})
	}
	// a city survives in the answer of a single read too
	r = putEmp(t, env, id, map[string]any{"district_code": "330100"})
	want(t, r, 200)
	got := env.Do(t, testutil.Admin, "GET", "/api/employees/"+itoa(id), nil)
	want(t, got, 200)
	if m := got.Map(t); m["district_code"] != "330100" || m["district_name"] != "浙江 / 杭州" {
		t.Fatalf("GET = %v", m)
	}
}

// A province code answers for every city under it -- the reason the code is stored -- and a city code for itself.
// The text filter keeps matching texts only, so the two channels never answer for each other.
func TestEmployeeListFilterByDistrictCode(t *testing.T) {
	env := testutil.New(t)
	createEmp(t, env, map[string]any{"name": "a-hz", "district_code": "330100"})
	createEmp(t, env, map[string]any{"name": "b-nb", "district_code": "330200"})
	createEmp(t, env, map[string]any{"name": "c-nj", "district_code": "320100"})
	createEmp(t, env, map[string]any{"name": "d-bj", "base_city": "北京"})
	env.Employee(t, "e-none")

	get := func(q string) string {
		t.Helper()
		got := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?page_size=100&"+q, nil)))
		return strings.Join(got, ",")
	}

	cases := map[string]string{
		"district_code=330000":                                   "a-hz,b-nb", // the province finds every city under it
		"district_code=330100":                                   "a-hz",      // a city finds itself
		"district_code=320000":                                   "c-nj",
		"district_code=810000":                                   "",                           // a province nobody sits in
		"district_code=999999":                                   "",                           // a code that is not in the dictionary
		"district_code=":                                         "a-hz,b-nb,c-nj,d-bj,e-none", // empty = no filter
		"base_city=" + "%E5%8C%97%E4%BA%AC":                      "d-bj",                       // the text channel still matches texts
		"district_code=330100&base_city=" + "%E5%8C%97%E4%BA%AC": "",                           // the two channels are exclusive: nobody has both
		"no_base_city=true":                                      "e-none",
		"no_base_city=true&district_code=330000":                 "e-none", // the flag wins over a code, as it does over a text
	}
	for q, exp := range cases {
		if got := get(q); got != exp {
			t.Errorf("?%s: got %q, want %q", q, got, exp)
		}
	}
	// the list carries the display name of the code
	for _, it := range listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?district_code=330100", nil)).Items {
		if it["district_name"] != "浙江 / 杭州" {
			t.Errorf("district_name = %v, want 浙江 / 杭州", it["district_name"])
		}
	}
	// a picker carries it as well
	opts := optionList(t, env.Do(t, testutil.Admin, "GET", "/api/employees/options?name=a-hz", nil))
	if len(opts) != 1 || opts[0]["district_code"] != "330100" || opts[0]["district_name"] != "浙江 / 杭州" {
		t.Errorf("option: %v", opts)
	}
}
