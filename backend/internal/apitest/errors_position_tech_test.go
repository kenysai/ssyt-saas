//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// importRows decodes the rows of an import result.
func importRows(t *testing.T, r *testutil.Resp) []map[string]any {
	t.Helper()
	want(t, r, 200)
	var res struct {
		Rows []map[string]any `json:"rows"`
	}
	r.Decode(t, &res)
	return res.Rows
}

// wantRowError checks one row of an import result: an error with this code (and message).
func wantRowError(t *testing.T, row map[string]any, code, message string) {
	t.Helper()
	if row["action"] != "error" || row["error_code"] != code || row["error"] != message {
		t.Fatalf("row %v: want error %s %q", row, code, message)
	}
}

func TestPositionConfigErrorCodes(t *testing.T) {
	env := testutil.New(t)
	// config tables are not reset between tests: unique names, cleaned up
	sfx := time.Now().Format("150405.000000")
	taken, used := "test-taken-"+sfx, "test-used-"+sfx
	t.Cleanup(func() { env.Exec(t, `DELETE FROM position_configs WHERE name LIKE $1`, "test-%"+sfx) })
	takenID := idOf(func() map[string]any {
		r := env.Do(t, testutil.Admin, "POST", "/api/position-configs", map[string]any{"name": taken})
		want(t, r, 201)
		return r.Map(t)
	}())
	r := env.Do(t, testutil.Admin, "POST", "/api/position-configs", map[string]any{"name": used})
	want(t, r, 201)
	usedID := idOf(r.Map(t))
	env.Exec(t, `UPDATE employees SET position = $1 WHERE id = $2`, used, env.Employee(t, "在职"))

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "POST", path: "/api/position-configs", body: map[string]any{"name": "x"}, status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/position-configs", body: map[string]any{"name": "x"}, status: 403, code: "FORBIDDEN"},
		{name: "name missing", method: "POST", path: "/api/position-configs", body: map[string]any{"category": "tech"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "name taken", method: "POST", path: "/api/position-configs", body: map[string]any{"name": taken}, status: 409, code: "POSITION_NAME_TAKEN"},
		{name: "rename onto another", method: "PUT", path: "/api/position-configs/" + itoa(usedID), body: map[string]any{"name": taken}, status: 409, code: "POSITION_NAME_TAKEN"},
		{name: "id not a number", method: "GET", path: "/api/position-configs/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "get unknown", method: "GET", path: "/api/position-configs/999999", status: 404, code: "POSITION_NOT_FOUND"},
		{name: "update unknown", method: "PUT", path: "/api/position-configs/999999", body: map[string]any{"name": "x"}, status: 404, code: "POSITION_NOT_FOUND"},
		{name: "delete unknown", method: "DELETE", path: "/api/position-configs/999999", status: 404, code: "POSITION_NOT_FOUND"},
		{name: "delete in use", method: "DELETE", path: "/api/position-configs/" + itoa(usedID), status: 409, code: "POSITION_IN_USE"},
		{name: "reorder without items", method: "PUT", path: "/api/position-configs/reorder", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "items"}},
		{name: "reorder empty", method: "PUT", path: "/api/position-configs/reorder", body: map[string]any{"items": []any{}}, status: 400, code: "REORDER_NO_ITEMS"},
		{name: "reorder unknown", method: "PUT", path: "/api/position-configs/reorder",
			body:   map[string]any{"items": []any{map[string]any{"id": takenID, "sort_order": 1}, map[string]any{"id": 999999, "sort_order": 2}}},
			status: 404, code: "POSITION_NOT_FOUND"},
		{name: "import empty", method: "POST", path: "/api/position-configs/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM position_configs WHERE id = $1 AND deleted_at IS NULL AND name = $2`, usedID, used); n != 1 {
		t.Error("a refused request changed or deleted the position in use")
	}
	if n := env.QueryInt(t, `SELECT sort_order FROM position_configs WHERE id = $1`, takenID); n == 1 {
		t.Error("a refused reorder changed the order")
	}

	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/position-configs/import",
		map[string]any{"rows": []any{map[string]any{"name": ""}, map[string]any{"name": "test-new-" + sfx}}}))
	wantRowError(t, rows[0], "POSITION_NAME_REQUIRED", "职位名称不能为空")
	if rows[1]["action"] != "created" || rows[1]["error_code"] != nil {
		t.Errorf("a good row: %v", rows[1])
	}
}

