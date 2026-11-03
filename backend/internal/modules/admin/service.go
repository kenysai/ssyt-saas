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
	ErrImportInvalidMode   = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_IMPORT_INVALID_MODE", "无效的导入模式：{{mode}}（可选：skip、upsert、truncate）"))
	ErrExportUnknownDomain = invalidImport(apperrors.Def(http.StatusBadRequest, "ADMIN_EXPORT_UNKNOWN_DOMAIN", "导出请求包含未知的数据域或表：{{domains}}"))
)

func invalidImport(e *apperrors.AppError) *apperrors.AppError {
	e.Err = ErrInvalidImport
	return e
}

// ImportMode controls how conflicts with existing rows are resolved during import.
type ImportMode string

const (
	ImportModeSkip     ImportMode = "skip"     // ON CONFLICT DO NOTHING (default incremental)
	ImportModeUpsert   ImportMode = "upsert"   // ON CONFLICT (pk) DO UPDATE SET ...
	ImportModeTruncate ImportMode = "truncate" // TRUNCATE selected tables + INSERT
)

// DomainCategory separates system configuration from application business data.
type DomainCategory string

const (
	CategorySystemConfig DomainCategory = "system_config"
	CategoryAppData      DomainCategory = "app_data"
)

// DomainSpec describes a logical data maintenance group and the tables it owns.
type DomainSpec struct {
	Code      string         `json:"code"`
	Category  DomainCategory `json:"category"`
	Tables    []string       `json:"tables"`
	DependsOn []string       `json:"depends_on"`
}

// DomainOverview is returned by Overview so the UI can display live table/row counts per domain.
type DomainOverview struct {
	Code       string         `json:"code"`
	Category   DomainCategory `json:"category"`
	Tables     []string       `json:"tables"`
	DependsOn  []string       `json:"depends_on"`
	TableRows  map[string]int `json:"table_rows"`
	TotalRows  int            `json:"total_rows"`
}

var domainSpecs = []DomainSpec{
	// 1. System configuration domains
	{
		Code:     "org_dict",
		Category: CategorySystemConfig,
		Tables: []string{
			"companies",
			"workplaces",
			"base_cities",
			"position_configs",
			"tech_stack_configs",
			"asset_categories",
			"invoice_sellers",
			"recruit_settings",
		},
		DependsOn: []string{},
	},
	{
		Code:     "rbac_config",
		Category: CategorySystemConfig,
		Tables: []string{
			"permissions",
			"roles",
			"role_permissions",
		},
		DependsOn: []string{},
	},
	// 2. Application business data domains
	{
		Code:     "org_hr",
		Category: CategoryAppData,
		Tables: []string{
			"departments",
			"employees",
			"employee_departments",
			"employee_hr_profiles",
			"employee_salary_records",
			"employee_discipline_records",
		},
		DependsOn: []string{"org_dict"},
	},
	{
		Code:     "project_delivery",
		Category: CategoryAppData,
		Tables: []string{
			"clients",
			"projects",
			"project_assignments",
			"project_attachments",
			"project_status_logs",
			"employee_client_certifications",
			"employee_project_certifications",
			"allocation_adjustments",
			"monthly_allocation_snapshots",
		},
		DependsOn: []string{"org_hr"},
	},
	{
		Code:     "recruitment",
		Category: CategoryAppData,
		Tables: []string{
			"recruit_project_teams",
			"job_vacancies",
			"candidates",
			"interviews",
			"written_exams",
			"offers",
			"candidate_timeline_events",
		},
		DependsOn: []string{"org_dict", "org_hr", "project_delivery"},
	},
	{
		Code:     "finance_invoice",
		Category: CategoryAppData,
		Tables: []string{
			"invoice_parties",
			"invoices",
		},
		DependsOn: []string{"org_dict"},
	},
	{
		Code:     "fixed_assets",
		Category: CategoryAppData,
		Tables: []string{
			"assets",
			"asset_lifecycle_events",
		},
		DependsOn: []string{"org_dict", "org_hr"},
	},
}

