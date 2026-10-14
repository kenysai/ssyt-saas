package admin

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// ErrInvalidImport is returned (wrapped with details) when the import payload
// is rejected before touching the database.
var ErrInvalidImport = errors.New("invalid import payload")

// exportableTables defines the tables to export, in dependency order for import
var exportableTables = []string{
	"departments",
	"workplaces",
	"base_cities",
	"employees",
	"employee_departments",
	"projects",
	"project_assignments",
	"clients",
	"employee_client_certifications",
	"employee_project_certifications",
	"position_configs",
	"asset_categories",
	"assets",
	"asset_lifecycle_events",
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// insertStatement is a fully built, parameterized INSERT for one row.
type insertStatement struct {
	Table string
	SQL   string
	Args  []any
}

func (s *Service) Export(ctx context.Context) (map[string][]map[string]any, error) {
	result := make(map[string][]map[string]any, len(exportableTables))
	for _, table := range exportableTables {
		rows, err := s.repo.ExportTable(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("export table %s: %w", table, err)
		}
		result[table] = rows
	}
	return result, nil
}

// Import validates the payload against the live schema and writes it in one
// transaction. Returns the number of rows submitted per table.
func (s *Service) Import(ctx context.Context, data map[string][]map[string]any, overwrite bool) (map[string]int, error) {
	tables, err := tablesToImport(data)
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return map[string]int{}, nil
	}

	columns, err := s.repo.TableColumns(ctx, tables)
	if err != nil {
		return nil, fmt.Errorf("load table columns: %w", err)
	}

	stats := make(map[string]int, len(tables))
	var inserts []insertStatement
	for _, table := range tables {
		for _, row := range data[table] {
			stmt, err := buildInsert(table, row, columns[table])
			if err != nil {
				return nil, err
			}
			inserts = append(inserts, stmt)
		}
		stats[table] = len(data[table])
	}

	var truncate []string
	if overwrite {
		refs, err := s.repo.ReferencingTables(ctx, tables)
		if err != nil {
			return nil, fmt.Errorf("load foreign keys: %w", err)
		}
		if err := checkTruncateDependencies(tables, refs); err != nil {
			return nil, err
		}
		truncate = tables
	}

	if err := s.repo.ApplyImport(ctx, truncate, inserts); err != nil {
		return nil, err
	}

	// Reset sequences so new inserts don't conflict with imported IDs. The
	// import is already committed, so failures are logged, not returned.
	for _, table := range tables {
		if _, hasID := columns[table]["id"]; !hasID {
			continue
		}
		if err := s.repo.ResetSequence(ctx, table); err != nil {
			zap.L().Error("admin import: failed to reset id sequence",
				zap.String("table", table), zap.Error(err))
		}
	}

	return stats, nil
}

// tablesToImport returns the non-empty payload tables in exportableTables
// (dependency) order, rejecting any table that is not importable.
func tablesToImport(data map[string][]map[string]any) ([]string, error) {
	allowed := make(map[string]struct{}, len(exportableTables))
	for _, t := range exportableTables {
		allowed[t] = struct{}{}
	}
	var unknown []string
	for t := range data {
		if _, ok := allowed[t]; !ok {
			unknown = append(unknown, t)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("%w: unknown tables: %s", ErrInvalidImport, strings.Join(unknown, ", "))
	}

	var tables []string
	for _, t := range exportableTables {
		if len(data[t]) > 0 {
			tables = append(tables, t)
		}
	}
	return tables, nil
}

// buildInsert builds a parameterized INSERT for row, rejecting any column not
// present in allowedColumns. Identifiers are quoted; values are bound as args.
func buildInsert(table string, row map[string]any, allowedColumns map[string]struct{}) (insertStatement, error) {
	if len(row) == 0 {
		return insertStatement{}, fmt.Errorf("%w: empty row in table %s", ErrInvalidImport, table)
	}

	cols := make([]string, 0, len(row))
	for k := range row {
		if _, ok := allowedColumns[k]; !ok {
			return insertStatement{}, fmt.Errorf("%w: unknown column %q in table %s", ErrInvalidImport, k, table)
		}
		cols = append(cols, k)
	}
	sort.Strings(cols) // deterministic SQL

	quoted := make([]string, len(cols))
	placeholders := make([]string, len(cols))
	args := make([]any, len(cols))
	for i, col := range cols {
		quoted[i] = pgx.Identifier{col}.Sanitize()
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = row[col]
	}

	return insertStatement{
		Table: table,
		SQL: fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING",
			pgx.Identifier{table}.Sanitize(), strings.Join(quoted, ", "), strings.Join(placeholders, ", ")),
		Args: args,
	}, nil
}

// checkTruncateDependencies ensures that every table referencing a table being
// truncated is itself being truncated, since TRUNCATE without CASCADE fails
// otherwise (and CASCADE would silently wipe unrelated data).
func checkTruncateDependencies(tables []string, referencedBy map[string][]string) error {
	included := make(map[string]struct{}, len(tables))
	for _, t := range tables {
		included[t] = struct{}{}
	}
	var problems []string
	for _, t := range tables {
		var missing []string
		for _, ref := range referencedBy[t] {
			if _, ok := included[ref]; !ok {
				missing = append(missing, ref)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			problems = append(problems, fmt.Sprintf("%s is referenced by %s", t, strings.Join(missing, ", ")))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: overwrite would break foreign keys (%s); include the dependent tables in the payload or import without overwrite",
			ErrInvalidImport, strings.Join(problems, "; "))
	}
	return nil
}
