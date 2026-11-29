package company

import (
	"context"
	"errors"
	"fmt"

	"github.com/dgt-saas/backend/internal/modules/employment"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// The employee count is the people employed today, which is what a company card is about. The delete guard
// counts every record instead (see Delete): a former employee is still one of the company's records.
var selectCompany = `
	SELECT c.id, c.name, c.employee_no_prefix, c.employee_no_width, c.employee_no_next, c.is_wecom_synced,
		(SELECT COUNT(*) FROM employees e WHERE e.company_id = c.id AND ` + employment.EmployedOn("e", employment.TodaySQL) + `),
		c.created_at, c.updated_at,
		COALESCE(NULLIF(c.display_name, ''), c.name), c.hr_phone, c.is_active, c.is_default, c.version,
		(SELECT COUNT(*) FROM offers o WHERE o.company_id = c.id),
		c.offer_payroll_bank, c.offer_internship_clause, c.offer_valid_days, c.offer_documents, c.is_own
	FROM companies c`

func scanCompany(row pgx.Row) (*Company, error) {
	c := &Company{}
	err := row.Scan(&c.ID, &c.Name, &c.EmployeeNoPrefix, &c.EmployeeNoWidth, &c.EmployeeNoNext,
		&c.IsWeComSynced, &c.EmployeeCount, &c.CreatedAt, &c.UpdatedAt,
		&c.DisplayName, &c.HRPhone, &c.IsActive, &c.IsDefault, &c.Version, &c.OfferCount,
		&c.OfferPayrollBank, &c.OfferInternshipClause, &c.OfferValidDays, &c.OfferDocuments, &c.IsOwn)
	return c, err
}

func (r *Repository) List(ctx context.Context, activeOnly bool) ([]*Company, error) {
	query := selectCompany + ` WHERE c.deleted_at IS NULL`
	if activeOnly {
		query += ` AND c.is_active`
	}
	rows, err := r.pool.Query(ctx, query+` ORDER BY c.id`)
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
	// Ours is a single company, like the WeCom-synced one: marking this one unmarks the previous.
	if req.IsOwn {
		if _, err := tx.Exec(ctx, `UPDATE companies SET is_own = FALSE, updated_at = NOW() WHERE is_own AND deleted_at IS NULL`); err != nil {
			return nil, err
		}
	}
	// Like setting the default: all live companies are locked, so two creations (or a creation and a change of the
	// default) cannot both find "no default company" and both make theirs the default.
	if err := lockCompanies(ctx, tx); err != nil {
		return nil, err
	}
	displayName := req.Name
	if req.DisplayName != nil {
		displayName = *req.DisplayName
	}
	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next, is_wecom_synced, is_own,
			display_name, hr_phone, offer_payroll_bank, offer_internship_clause, offer_valid_days, offer_documents, is_default)
		VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE($8, ''), COALESCE($9, ''), COALESCE($10, ''), $11, COALESCE($12, ''),
			NOT EXISTS (SELECT 1 FROM companies WHERE is_default AND deleted_at IS NULL)) RETURNING id`,
		req.Name, req.EmployeeNoPrefix, req.EmployeeNoWidth, req.EmployeeNoNext, req.IsWeComSynced, req.IsOwn,
		displayName, req.HRPhone, req.OfferPayrollBank, req.OfferInternshipClause, req.OfferValidDays.Value, req.OfferDocuments).Scan(&id)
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
	if req.IsOwn {
		if _, err := tx.Exec(ctx, `UPDATE companies SET is_own = FALSE, updated_at = NOW() WHERE is_own AND id <> $1 AND deleted_at IS NULL`, id); err != nil {
			return nil, err
		}
	}
	// A field that was not sent keeps its value; a sent version must still be the stored one.
	tag, err := tx.Exec(ctx, `
		UPDATE companies SET name = $2, employee_no_prefix = $3, employee_no_width = $4,
			employee_no_next = $5, is_wecom_synced = $6, is_own = $7, updated_at = NOW(), version = version + 1,
			display_name = COALESCE($8, display_name), hr_phone = COALESCE($9, hr_phone),
			offer_payroll_bank = COALESCE($10, offer_payroll_bank),
			offer_internship_clause = COALESCE($11, offer_internship_clause),
			offer_valid_days = CASE WHEN $12 THEN $13 ELSE offer_valid_days END,
			offer_documents = COALESCE($14, offer_documents)
		WHERE id = $1 AND deleted_at IS NULL AND ($15::int IS NULL OR version = $15)`,
		id, req.Name, req.EmployeeNoPrefix, req.EmployeeNoWidth, req.EmployeeNoNext, req.IsWeComSynced, req.IsOwn,
		req.DisplayName, req.HRPhone, req.OfferPayrollBank, req.OfferInternshipClause,
		req.OfferValidDays.Set, req.OfferValidDays.Value, req.OfferDocuments, req.Version)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicateName
		}
		return nil, fmt.Errorf("failed to update company: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// gone, or changed since the client read it
		if _, err := r.get(ctx, tx, id); err != nil {
			return nil, err
		}
		return nil, ErrVersionConflict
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

	// The row lock keeps an offer from being created in the company between the count below and the delete
	// (creating, editing and sending an offer take the same row FOR SHARE).
	var locked int
	if err := tx.QueryRow(ctx, `SELECT id FROM companies WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	c, err := r.get(ctx, tx, id)
	if err != nil {
		return err
	}
	if c.IsWeComSynced {
		return ErrIsSyncedCompany
	}
	if c.IsDefault {
		return ErrIsDefault
	}
	// The guard counts every record, resigned ones included: a company holding a former employee's record is still
	// in use. c.EmployeeCount cannot serve here, it is the people employed today.
	var employees int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM employees WHERE company_id = $1 AND deleted_at IS NULL`, id).Scan(&employees); err != nil {
		return err
	}
	if employees > 0 {
		return ErrHasEmployees
	}
	var workplaces int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM workplaces WHERE company_id = $1 AND deleted_at IS NULL`, id).Scan(&workplaces); err != nil {
		return err
	}
	if workplaces > 0 {
		return ErrHasWorkplaces
	}
	if c.OfferCount > 0 {
		return ErrHasOffers
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// lockCompanies takes every live company FOR UPDATE, in id order, so the changes of "which company is the default"
// and "which companies may issue offers" run one after the other.
func lockCompanies(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT id FROM companies WHERE deleted_at IS NULL ORDER BY id FOR UPDATE`)
	return err
}

// SetDefault makes the company the default issuer and clears the flag of the previous one in the same transaction
// (uq_companies_one_default is the last line of defence).
func (r *Repository) SetDefault(ctx context.Context, id int) (*Company, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockCompanies(ctx, tx); err != nil {
		return nil, err
	}
	c, err := r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if c.IsDefault {
		return c, nil
	}
	if !c.IsActive {
		return nil, ErrInactiveNotDefault
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET is_default = FALSE, version = version + 1, updated_at = NOW()
		WHERE is_default AND deleted_at IS NULL`); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET is_default = TRUE, version = version + 1, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return nil, err
	}
	c, err = r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return c, tx.Commit(ctx)
}

