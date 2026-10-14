package company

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

const selectCompany = `
	SELECT c.id, c.name, c.employee_no_prefix, c.employee_no_width, c.employee_no_next, c.is_wecom_synced,
		(SELECT COUNT(*) FROM employees e WHERE e.company_id = c.id AND e.deleted_at IS NULL),
		c.created_at, c.updated_at
	FROM companies c`

func scanCompany(row pgx.Row) (*Company, error) {
	c := &Company{}
	err := row.Scan(&c.ID, &c.Name, &c.EmployeeNoPrefix, &c.EmployeeNoWidth, &c.EmployeeNoNext,
		&c.IsWeComSynced, &c.EmployeeCount, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r *Repository) List(ctx context.Context) ([]*Company, error) {
	rows, err := r.pool.Query(ctx, selectCompany+` WHERE c.deleted_at IS NULL ORDER BY c.id`)
	if err != nil {
		return nil, fmt.Errorf("failed to list companies: %w", err)
	}
	defer rows.Close()
	items := make([]*Company, 0)
	for rows.Next() {
		c, err := scanCompany(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan company: %w", err)
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *Repository) get(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id int) (*Company, error) {
	c, err := scanCompany(q.QueryRow(ctx, selectCompany+` WHERE c.id = $1 AND c.deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *Repository) Create(ctx context.Context, req *SaveCompanyRequest) (*Company, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if req.IsWeComSynced {
		if _, err := tx.Exec(ctx, `UPDATE companies SET is_wecom_synced = FALSE, updated_at = NOW() WHERE is_wecom_synced = TRUE AND deleted_at IS NULL`); err != nil {
			return nil, err
		}
	}
	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next, is_wecom_synced)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		req.Name, req.EmployeeNoPrefix, req.EmployeeNoWidth, req.EmployeeNoNext, req.IsWeComSynced).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicateName
		}
		return nil, fmt.Errorf("failed to create company: %w", err)
	}
	c, err := r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return c, tx.Commit(ctx)
}

func (r *Repository) Update(ctx context.Context, id int, req *SaveCompanyRequest) (*Company, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if req.IsWeComSynced {
		if _, err := tx.Exec(ctx, `UPDATE companies SET is_wecom_synced = FALSE, updated_at = NOW() WHERE is_wecom_synced = TRUE AND id <> $1 AND deleted_at IS NULL`, id); err != nil {
			return nil, err
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE companies SET name = $2, employee_no_prefix = $3, employee_no_width = $4,
			employee_no_next = $5, is_wecom_synced = $6, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`,
		id, req.Name, req.EmployeeNoPrefix, req.EmployeeNoWidth, req.EmployeeNoNext, req.IsWeComSynced)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicateName
		}
		return nil, fmt.Errorf("failed to update company: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	c, err := r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return c, tx.Commit(ctx)
}

func (r *Repository) Delete(ctx context.Context, id int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	c, err := r.get(ctx, tx, id)
	if err != nil {
		return err
	}
	if c.IsWeComSynced {
		return ErrIsSyncedCompany
	}
	if c.EmployeeCount > 0 {
		return ErrHasEmployees
	}
	var workplaces int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM workplaces WHERE company_id = $1 AND deleted_at IS NULL`, id).Scan(&workplaces); err != nil {
		return err
	}
	if workplaces > 0 {
		return ErrHasWorkplaces
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