// exportableTables defines all supported tables in global foreign-key dependency order.
var exportableTables = []string{
	// System config: org & business dictionaries
	"companies",
	"workplaces",
	"base_cities",
	"position_configs",
	"tech_stack_configs",
	"asset_categories",
	"invoice_sellers",
	"recruit_settings",
	// System config: RBAC roles & permission matrix
	"permissions",
	"roles",
	"role_permissions",
	// App data: Organization & HR
	"departments",
	"employees",
	"employee_departments",
	"employee_hr_profiles",
	"employee_salary_records",
	"employee_discipline_records",
	// App data: Clients & Project Delivery
	"clients",
	"projects",
	"project_assignments",
	"project_attachments",
	"project_status_logs",
	"employee_client_certifications",
	"employee_project_certifications",
	"allocation_adjustments",
	"monthly_allocation_snapshots",
	// App data: Recruitment
	"recruit_project_teams",
	"job_vacancies",
	"candidates",
	"interviews",
	"written_exams",
	"offers",
	"candidate_timeline_events",
	// App data: Finance & Invoices
	"invoice_parties",
	"invoices",
	// App data: Fixed Assets
	"assets",
	"asset_lifecycle_events",
}

// tablePrimaryKeyColumns returns the primary key column(s) of a whitelisted table.
// Most tables use ("id"), while a few use natural or composite primary keys.
func tablePrimaryKeyColumns(table string) []string {
	switch table {
	case "recruit_settings":
		return []string{"key"}
	case "role_permissions":
		return []string{"role_id", "permission_id"}
	case "employee_hr_profiles":
		return []string{"employee_id"}
	default:
		return []string{"id"}
	}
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

func (s *Service) Overview(ctx context.Context) ([]DomainOverview, error) {
	counts, err := s.repo.TableRowCounts(ctx, exportableTables)
	if err != nil {
		return nil, err
	}
	out := make([]DomainOverview, 0, len(domainSpecs))
	for _, spec := range domainSpecs {
		tableRows := make(map[string]int, len(spec.Tables))
		total := 0
		for _, t := range spec.Tables {
			c := counts[t]
			tableRows[t] = c
			total += c
		}
		out = append(out, DomainOverview{
			Code:      spec.Code,
			Category:  spec.Category,
			Tables:    spec.Tables,
			DependsOn: spec.DependsOn,
			TableRows: tableRows,
			TotalRows: total,
		})
	}
	return out, nil
}

func (s *Service) Export(ctx context.Context) (map[string][]map[string]any, error) {
	return s.ExportSelection(ctx, nil, nil)
}

// ExportSelection exports tables matching the requested domains and/or explicit table names.
// When both domains and tables are empty, all exportableTables are exported.
func (s *Service) ExportSelection(ctx context.Context, domains []string, tables []string) (map[string][]map[string]any, error) {
	selected, err := resolveExportTables(domains, tables)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]map[string]any, len(selected))
	for _, table := range selected {
		rows, err := s.repo.ExportTable(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("export table %s: %w", table, err)
		}
		result[table] = rows
	}
	return result, nil
}

