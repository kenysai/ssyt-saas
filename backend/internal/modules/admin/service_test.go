package admin

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildInsertRejectsUnknownColumn(t *testing.T) {
	allowed := map[string]struct{}{"id": {}, "name": {}}
	row := map[string]any{"id": 1, "name) VALUES (1); DROP TABLE users; --": "x"}

	_, err := buildInsert("departments", row, allowed)
	if !errors.Is(err, ErrInvalidImport) {
		t.Fatalf("expected ErrInvalidImport, got %v", err)
	}
}

func TestBuildInsertQuotesIdentifiersAndBindsValues(t *testing.T) {
	allowed := map[string]struct{}{"id": {}, "name": {}}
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
