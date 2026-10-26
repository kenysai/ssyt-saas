//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestAdminImportErrorCodes(t *testing.T) {
	env := testutil.New(t)
	root, _, _ := env.DeptTree(t)
	before := env.QueryInt(t, `SELECT count(*) FROM departments`)
	imp := func(data any, overwrite bool) map[string]any {
		return map[string]any{"data": data, "overwrite": overwrite}
	}

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "POST", path: "/api/admin/import", body: imp(map[string]any{}, false), status: 401, code: "UNAUTHORIZED"},
		{name: "not an admin", id: testutil.User("t-full"), method: "POST", path: "/api/admin/import", body: imp(map[string]any{}, false), status: 403, code: "FORBIDDEN"},
		{name: "no data", method: "POST", path: "/api/admin/import", body: map[string]any{"overwrite": false},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "data"}},
		{name: "data of the wrong shape", method: "POST", path: "/api/admin/import", body: map[string]any{"data": []int{1}},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "data"}},
		{name: "unknown tables", method: "POST", path: "/api/admin/import",
			body:   imp(map[string]any{"users": []any{map[string]any{"id": "x"}}, "secrets": []any{map[string]any{"id": 1}}}, false),
			status: 400, code: "ADMIN_IMPORT_UNKNOWN_TABLES", details: map[string]any{"tables": "secrets, users"}},
		{name: "empty row", method: "POST", path: "/api/admin/import", body: imp(map[string]any{"departments": []any{map[string]any{}}}, false),
			status: 400, code: "ADMIN_IMPORT_EMPTY_ROW", details: map[string]any{"table": "departments"}},
		{name: "unknown column", method: "POST", path: "/api/admin/import",
			body:   imp(map[string]any{"departments": []any{map[string]any{"id": 900001, "nope": 1}}}, false),
			status: 400, code: "ADMIN_IMPORT_UNKNOWN_COLUMN", details: map[string]any{"table": "departments", "column": "nope"}},
		{name: "overwrite would break foreign keys", method: "POST", path: "/api/admin/import",
			body:   imp(map[string]any{"departments": []any{map[string]any{"id": 900001, "name": "x"}}}, true),
			status: 400, code: "ADMIN_IMPORT_FK_BREAK"},
		{name: "invalid import mode", method: "POST", path: "/api/admin/import",
			body:   map[string]any{"data": map[string]any{}, "mode": "bad_mode"},
			status: 400, code: "ADMIN_IMPORT_INVALID_MODE", details: map[string]any{"mode": "bad_mode"}},
		{name: "unknown export domain", method: "GET", path: "/api/admin/export?domains=unknown_domain",
			status: 400, code: "ADMIN_EXPORT_UNKNOWN_DOMAIN", details: map[string]any{"domains": "unknown_domain"}},
	})

	if n := env.QueryInt(t, `SELECT count(*) FROM departments`); n != before {
		t.Errorf("a refused import changed departments: %d, want %d", n, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM departments WHERE id = $1`, root); n != 1 {
		t.Error("a refused overwrite removed a department")
	}
}

// An import the database refuses (here a value of the wrong type) is a 500 that says nothing of the SQL, and is rolled
// back as a whole.
func TestAdminImportInternalErrorDoesNotLeak(t *testing.T) {
	env := testutil.New(t)
	before := env.QueryInt(t, `SELECT count(*) FROM departments`)
	r := env.Do(t, testutil.Admin, "POST", "/api/admin/import", map[string]any{"data": map[string]any{
		"departments": []any{map[string]any{"id": 900002, "name": "ok"}, map[string]any{"id": "not-a-number", "name": "bad"}},
	}})
	wantCoded(t, r, 500, "INTERNAL_ERROR", nil)
	noLeak(t, r, "insert into", "invalid input syntax", "SQLSTATE", "Import failed", "not-a-number")
	if n := env.QueryInt(t, `SELECT count(*) FROM departments`); n != before {
		t.Errorf("a failed import left rows behind: %d, want %d", n, before)
	}
}

func TestAdminOverviewAndModularExportUpsert(t *testing.T) {
	env := testutil.New(t)

	// 1. Overview returns all 7 domains split into system_config and app_data
	ov := env.Do(t, testutil.Admin, "GET", "/api/admin/overview", nil)
	want(t, ov, 200)
	var ovData struct {
		Domains []struct {
			Code      string         `json:"code"`
			Category  string         `json:"category"`
			Tables    []string       `json:"tables"`
			TableRows map[string]int `json:"table_rows"`
		} `json:"domains"`
	}
	ov.Decode(t, &ovData)
	if len(ovData.Domains) != 7 {
		t.Fatalf("expected 7 domains, got %d", len(ovData.Domains))
	}

	// 2. Domain-scoped export returns only the requested domain's tables
	exp := env.Do(t, testutil.Admin, "GET", "/api/admin/export?domains=rbac_config", nil)
	want(t, exp, 200)
	var expTables map[string][]map[string]any
	exp.Decode(t, &expTables)
	if len(expTables) != 3 || len(expTables["roles"]) == 0 || len(expTables["permissions"]) == 0 {
		t.Fatalf("rbac_config export unexpected tables: %v", len(expTables))
	}
	if _, hasEmp := expTables["employees"]; hasEmp {
		t.Fatal("domain-scoped export leaked employees table")
	}

	// 3. Upsert mode updates existing records without requiring TRUNCATE (even when referenced by FKs)
	root, _, _ := env.DeptTree(t)
	up := env.Do(t, testutil.Admin, "POST", "/api/admin/import", map[string]any{
		"mode": "upsert",
		"data": map[string]any{
			"departments": []any{
				map[string]any{"id": root, "name": "Upserted Root Dept"},
			},
		},
	})
	want(t, up, 200)
	var name string
	if err := env.Pool.QueryRow(t.Context(), `SELECT name FROM departments WHERE id = $1`, root).Scan(&name); err != nil || name != "Upserted Root Dept" {
		t.Fatalf("expected department name to be updated via upsert, got %q (err=%v)", name, err)
	}
}