func TestTechStackConfigErrorCodes(t *testing.T) {
	env := testutil.New(t)
	sfx := time.Now().Format("150405.000000")
	taken, other := "test-taken-"+sfx, "test-other-"+sfx
	t.Cleanup(func() { env.Exec(t, `DELETE FROM tech_stack_configs WHERE name LIKE $1`, "test-%"+sfx) })
	want(t, env.Do(t, testutil.Admin, "POST", "/api/tech-stack-configs", map[string]any{"name": taken}), 201)
	r := env.Do(t, testutil.Admin, "POST", "/api/tech-stack-configs", map[string]any{"name": other})
	want(t, r, 201)
	otherID := idOf(r.Map(t))

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/tech-stack-configs", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/tech-stack-configs", body: map[string]any{"name": "x"}, status: 403, code: "FORBIDDEN"},
		{name: "name missing", method: "POST", path: "/api/tech-stack-configs", body: map[string]any{"sort_order": 1},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "name"}},
		{name: "sort order as text", method: "POST", path: "/api/tech-stack-configs", body: map[string]any{"name": "x", "sort_order": "one"},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "sort_order"}},
		{name: "name taken", method: "POST", path: "/api/tech-stack-configs", body: map[string]any{"name": taken}, status: 409, code: "TECH_STACK_NAME_TAKEN"},
		{name: "rename onto another", method: "PUT", path: "/api/tech-stack-configs/" + itoa(otherID), body: map[string]any{"name": taken}, status: 409, code: "TECH_STACK_NAME_TAKEN"},
		{name: "id not a number", method: "PUT", path: "/api/tech-stack-configs/abc", body: map[string]any{"name": "x"}, status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "update unknown", method: "PUT", path: "/api/tech-stack-configs/999999", body: map[string]any{"name": "x"}, status: 404, code: "TECH_STACK_NOT_FOUND"},
		{name: "delete unknown", method: "DELETE", path: "/api/tech-stack-configs/999999", status: 404, code: "TECH_STACK_NOT_FOUND"},
		{name: "reorder without items", method: "PUT", path: "/api/tech-stack-configs/reorder", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "items"}},
		{name: "import empty", method: "POST", path: "/api/tech-stack-configs/import", body: map[string]any{"rows": []any{}}, status: 400, code: "IMPORT_NO_ROWS"},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM tech_stack_configs WHERE id = $1 AND name = $2 AND deleted_at IS NULL`, otherID, other); n != 1 {
		t.Error("a refused request changed the tech stack")
	}

	rows := importRows(t, env.Do(t, testutil.Admin, "POST", "/api/tech-stack-configs/import",
		map[string]any{"rows": []any{map[string]any{"name": ""}, map[string]any{"name": "test-new-" + sfx}}}))
	wantRowError(t, rows[0], "TECH_STACK_NAME_REQUIRED", "技术栈名称不能为空")
	if rows[1]["action"] != "created" || rows[1]["error_code"] != nil {
		t.Errorf("a good row: %v", rows[1])
	}
}

// An import row that fails inside the database says only that it failed, with IMPORT_ROW_FAILED, never the error.
func TestConfigImportRowInternalErrorDoesNotLeak(t *testing.T) {
	env := testutil.New(t)
	sfx := time.Now().Format("150405.000000")
	const secret = "secret-row-detail-5512"
	for _, c := range []struct{ table, path string }{
		{"position_configs", "/api/position-configs/import"},
		{"tech_stack_configs", "/api/tech-stack-configs/import"},
	} {
		t.Run(c.table, func(t *testing.T) {
			failNextWrite(t, env, c.table, secret)
			r := env.Do(t, testutil.Admin, "POST", c.path, map[string]any{"rows": []any{map[string]any{"name": "test-row-" + sfx}}})
			rows := importRows(t, r)
			wantRowError(t, rows[0], "IMPORT_ROW_FAILED", "该行导入失败")
			noLeak(t, r, secret, "ERROR:", "SQLSTATE", "failed to")
		})
	}
}

// A database failure on a plain write is a 500 INTERNAL_ERROR that says nothing of it.
func TestConfigInternalErrorsDoNotLeak(t *testing.T) {
	env := testutil.New(t)
	sfx := time.Now().Format("150405.000000")
	const secret = "secret-config-detail-9911"
	for _, c := range []struct{ table, path string }{
		{"position_configs", "/api/position-configs"},
		{"tech_stack_configs", "/api/tech-stack-configs"},
	} {
		t.Run(c.table, func(t *testing.T) {
			failNextWrite(t, env, c.table, secret)
			r := env.Do(t, testutil.Admin, "POST", c.path, map[string]any{"name": "test-x-" + sfx})
			wantCoded(t, r, 500, "INTERNAL_ERROR", nil)
			noLeak(t, r, secret, "ERROR:", "SQLSTATE", "failed to")
		})
	}
}
