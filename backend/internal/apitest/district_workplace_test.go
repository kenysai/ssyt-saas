//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A workplace's 地 is a dictionary code next to the detailed address it already had. Unlike an employee's or a
// candidate's, the code may name a province on its own (北京, 香港) or the city under it, and there is only the one
// channel -- no text to be exclusive with. A code that names no live row is refused.
func TestWorkplaceDistrictCodeSaveAndShow(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	tempDistricts(t, env)
	env.Exec(t, `INSERT INTO districts (code, name, level, parent_code, deleted_at) VALUES ('339007', '测试城七', 2, '330000', NOW())`)

	stored := func(id int) (string, string) {
		t.Helper()
		var code, address *string
		if err := env.Pool.QueryRow(t.Context(), `SELECT district_code, address FROM workplaces WHERE id = $1`, id).Scan(&code, &address); err != nil {
			t.Fatal(err)
		}
		return str(code), str(address)
	}

	// a city, with the detailed address kept
	r := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{
		"company_id": cid, "name": "杭州办公室", "district_code": "330100", "address": "西湖区某路 1 号",
	})
	want(t, r, 201)
	w := r.Map(t)
	id := idOf(w)
	if w["district_code"] != "330100" || w["district_name"] != "浙江 / 杭州" || w["address"] != "西湖区某路 1 号" {
		t.Fatalf("created %v", w)
	}
	if code, address := stored(id); code != "330100" || address != "西湖区某路 1 号" {
		t.Fatalf("stored district_code=%q address=%q", code, address)
	}
	// a province on its own is an answer of its own (香港 has no city level)
	hk := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{"company_id": cid, "name": "香港点", "district_code": "810000"})
	want(t, hk, 201)
	if wm := hk.Map(t); wm["district_code"] != "810000" || wm["district_name"] != "香港" {
		t.Fatalf("created %v", wm)
	}
	// no code at all: nothing shown, as before (the English name is there and empty)
	plain := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{"company_id": cid, "name": "无地职场"})
	want(t, plain, 201)
	if pm := plain.Map(t); pm["district_code"] != nil || pm["district_name"] != nil || pm["district_name_en"] != "" {
		t.Fatalf("created %v", pm)
	}

	// a code that names no live row of the dictionary is refused
	for name, code := range map[string]string{
		"unknown":   "999999",
		"too short": "3301",
		"deleted":   "339007",
		"not a code": "hangzhou",
	} {
		t.Run(name, func(t *testing.T) {
			wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces",
				map[string]any{"company_id": cid, "name": "bad " + name, "district_code": code}), 400, "WORKPLACE_DISTRICT_UNKNOWN")
		})
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces WHERE name LIKE 'bad %'`); n != 0 {
		t.Fatalf("a refused create wrote %d workplaces", n)
	}

	// the code can be changed, cleared (an empty code), and left alone (not sent)
	put := func(body map[string]any) *testutil.Resp {
		t.Helper()
		b := map[string]any{"name": "杭州办公室", "is_active": true}
		for k, v := range body {
			b[k] = v
		}
		return env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), b)
	}
	want(t, put(map[string]any{"district_code": "330200"}), 200)
	if code, _ := stored(id); code != "330200" {
		t.Fatalf("district_code = %q, want 330200", code)
	}
	r = put(map[string]any{"district_code": ""})
	want(t, r, 200)
	if m := r.Map(t); m["district_code"] != nil || m["district_name"] != nil {
		t.Fatalf("a blank code must clear it: %v", m)
	}
	if code, _ := stored(id); code != "<nil>" {
		t.Fatalf("district_code = %q, want none", code)
	}
	want(t, put(map[string]any{"district_code": "330100"}), 200)
	// an update that does not mention it keeps the code
	r = put(map[string]any{"name": "杭州办公室（改）"})
	want(t, r, 200)
	if m := r.Map(t); m["district_code"] != "330100" || m["district_name"] != "浙江 / 杭州" {
		t.Fatalf("an update that does not mention the code must keep it: %v", m)
	}
	// ... and a refused code on an update changes nothing
	wantErr(t, put(map[string]any{"district_code": "999999"}), 400, "WORKPLACE_DISTRICT_UNKNOWN")
	if code, _ := stored(id); code != "330100" {
		t.Fatalf("a refused update changed the code to %q", code)
	}

	// the list carries the display name too
	found := false
	for _, it := range listWorkplaces(t, env, testutil.Admin, "") {
		if idOf(it) == id {
			found = true
			if it["district_name"] != "浙江 / 杭州" {
				t.Errorf("list district_name = %v, want 浙江 / 杭州", it["district_name"])
			}
			if it["district_name_en"] != "Zhejiang / Hangzhou" {
				t.Errorf("list district_name_en = %v, want Zhejiang / Hangzhou", it["district_name_en"])
			}
		}
	}
	if !found {
		t.Fatal("the workplace is not in the list")
	}
}
