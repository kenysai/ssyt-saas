//go:build integration

package apitest

import (
	"strconv"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestAssetErrorCodes(t *testing.T) {
	env := testutil.New(t)
	newAsset := func(name, no, serial string) int {
		return env.QueryInt(t, `INSERT INTO assets (name, asset_type, asset_no, serial_number) VALUES ($1, 'laptop', $2, $3) RETURNING id`, name, no, serial)
	}
	inStock := newAsset("在库", "A-001", "SN-001")
	retired := newAsset("已报废", "A-002", "SN-002")
	env.Exec(t, `UPDATE assets SET status = 'retired' WHERE id = $1`, retired)
	emp := env.Employee(t, "领用人")
	path := "/api/assets/" + itoa(inStock)
	asset := func(change func(m map[string]any)) map[string]any {
		m := map[string]any{"name": "新电脑", "asset_type": "laptop"}
		if change != nil {
			change(m)
		}
		return m
	}
	fingerprint := func() int {
		return env.QueryInt(t, `SELECT (SELECT count(*) FROM assets) * 1000 + (SELECT count(*) FROM asset_lifecycle_events) * 10 +
			(SELECT count(*) FROM asset_categories)`)
	}
	before := fingerprint()

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/assets", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/assets", body: asset(nil), status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: "/api/assets", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "no name", method: "POST", path: "/api/assets", body: asset(func(m map[string]any) { delete(m, "name") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "no type", method: "POST", path: "/api/assets", body: asset(func(m map[string]any) { delete(m, "asset_type") }),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "asset_type"}},
		{name: "asset number taken", method: "POST", path: "/api/assets", body: asset(func(m map[string]any) { m["asset_no"] = "A-001" }),
			status: 409, code: "ASSET_NO_TAKEN"},
		{name: "serial number taken", method: "POST", path: "/api/assets", body: asset(func(m map[string]any) { m["serial_number"] = "SN-001" }),
			status: 409, code: "ASSET_SERIAL_TAKEN"},
		{name: "renumber onto another", method: "PUT", path: "/api/assets/" + itoa(retired), body: asset(func(m map[string]any) { m["asset_no"] = "A-001" }),
			status: 409, code: "ASSET_NO_TAKEN"},
		{name: "id", method: "GET", path: "/api/assets/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown", method: "GET", path: "/api/assets/999999", status: 404, code: "ASSET_NOT_FOUND"},
		{name: "update unknown", method: "PUT", path: "/api/assets/999999", body: asset(nil), status: 404, code: "ASSET_NOT_FOUND"},
		{name: "update unknown without a name", method: "PUT", path: "/api/assets/999999", body: map[string]any{}, status: 404, code: "ASSET_NOT_FOUND"},
		{name: "delete unknown", method: "DELETE", path: "/api/assets/999999", status: 404, code: "ASSET_NOT_FOUND"},

		// actions
		{name: "assign without employee", method: "POST", path: path + "/assign", body: map[string]any{"note": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "employee_id"}},
		{name: "assign unknown", method: "POST", path: "/api/assets/999999/assign", body: map[string]any{"employee_id": emp}, status: 404, code: "ASSET_NOT_FOUND"},
		{name: "assign a retired one", method: "POST", path: "/api/assets/" + itoa(retired) + "/assign", body: map[string]any{"employee_id": emp},
			status: 400, code: "ASSET_INVALID_TRANSITION", details: map[string]any{"action": "assign", "status": "retired"}},
		{name: "return one in stock", method: "POST", path: path + "/unassign", status: 400, code: "ASSET_INVALID_TRANSITION"},
		{name: "repair end of one in stock", method: "POST", path: path + "/repair-end", body: map[string]any{"note": "x"}, status: 400, code: "ASSET_INVALID_TRANSITION"},
		{name: "action body not JSON", method: "POST", path: path + "/repair-start", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "action note as a number", method: "POST", path: path + "/outbound", body: map[string]any{"note": 5},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "note"}},
		{name: "action id", method: "POST", path: "/api/assets/abc/outbound", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},

		// snapshot
		{name: "snapshot without date", method: "GET", path: "/api/assets/snapshot", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "date"}},
		{name: "snapshot date", method: "GET", path: "/api/assets/snapshot?date=today", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "date"}},

		// categories
		{name: "category without name", method: "POST", path: "/api/assets/categories", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "category id", method: "PUT", path: "/api/assets/categories/abc", body: map[string]any{"name": "x"}, status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "cid"}},
		{name: "update unknown category", method: "PUT", path: "/api/assets/categories/999999", body: map[string]any{"name": "x"}, status: 404, code: "ASSET_CATEGORY_NOT_FOUND"},
		{name: "category import without rows", method: "POST", path: "/api/assets/categories/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},
		{name: "category import not JSON", method: "POST", path: "/api/assets/categories/import", body: "[", status: 400, code: "REQUEST_BODY_INVALID"},
	})

	if after := fingerprint(); after != before {
		t.Errorf("refused requests changed assets, their events or categories: %d, want %d", after, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM assets WHERE status = 'in_stock' AND id = $1 AND deleted_at IS NULL`, inStock); n != 1 {
		t.Error("a refused action changed the asset")
	}

	// an action without a body is still allowed (the note is optional)
	want(t, env.Do(t, testutil.Admin, "POST", path+"/repair-start", nil), 200)
}

func TestAssetCategoryImportRowErrorCodes(t *testing.T) {
	env := testutil.New(t)
	fresh := "测试新分类-" + strconv.FormatInt(time.Now().UnixNano(), 36) // categories are not emptied between tests
	r := env.Do(t, testutil.Admin, "POST", "/api/assets/categories/import", map[string]any{"rows": []map[string]any{{"name": ""}, {"name": fresh}}})
	want(t, r, 200)
	rows := r.Map(t)["rows"].([]any)
	wantRow(t, rows[0], "ASSET_CATEGORY_NAME_REQUIRED", "分类名称不能为空", nil)
	if a := rows[1].(map[string]any)["action"]; a != "created" {
		t.Fatalf("second row: %v", rows[1])
	}
}

// Internal errors (here: the database refuses the write) are a 500 INTERNAL_ERROR that says nothing of them; before,
// the asset handlers sent the database's own text.
func TestAssetInternalErrorsDoNotLeak(t *testing.T) {
	env := testutil.New(t)
	const secret = "secret-internal-detail-9034"
	id := env.QueryInt(t, `INSERT INTO assets (name, asset_type) VALUES ('电脑', 'laptop') RETURNING id`)
	failNextWrite(t, env, "assets", secret)
	failNextWrite(t, env, "asset_categories", secret)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/assets", map[string]any{"name": "X", "asset_type": "laptop"}},
		{"PUT", "/api/assets/" + itoa(id), map[string]any{"name": "X", "asset_type": "laptop"}},
		{"POST", "/api/assets/" + itoa(id) + "/assign", map[string]any{"employee_id": env.Employee(t, "E")}},
		{"POST", "/api/assets/categories", map[string]any{"name": "X"}},
	} {
		r := env.Do(t, testutil.Admin, c.method, c.path, c.body)
		wantErr(t, r, 500, "INTERNAL_ERROR")
		noLeak(t, r, secret, "SQLSTATE")
	}
	r := env.Do(t, testutil.Admin, "POST", "/api/assets/categories/import", map[string]any{"rows": []map[string]any{{"name": "X"}}})
	want(t, r, 200)
	noLeak(t, r, secret, "SQLSTATE")
	wantRow(t, r.Map(t)["rows"].([]any)[0], "IMPORT_ROW_FAILED", "该行导入失败", nil)
}
