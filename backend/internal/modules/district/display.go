package district

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Querier is satisfied by *pgxpool.Pool and pgx.Tx: a reader may load display names inside the transaction that
// writes the row they belong to.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// DisplayNames reads how a reader writes each dictionary code: "省 / 市" for a city (浙江 / 杭州), the name alone for
// a province (北京, 香港). A code that names a row deleted after it was picked still answers -- like a workplace, the
// 地 of somebody must not go blank because the dictionary moved on -- and a code the dictionary does not know is
// simply absent from the map. This one function is what every module shows a stored code by; none of them spells
// the join out again.
func DisplayNames(ctx context.Context, q Querier, codes []string) (map[string]string, error) {
	names := make(map[string]string, len(codes))
	if len(codes) == 0 {
		return names, nil
	}
	rows, err := q.Query(ctx, `
		SELECT d.code, CASE WHEN p.code IS NULL THEN d.name ELSE p.name || ' / ' || d.name END
		FROM districts d
		LEFT JOIN districts p ON p.code = d.parent_code
		WHERE d.code = ANY($1)`, codes)
	if err != nil {
		return nil, fmt.Errorf("failed to read district names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code, name string
		if err := rows.Scan(&code, &name); err != nil {
			return nil, fmt.Errorf("failed to scan district name: %w", err)
		}
		names[code] = name
	}
	return names, rows.Err()
}

// Exists reports whether code names a live row of the dictionary. A row switched off (is_active) is not a reason to
// refuse a code somebody already has, so only deletion counts here.
func Exists(ctx context.Context, q Querier, code string) (bool, error) {
	var one int
	err := q.QueryRow(ctx, `SELECT 1 FROM districts WHERE code = $1 AND deleted_at IS NULL`, code).Scan(&one)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// CodeLen is the length of a GB/T 2260 code (the column is VARCHAR(6)): anything else can never name a row and is
// refused before the database is asked.
const CodeLen = 6
