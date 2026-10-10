package invoice

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const sellerColumns = `id, name, address, phone, fax, vat_number, bank_name, bank_address, bank_account,
	account_name, swift_code, invoice_suffix, is_default, created_at, updated_at`

func scanSeller(row pgx.Row) (*Seller, error) {
	s := &Seller{}
	err := row.Scan(&s.ID, &s.Name, &s.Address, &s.Phone, &s.Fax, &s.VATNumber, &s.BankName, &s.BankAddress,
		&s.BankAccount, &s.AccountName, &s.SwiftCode, &s.InvoiceSuffix, &s.IsDefault, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

// ListSellers returns the live sellers, the default first.
func (r *Repository) ListSellers(ctx context.Context) ([]*Seller, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+sellerColumns+` FROM invoice_sellers WHERE deleted_at IS NULL ORDER BY is_default DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list invoice sellers: %w", err)
	}
	defer rows.Close()

	out := make([]*Seller, 0)
	for rows.Next() {
		s, err := scanSeller(rows)
		if err != nil {
			return nil, fmt.Errorf("scan invoice seller: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSeller returns nil when there is no live seller with that id.
func (r *Repository) GetSeller(ctx context.Context, id int) (*Seller, error) {
	s, err := scanSeller(r.pool.QueryRow(ctx,
		`SELECT `+sellerColumns+` FROM invoice_sellers WHERE id = $1 AND deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// CreateSeller inserts the seller. The first live seller always becomes the default, and a
// new default takes the flag from the old one in the same transaction.
func (r *Repository) CreateSeller(ctx context.Context, s *Seller) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var live int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM invoice_sellers WHERE deleted_at IS NULL`).Scan(&live); err != nil {
		return err
	}
	if live == 0 {
		s.IsDefault = true
	}
	if s.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE invoice_sellers SET is_default = FALSE WHERE is_default AND deleted_at IS NULL`); err != nil {
			return err
		}
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO invoice_sellers (name, address, phone, fax, vat_number, bank_name, bank_address, bank_account,
			account_name, swift_code, invoice_suffix, is_default)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id, created_at, updated_at`,
		s.Name, s.Address, s.Phone, s.Fax, s.VATNumber, s.BankName, s.BankAddress, s.BankAccount,
		s.AccountName, s.SwiftCode, s.InvoiceSuffix, s.IsDefault,
	).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create invoice seller: %w", err)
	}
	return tx.Commit(ctx)
}

// UpdateSeller overwrites the seller's fields. Setting is_default moves the flag over from the
// previous default in the same transaction.
func (r *Repository) UpdateSeller(ctx context.Context, s *Seller) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if s.IsDefault {
		if _, err := tx.Exec(ctx,
			`UPDATE invoice_sellers SET is_default = FALSE WHERE is_default AND deleted_at IS NULL AND id <> $1`, s.ID); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE invoice_sellers SET name=$2, address=$3, phone=$4, fax=$5, vat_number=$6, bank_name=$7,
			bank_address=$8, bank_account=$9, account_name=$10, swift_code=$11, invoice_suffix=$12,
			is_default=$13, updated_at=NOW()
		WHERE id = $1 AND deleted_at IS NULL`,
		s.ID, s.Name, s.Address, s.Phone, s.Fax, s.VATNumber, s.BankName, s.BankAddress, s.BankAccount,
		s.AccountName, s.SwiftCode, s.InvoiceSuffix, s.IsDefault)
	if err != nil {
		return fmt.Errorf("update invoice seller: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSellerNotFound
	}
	return tx.Commit(ctx)
}

// DeleteSeller soft-deletes the seller. Invoices already issued keep their own copy of the
// seller's details, so they are unaffected.
func (r *Repository) DeleteSeller(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE invoice_sellers SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("delete invoice seller: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSellerNotFound
	}
	return nil
}
