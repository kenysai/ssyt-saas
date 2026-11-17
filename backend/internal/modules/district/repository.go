package district

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// List returns the whole dictionary as one flat array, by code: the frontend assembles the province -> city tree
// itself (a city's parent_code names its province) and caches it. Rows that were switched off or deleted are left
// out, so what a form may offer and what a write accepts (the district module's own check) agree.
func (r *Repository) List(ctx context.Context) ([]*District, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT code, name, en_name, level, parent_code
		FROM districts
		WHERE deleted_at IS NULL AND is_active
		ORDER BY code`)
	if err != nil {
		return nil, fmt.Errorf("failed to list districts: %w", err)
	}
	defer rows.Close()

	items := make([]*District, 0)
	for rows.Next() {
		d := &District{}
		if err := rows.Scan(&d.Code, &d.Name, &d.EnName, &d.Level, &d.ParentCode); err != nil {
			return nil, fmt.Errorf("failed to scan district: %w", err)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}
