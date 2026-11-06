// Package orgscope answers "which business units does this person answer for", once.
//
// Two places need the answer and they must not drift: the permission layer (a role whose
// project_data_scope is 'bu' sees its BUs' projects) and settlement (a BU leader settles the pairs their
// BU is one side of). If the two ever disagreed, one of them would be a bug.
package orgscope

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Querier is the part of *pgxpool.Pool (and of pgx.Tx) this package needs.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// BusinessUnitIDs returns the BU departments the employee answers for: the first kind='bu' ancestor of their
// primary department, plus every BU they are the leader of. It walks the primary department only — a
// secondary one (兼岗) would otherwise hand out a whole BU every time someone helps out elsewhere.
func BusinessUnitIDs(ctx context.Context, q Querier, employeeID int) ([]int, error) {
	if employeeID <= 0 {
		return []int{}, nil
	}
	rows, err := q.Query(ctx, `
		WITH RECURSIVE up AS (
			SELECT d.id, COALESCE(d.parent_id, 0) AS parent_id, d.kind
			FROM employee_departments ed
			JOIN departments d ON d.id = ed.department_id AND d.deleted_at IS NULL
			WHERE ed.employee_id = $1 AND ed.is_primary
			UNION ALL
			SELECT d.id, COALESCE(d.parent_id, 0), d.kind
			FROM departments d
			JOIN up ON d.id = up.parent_id
			WHERE d.deleted_at IS NULL
		)
		SELECT id FROM up WHERE kind = 'bu'
		UNION
		SELECT id FROM departments WHERE deleted_at IS NULL AND kind = 'bu' AND leader_id = $1
		ORDER BY 1`, employeeID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the person's BUs: %w", err)
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan a BU: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
