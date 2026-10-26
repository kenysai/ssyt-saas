package admin

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// ExportTable returns all rows of a (whitelisted) table as column→value maps,
// ordered deterministically by its primary key columns (or column 1 if none).
func (r *Repository) ExportTable(ctx context.Context, table string) ([]map[string]any, error) {
	pks := tablePrimaryKeyColumns(table)
	orderBy := "1"
	if len(pks) > 0 {
		quoted := make([]string, len(pks))
		for i, col := range pks {
			quoted[i] = pgx.Identifier{col}.Sanitize()
		}
		orderBy = strings.Join(quoted, ", ")
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf("SELECT * FROM %s ORDER BY %s", pgx.Identifier{table}.Sanitize(), orderBy))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	descs := rows.FieldDescriptions()
	result := []map[string]any{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		row := make(map[string]any, len(descs))
		for i, fd := range descs {
			row[fd.Name] = vals[i]
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// TableColumns returns the columns of each of the given tables with their length limit in characters (0 = none)
// in the public schema.
func (r *Repository) TableColumns(ctx context.Context, tables []string) (map[string]map[string]int, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT table_name, column_name, COALESCE(character_maximum_length, 0)
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = ANY($1)`, tables)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]map[string]int, len(tables))
	for rows.Next() {
		var table, column string
		var maxLen int
		if err := rows.Scan(&table, &column, &maxLen); err != nil {
			return nil, err
		}
		if result[table] == nil {
			result[table] = make(map[string]int)
		}
		result[table][column] = maxLen
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ReferencingTables returns, for each of the given tables, the public tables
// that hold a foreign key pointing at it.
func (r *Repository) ReferencingTables(ctx context.Context, tables []string) (map[string][]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT target.relname, source.relname
		FROM pg_constraint con
		JOIN pg_class target ON target.oid = con.confrelid
		JOIN pg_class source ON source.oid = con.conrelid
		JOIN pg_namespace ns ON ns.oid = target.relnamespace
		WHERE con.contype = 'f' AND ns.nspname = 'public' AND target.relname = ANY($1)
		ORDER BY 1, 2`, tables)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string][]string)
	for rows.Next() {
		var target, source string
		if err := rows.Scan(&target, &source); err != nil {
			return nil, err
		}
		result[target] = append(result[target], source)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ApplyImport truncates the given tables (no CASCADE) and inserts the given
// statements in a single transaction with FK triggers disabled.
func (r *Repository) ApplyImport(ctx context.Context, truncate []string, inserts []insertStatement) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Disable FK triggers for the duration of this transaction
	if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
		return fmt.Errorf("disable FK checks: %w", err)
	}

	if len(truncate) > 0 {
		quoted := make([]string, len(truncate))
		for i, t := range truncate {
			quoted[i] = pgx.Identifier{t}.Sanitize()
		}
		// Single statement so FKs among the truncated tables don't block.
		// No CASCADE: tables outside the payload are never touched.
		if _, err := tx.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY", strings.Join(quoted, ", "))); err != nil {
			return fmt.Errorf("truncate tables: %w", err)
		}
	}

	for _, stmt := range inserts {
		if _, err := tx.Exec(ctx, stmt.SQL, stmt.Args...); err != nil {
			return fmt.Errorf("insert into %s: %w", stmt.Table, err)
		}
	}

	return tx.Commit(ctx)
}

// TableRowCounts returns the live row count of each of the given whitelisted tables.
func (r *Repository) TableRowCounts(ctx context.Context, tables []string) (map[string]int, error) {
	result := make(map[string]int, len(tables))
	for _, table := range tables {
		var count int
		err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s", pgx.Identifier{table}.Sanitize())).Scan(&count)
		if err != nil {
			return nil, fmt.Errorf("count %s: %w", table, err)
		}
		result[table] = count
	}
	return result, nil
}

// ResetSequence moves the table's id sequence past the current max id.
func (r *Repository) ResetSequence(ctx context.Context, table string) error {
	_, err := r.pool.Exec(ctx,
		fmt.Sprintf("SELECT setval(pg_get_serial_sequence($1, 'id'), COALESCE((SELECT MAX(id) FROM %s), 1))", pgx.Identifier{table}.Sanitize()),
		table,
	)
	return err
}