// SetWeComSynced marks the company whose employees WeCom mirrors, or clears the mark. Marking one clears the previous
// one in the same transaction (the unique index is the last line of defence), exactly as saving the form does.
func (r *Repository) SetWeComSynced(ctx context.Context, id int, synced bool) (*Company, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockCompanies(ctx, tx); err != nil {
		return nil, err
	}
	c, err := r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if c.IsWeComSynced == synced {
		return c, nil
	}
	if synced {
		if _, err := tx.Exec(ctx, `UPDATE companies SET is_wecom_synced = FALSE, version = version + 1, updated_at = NOW()
			WHERE is_wecom_synced AND deleted_at IS NULL`); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET is_wecom_synced = $2, version = version + 1, updated_at = NOW() WHERE id = $1`, id, synced); err != nil {
		return nil, err
	}
	c, err = r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return c, tx.Commit(ctx)
}

// SetActive enables or disables the company as an issuer of offers.
func (r *Repository) SetActive(ctx context.Context, id int, active bool) (*Company, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockCompanies(ctx, tx); err != nil {
		return nil, err
	}
	c, err := r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if c.IsActive == active {
		return c, nil
	}
	if !active && c.IsDefault {
		return nil, ErrDefaultNotDisable
	}
	if _, err := tx.Exec(ctx, `UPDATE companies SET is_active = $2, version = version + 1, updated_at = NOW() WHERE id = $1`, id, active); err != nil {
		return nil, err
	}
	c, err = r.get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return c, tx.Commit(ctx)
}
