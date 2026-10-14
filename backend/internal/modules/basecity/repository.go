package basecity

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// normSQL is Key() in SQL; keep it in step with the unique index of migration 000048.
const normSQL = `lower(regexp_replace(%s, '[[:space:]　]', '', 'g'))`

var selectCity = fmt.Sprintf(`
	SELECT b.id, b.name, b.sort_order, b.is_active,
		COALESCE((SELECT COUNT(*) FROM employees e WHERE e.deleted_at IS NULL AND e.base_city IS NOT NULL
			AND `+normSQL+` = `+normSQL+`), 0),
		b.created_at, b.updated_at
	FROM base_cities b`, "e.base_city", "b.name")

func scanCity(row pgx.Row) (*BaseCity, error) {
	b := &BaseCity{}
	err := row.Scan(&b.ID, &b.Name, &b.SortOrder, &b.IsActive, &b.EmployeeCount, &b.CreatedAt, &b.UpdatedAt)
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

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *Repository) Create(ctx context.Context, name string, sortOrder *int, active bool) (*BaseCity, error) {
	var id int
	// Without an explicit position the city goes to the end of the list.
	err := r.pool.QueryRow(ctx, `
		INSERT INTO base_cities (name, sort_order, is_active)
		VALUES ($1, COALESCE($2, (SELECT COALESCE(MAX(sort_order), 0) + 10 FROM base_cities WHERE deleted_at IS NULL)), $3)
		RETURNING id`, name, sortOrder, active).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicateName
		}
		return nil, fmt.Errorf("failed to create base city: %w", err)
	}
	return r.get(ctx, id)
}

func (r *Repository) Update(ctx context.Context, id int, name string, sortOrder *int, active bool) (*BaseCity, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE base_cities SET name = $2, sort_order = COALESCE($3, sort_order), is_active = $4, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id, name, sortOrder, active)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicateName
		}
		return nil, fmt.Errorf("failed to update base city: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.get(ctx, id)
}

// Delete soft-deletes the entry; employees keep their text.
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
