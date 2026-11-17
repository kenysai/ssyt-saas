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

// Names is what one dictionary code is called in each of the two languages the API answers in: the Chinese name and
// the English one an English screen shows instead. A city reads as "省 / 市" in both (浙江 / 杭州, Zhejiang /
// Hangzhou), a province as its own name (北京, 香港 / Beijing, Hong Kong).
type Names struct {
	Zh string
	En string
}

// NamesOf reads how a reader writes each dictionary code, in both languages, in one query. A code that names a row
// deleted after it was picked still answers -- like a workplace, the 地 of somebody must not go blank because the
// dictionary moved on -- and a code the dictionary does not know is simply absent from the map. This one function is
// what every module shows a stored code by; none of them spells the join out again.
//
// The English name is built part by part from `en_name`, and a part whose English column is empty falls back to its
// Chinese name (四川 / 阿坝藏族羌族自治州): a long name reads better in its own language than as thirty letters of
// pinyin, and the place must not go blank on an English screen because of it. A province English names differently
// (香港) is a row of that column, not a rule here.
func NamesOf(ctx context.Context, q Querier, codes []string) (map[string]Names, error) {
	names := make(map[string]Names, len(codes))
	if len(codes) == 0 {
		return names, nil
	}
	// The Chinese name of a part is `name`, its English one `en_name` where that is written and `name` where it is not.
	rows, err := q.Query(ctx, `
		SELECT d.code,
			CASE WHEN p.code IS NULL THEN d.name ELSE p.name || ' / ' || d.name END,
			CASE WHEN p.code IS NULL THEN COALESCE(NULLIF(d.en_name, ''), d.name)
				ELSE COALESCE(NULLIF(p.en_name, ''), p.name) || ' / ' || COALESCE(NULLIF(d.en_name, ''), d.name) END
		FROM districts d
		LEFT JOIN districts p ON p.code = d.parent_code
		WHERE d.code = ANY($1)`, codes)
	if err != nil {
		return nil, fmt.Errorf("failed to read district names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var name Names
		if err := rows.Scan(&code, &name.Zh, &name.En); err != nil {
			return nil, fmt.Errorf("failed to scan district name: %w", err)
		}
		names[code] = name
	}
	return names, rows.Err()
}

// DisplayNames is NamesOf for the callers that write one language: the Chinese name alone, for a change trail or a
// page that is only ever Chinese. A screen that has both takes NamesOf and answers each reader itself.
func DisplayNames(ctx context.Context, q Querier, codes []string) (map[string]string, error) {
	both, err := NamesOf(ctx, q, codes)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(both))
	for code, name := range both {
		names[code] = name.Zh
	}
	return names, nil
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