func resolveExportTables(domains []string, explicitTables []string) ([]string, error) {
	if len(domains) == 0 && len(explicitTables) == 0 {
		return exportableTables, nil
	}

	domainByCode := make(map[string]DomainSpec, len(domainSpecs))
	for _, d := range domainSpecs {
		domainByCode[d.Code] = d
	}
	allowedTables := make(map[string]struct{}, len(exportableTables))
	for _, t := range exportableTables {
		allowedTables[t] = struct{}{}
	}

	wanted := make(map[string]struct{})
	var unknown []string

	for _, code := range domains {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		// Also support category-level shorthand: "system_config" or "app_data"
		if code == string(CategorySystemConfig) || code == string(CategoryAppData) {
			for _, spec := range domainSpecs {
				if string(spec.Category) == code {
					for _, t := range spec.Tables {
						wanted[t] = struct{}{}
					}
				}
			}
			continue
		}
		spec, ok := domainByCode[code]
		if !ok {
			unknown = append(unknown, code)
			continue
		}
		for _, t := range spec.Tables {
			wanted[t] = struct{}{}
		}
	}

	for _, t := range explicitTables {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, ok := allowedTables[t]; !ok {
			unknown = append(unknown, t)
			continue
		}
		wanted[t] = struct{}{}
	}

	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, ErrExportUnknownDomain.With("domains", strings.Join(unknown, ", "))
	}

	var ordered []string
	for _, t := range exportableTables {
		if _, ok := wanted[t]; ok {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

// resolveImportMode normalizes mode and legacy overwrite flag into a validated ImportMode.
func resolveImportMode(mode string, overwrite bool) (ImportMode, error) {
	m := strings.TrimSpace(strings.ToLower(mode))
	if m == "" {
		if overwrite {
			return ImportModeTruncate, nil
		}
		return ImportModeSkip, nil
	}
	switch ImportMode(m) {
	case ImportModeSkip, ImportModeUpsert, ImportModeTruncate:
		return ImportMode(m), nil
	default:
		return "", ErrImportInvalidMode.With("mode", mode)
	}
}

// Import validates the payload against the live schema and writes it in one
// transaction. Returns the number of rows submitted per table.
func (s *Service) Import(ctx context.Context, data map[string][]map[string]any, overwrite bool) (map[string]int, error) {
	mode := ImportModeSkip
	if overwrite {
		mode = ImportModeTruncate
	}
	return s.ImportWithMode(ctx, data, mode, nil)
}

// ImportWithMode validates and imports the payload using the chosen conflict resolution mode.
// If filterDomains is non-empty, only tables belonging to those domains are imported from data.
func (s *Service) ImportWithMode(ctx context.Context, data map[string][]map[string]any, mode ImportMode, filterDomains []string) (map[string]int, error) {
	if len(filterDomains) > 0 {
		allowedList, err := resolveExportTables(filterDomains, nil)
		if err != nil {
			return nil, err
		}
		allowedSet := make(map[string]struct{}, len(allowedList))
		for _, t := range allowedList {
			allowedSet[t] = struct{}{}
		}
		filtered := make(map[string][]map[string]any, len(allowedSet))
		for k, v := range data {
			if _, ok := allowedSet[k]; ok {
				filtered[k] = v
			}
		}
		data = filtered
	}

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
			stmt, err := buildInsertWithMode(table, row, columns[table], mode)
			if err != nil {
				return nil, err
			}
			inserts = append(inserts, stmt)
		}
		stats[table] = len(data[table])
	}

	var truncate []string
	if mode == ImportModeTruncate {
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
	return buildInsertWithMode(table, row, allowedColumns, ImportModeSkip)
}

func buildInsertWithMode(table string, row map[string]any, allowedColumns map[string]int, mode ImportMode) (insertStatement, error) {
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

	conflictClause := "ON CONFLICT DO NOTHING"
	if mode == ImportModeUpsert {
		pks := tablePrimaryKeyColumns(table)
		pkSet := make(map[string]struct{}, len(pks))
		hasAllPKs := len(pks) > 0
		for _, pk := range pks {
			pkSet[pk] = struct{}{}
			if _, ok := row[pk]; !ok {
				hasAllPKs = false
			}
		}
		if hasAllPKs {
			var updates []string
			for _, col := range cols {
				if _, isPK := pkSet[col]; isPK {
					continue
				}
				q := pgx.Identifier{col}.Sanitize()
				updates = append(updates, fmt.Sprintf("%s = EXCLUDED.%s", q, q))
			}
			quotedPKs := make([]string, len(pks))
			for i, pk := range pks {
				quotedPKs[i] = pgx.Identifier{pk}.Sanitize()
			}
			if len(updates) > 0 {
				conflictClause = fmt.Sprintf("ON CONFLICT (%s) DO UPDATE SET %s",
					strings.Join(quotedPKs, ", "), strings.Join(updates, ", "))
			} else {
				conflictClause = fmt.Sprintf("ON CONFLICT (%s) DO NOTHING", strings.Join(quotedPKs, ", "))
			}
		}
	}

	return insertStatement{
		Table: table,
		SQL: fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) %s",
			pgx.Identifier{table}.Sanitize(), strings.Join(quoted, ", "), strings.Join(placeholders, ", "), conflictClause),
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
