package basecity

import (
	"context"
	"errors"
	"fmt"

	"github.com/dgt-saas/backend/internal/modules/employment"
	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// The name of a row comes from the dictionary; a row without a code falls back to its own text. The count is the
// people employed today whose Base地 is this city, so a city only former employees worked from reads 0: by code
// (a province counts its cities, which is what the code buys), or by text for the rows the dictionary does not know.
var selectCity = `
	SELECT b.id, b.district_code, COALESCE(d.name, b.name), d.level, p.name, b.sort_order, b.is_active,
		CASE
			WHEN b.district_code IS NULL THEN
				COALESCE((SELECT COUNT(*) FROM employees e WHERE e.base_city IS NOT NULL
					AND ` + textkey.SQL("e.base_city") + ` = ` + textkey.SQL("b.name") + `
					AND ` + employment.EmployedOn("e", employment.TodaySQL) + `), 0)
			WHEN d.level = 1 THEN
				COALESCE((SELECT COUNT(*) FROM employees e WHERE e.district_code IS NOT NULL
					AND left(e.district_code, 2) = left(b.district_code, 2)
					AND ` + employment.EmployedOn("e", employment.TodaySQL) + `), 0)
			ELSE
				COALESCE((SELECT COUNT(*) FROM employees e WHERE e.district_code = b.district_code
					AND ` + employment.EmployedOn("e", employment.TodaySQL) + `), 0)
		END,
		b.created_at, b.updated_at
	FROM base_cities b
	LEFT JOIN districts d ON d.code = b.district_code
	LEFT JOIN districts p ON p.code = d.parent_code`

func scanCity(row pgx.Row) (*BaseCity, error) {
	b := &BaseCity{}
	err := row.Scan(&b.ID, &b.DistrictCode, &b.Name, &b.Level, &b.ParentName, &b.SortOrder, &b.IsActive,
		&b.EmployeeCount, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

func (r *Repository) List(ctx context.Context, activeOnly bool) ([]*BaseCity, error) {
	q := selectCity + ` WHERE b.deleted_at IS NULL`
	if activeOnly {
		q += ` AND b.is_active`
	}
	rows, err := r.pool.Query(ctx, q+` ORDER BY b.sort_order, b.id`)
	if err != nil {
		return nil, fmt.Errorf("failed to list base cities: %w", err)
	}
	defer rows.Close()
	items := make([]*BaseCity, 0)
	for rows.Next() {
		b, err := scanCity(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan base city: %w", err)
		}
		items = append(items, b)
	}
	return items, rows.Err()
}

func (r *Repository) get(ctx context.Context, id int) (*BaseCity, error) {
	b, err := scanCity(r.pool.QueryRow(ctx, selectCity+` WHERE b.id = $1 AND b.deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// districtName is the dictionary's own name for a code, which is what a row stores: a code the dictionary does not
// carry can only be a mistake, so the caller answers BASE_CITY_DISTRICT_UNKNOWN.
func (r *Repository) districtName(ctx context.Context, code string) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `SELECT name FROM districts WHERE code = $1 AND deleted_at IS NULL`, code).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrDistrictUnknown
	}
	if err != nil {
		return "", fmt.Errorf("failed to read district name: %w", err)
	}
	return name, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *Repository) Create(ctx context.Context, districtCode, name string, sortOrder *int, active bool) (*BaseCity, error) {
	var id int
	// Without an explicit position the city goes to the end of the list.
	err := r.pool.QueryRow(ctx, `
		INSERT INTO base_cities (district_code, name, sort_order, is_active)
		VALUES ($1, $2, COALESCE($3, (SELECT COALESCE(MAX(sort_order), 0) + 10 FROM base_cities WHERE deleted_at IS NULL)), $4)
		RETURNING id`, districtCode, name, sortOrder, active).Scan(&id)
	if err != nil {
		// The code is unique among the live rows, and so is the name (a row the dictionary does not know could
		// hold it): both mean this city is already in the list.
		if isUniqueViolation(err) {
			return nil, ErrDistrictTaken
		}
		return nil, fmt.Errorf("failed to create base city: %w", err)
	}
	return r.get(ctx, id)
}

func (r *Repository) Update(ctx context.Context, id int, sortOrder *int, active bool) (*BaseCity, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE base_cities SET sort_order = COALESCE($2, sort_order), is_active = $3, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id, sortOrder, active)
	if err != nil {
		return nil, fmt.Errorf("failed to update base city: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.get(ctx, id)
}

// Delete soft-deletes the entry: employees keep their Base地.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE base_cities SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) Reorder(ctx context.Context, ids []int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Lock the live rows so a concurrent add/delete cannot slip between the check and the writes.
	rows, err := tx.Query(ctx, `SELECT id FROM base_cities WHERE deleted_at IS NULL ORDER BY id FOR UPDATE`)
	if err != nil {
		return err
	}
	live := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		live[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) != len(live) {
		return ErrOrderMismatch
	}
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if !live[id] || seen[id] {
			return ErrOrderMismatch
		}
		seen[id] = true
	}
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `UPDATE base_cities SET sort_order = $2, updated_at = NOW() WHERE id = $1`, id, (i+1)*10); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
