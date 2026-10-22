package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/modules/workplace"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// ErrInvalidImport is what every rejection of the payload before it touches the database unwraps to.
var ErrInvalidImport = errors.New("invalid import payload")

// The rejections of an import payload; each is also ErrInvalidImport (errors.Is).
var (
	ErrImportUnknownTables = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_IMPORT_UNKNOWN_TABLES", "导入数据包含未知的表：{{tables}}"))
	ErrImportEmptyRow      = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_IMPORT_EMPTY_ROW", "表 {{table}} 中有空行"))
	ErrImportUnknownColumn = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_IMPORT_UNKNOWN_COLUMN", "表 {{table}} 中有未知列 {{column}}"))
	ErrImportFKBreak       = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_IMPORT_FK_BREAK", "覆盖会破坏外键（{{tables}}），请一并导入相关表或取消覆盖"))
	ErrImportValueTooLong  = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_IMPORT_VALUE_TOO_LONG", "表 {{table}} 的列 {{column}} 不能超过 {{max}} 个字符"))
)

func invalidImport(e *apperrors.AppError) *apperrors.AppError {
	e.Err = ErrInvalidImport
	return e
}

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

	// The pinyin sort key of a workplace is computed in Go, so restored rows (whose export may hold none) get theirs
	// now, not only at the next backend start. The import is already committed: a failure is logged, not returned.
	for _, table := range tables {
		if table == "workplaces" {
			if _, err := workplace.RefreshSortKeys(ctx, s.repo.pool); err != nil {
				zap.L().Error("admin import: failed to refresh the workplace sort keys", zap.Error(err))
			}
		}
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
		return nil, ErrImportUnknownTables.With("tables", strings.Join(unknown, ", "))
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
// present in allowedColumns and any text longer than its column (allowedColumns: the length limit, 0 = none).
// Identifiers are quoted; values are bound as args.
func buildInsert(table string, row map[string]any, allowedColumns map[string]int) (insertStatement, error) {
	if len(row) == 0 {
		return insertStatement{}, ErrImportEmptyRow.With("table", table)
	}

	cols := make([]string, 0, len(row))
	for k := range row {
		maxLen, ok := allowedColumns[k]
		if !ok {
			return insertStatement{}, ErrImportUnknownColumn.With("table", table, "column", k)
		}
		if s, isText := row[k].(string); isText && maxLen > 0 && utf8.RuneCountInString(s) > maxLen {
			return insertStatement{}, ErrImportValueTooLong.With("table", table, "column", k, "max", maxLen)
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
			problems = append(problems, fmt.Sprintf("%s 被 %s 引用", t, strings.Join(missing, ", ")))
		}
	}
	if len(problems) > 0 {
		return ErrImportFKBreak.With("tables", strings.Join(problems, "；"))
	}
	return nil
}
