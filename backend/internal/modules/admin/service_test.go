package admin

import (
	"errors"
	"strings"
	"testing"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

func TestBuildInsertRejectsUnknownColumn(t *testing.T) {
	allowed := map[string]int{"id": 0, "name": 255}
	row := map[string]any{"id": 1, "name) VALUES (1); DROP TABLE users; --": "x"}

	_, err := buildInsert("departments", row, allowed)
	if !errors.Is(err, ErrInvalidImport) {
		t.Fatalf("expected ErrInvalidImport, got %v", err)
	}
}

func TestBuildInsertQuotesIdentifiersAndBindsValues(t *testing.T) {
	allowed := map[string]int{"id": 0, "name": 255}
	row := map[string]any{"name": "R&D", "id": 7}

	stmt, err := buildInsert("departments", row, allowed)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `INSERT INTO "departments" ("id", "name") VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if stmt.SQL != want {
		t.Fatalf("SQL = %q, want %q", stmt.SQL, want)
	}
	if len(stmt.Args) != 2 || stmt.Args[0] != 7 || stmt.Args[1] != "R&D" {
		t.Fatalf("args = %v", stmt.Args)
	}
}

// A text longer than its column is refused before the database sees it, naming the table, the column and the limit;
// the limit counts characters (VARCHAR), not bytes.
func TestBuildInsertRejectsATextLongerThanItsColumn(t *testing.T) {
	allowed := map[string]int{"id": 0, "name": 3, "notes": 0}
	if _, err := buildInsert("departments", map[string]any{"id": 1, "name": "长长长", "notes": strings.Repeat("x", 5000)}, allowed); err != nil {
		t.Fatalf("a text at the limit (or in an unlimited column) was refused: %v", err)
	}
	_, err := buildInsert("departments", map[string]any{"id": 1, "name": "长长长长"}, allowed)
	if !errors.Is(err, ErrImportValueTooLong) || !errors.Is(err, ErrInvalidImport) {
		t.Fatalf("expected ErrImportValueTooLong, got %v", err)
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Message != "表 departments 的列 name 不能超过 3 个字符" {
		t.Fatalf("error = %#v", err)
	}
}

func TestBuildInsertRejectsEmptyRow(t *testing.T) {
	if _, err := buildInsert("departments", map[string]any{}, nil); !errors.Is(err, ErrInvalidImport) {
		t.Fatalf("expected ErrInvalidImport, got %v", err)
	}
}

func TestTablesToImport(t *testing.T) {
	data := map[string][]map[string]any{
		"employees":   {{"id": 1}},
		"departments": {{"id": 1}},
		"projects":    {},
	}
	tables, err := tablesToImport(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(tables, ",") != "departments,employees" {
		t.Fatalf("tables = %v, want dependency order without empty tables", tables)
	}

	if _, err := tablesToImport(map[string][]map[string]any{"users": {{"id": 1}}}); !errors.Is(err, ErrInvalidImport) {
		t.Fatalf("expected ErrInvalidImport for non-importable table, got %v", err)
	}
}

func TestCheckTruncateDependencies(t *testing.T) {
	refs := map[string][]string{
		"departments": {"departments", "employee_departments", "users"},
	}

	if err := checkTruncateDependencies([]string{"departments", "employee_departments", "users"}, refs); err != nil {
		t.Fatalf("all dependents included, unexpected error: %v", err)
	}

	err := checkTruncateDependencies([]string{"departments", "employee_departments"}, refs)
	if !errors.Is(err, ErrInvalidImport) {
		t.Fatalf("expected ErrInvalidImport, got %v", err)
	}
	if !errors.Is(err, ErrImportFKBreak) || !strings.Contains(err.Error(), "departments 被 users 引用") {
		t.Fatalf("error should name the missing dependent table, got %v", err)
	}
}

func TestBuildInsertWithModeUpsert(t *testing.T) {
	allowed := map[string]int{"id": 0, "name": 255, "category": 50}
	row := map[string]any{"id": 7, "name": "Go Engineer", "category": "tech"}

	stmt, err := buildInsertWithMode("position_configs", row, allowed, ImportModeUpsert)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `INSERT INTO "position_configs" ("category", "id", "name") VALUES ($1, $2, $3) ON CONFLICT ("id") DO UPDATE SET "category" = EXCLUDED."category", "name" = EXCLUDED."name"`
	if stmt.SQL != want {
		t.Fatalf("SQL = %q, want %q", stmt.SQL, want)
	}

	// Composite PK table (role_permissions) with only PK columns
	allowedRP := map[string]int{"role_id": 0, "permission_id": 0}
	stmtRP, err := buildInsertWithMode("role_permissions", map[string]any{"role_id": 1, "permission_id": 2}, allowedRP, ImportModeUpsert)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantRP := `INSERT INTO "role_permissions" ("permission_id", "role_id") VALUES ($1, $2) ON CONFLICT ("role_id", "permission_id") DO NOTHING`
	if stmtRP.SQL != wantRP {
		t.Fatalf("SQL = %q, want %q", stmtRP.SQL, wantRP)
	}

	// Natural key table (recruit_settings)
	allowedRS := map[string]int{"key": 100, "value": 0}
	stmtRS, err := buildInsertWithMode("recruit_settings", map[string]any{"key": "ai_model", "value": "gpt-4o"}, allowedRS, ImportModeUpsert)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantRS := `INSERT INTO "recruit_settings" ("key", "value") VALUES ($1, $2) ON CONFLICT ("key") DO UPDATE SET "value" = EXCLUDED."value"`
	if stmtRS.SQL != wantRS {
		t.Fatalf("SQL = %q, want %q", stmtRS.SQL, wantRS)
	}
}

func TestResolveExportTablesAndImportMode(t *testing.T) {
	// Category shorthand
	tables, err := resolveExportTables([]string{"system_config"}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 10 tables: the kept base cities (base_cities) left the system-config domains with their table (000242).
	if len(tables) != 10 || tables[0] != "companies" || tables[len(tables)-1] != "role_permissions" {
		t.Fatalf("system_config tables = %v", tables)
	}

	// Specific domains
	tables, err = resolveExportTables([]string{"finance_invoice"}, nil)
	if err != nil || strings.Join(tables, ",") != "invoice_parties,invoices" {
		t.Fatalf("finance_invoice tables = %v, err = %v", tables, err)
	}

	// Unknown domain rejected
	if _, err := resolveExportTables([]string{"no_such_domain"}, nil); !errors.Is(err, ErrExportUnknownDomain) {
		t.Fatalf("expected ErrExportUnknownDomain, got %v", err)
	}

	// Import mode resolution
	if mode, err := resolveImportMode("", false); err != nil || mode != ImportModeSkip {
		t.Fatalf("default mode = %v, %v", mode, err)
	}
	if mode, err := resolveImportMode("", true); err != nil || mode != ImportModeTruncate {
		t.Fatalf("legacy overwrite mode = %v, %v", mode, err)
	}
	if mode, err := resolveImportMode("upsert", false); err != nil || mode != ImportModeUpsert {
		t.Fatalf("upsert mode = %v, %v", mode, err)
	}
	if _, err := resolveImportMode("drop_all", false); !errors.Is(err, ErrImportInvalidMode) {
		t.Fatalf("expected ErrImportInvalidMode, got %v", err)
	}
}
