package invoice

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrPartyNotFound = errors.New("saved customer not found")
	ErrPartyExists   = errors.New("a saved customer with this name and address already exists")
)

const partyColumns = `id, name, address, note, use_count, last_used_at, created_by, created_at`

func scanParty(row pgx.Row) (*SavedParty, error) {
	p := &SavedParty{}
	err := row.Scan(&p.ID, &p.Name, &p.Address, &p.Note, &p.UseCount, &p.LastUsedAt, &p.CreatedBy, &p.CreatedAt)
	return p, err
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// ListParties returns the saved customers, the most recently used first, optionally those whose name, address or
// note contain keyword.
func (r *Repository) ListParties(ctx context.Context, keyword string, limit int) ([]*SavedParty, error) {
	query := `SELECT ` + partyColumns + ` FROM invoice_parties WHERE deleted_at IS NULL`
	var args []any
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		query += ` AND (name ILIKE $1 OR address ILIKE $1 OR note ILIKE $1)`
	}
	args = append(args, limit)
	query += fmt.Sprintf(` ORDER BY last_used_at DESC NULLS LAST, use_count DESC, name LIMIT $%d`, len(args))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list saved customers: %w", err)
	}
	defer rows.Close()
	out := make([]*SavedParty, 0)
	for rows.Next() {
		p, err := scanParty(rows)
		if err != nil {
			return nil, fmt.Errorf("scan saved customer: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) GetParty(ctx context.Context, id int) (*SavedParty, error) {
	p, err := scanParty(r.pool.QueryRow(ctx, `SELECT `+partyColumns+` FROM invoice_parties WHERE id = $1 AND deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (r *Repository) CreateParty(ctx context.Context, p *SavedParty) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO invoice_parties (name, address, note, created_by) VALUES ($1,$2,$3,$4)
		RETURNING id, use_count, last_used_at, created_at`, p.Name, p.Address, p.Note, p.CreatedBy,
	).Scan(&p.ID, &p.UseCount, &p.LastUsedAt, &p.CreatedAt)
	if isUniqueViolation(err) {
		return ErrPartyExists
	}
	if err != nil {
		return fmt.Errorf("create saved customer: %w", err)
	}
	return nil
}

func (r *Repository) UpdateParty(ctx context.Context, p *SavedParty) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE invoice_parties SET name=$2, address=$3, note=$4, updated_at=NOW() WHERE id=$1 AND deleted_at IS NULL`,
		p.ID, p.Name, p.Address, p.Note)
	if isUniqueViolation(err) {
		return ErrPartyExists
	}
	if err != nil {
		return fmt.Errorf("update saved customer: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPartyNotFound
	}
	return nil
}

func (r *Repository) DeleteParty(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE invoice_parties SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("delete saved customer: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPartyNotFound
	}
	return nil
}

// recordPartyUse counts one more use of the customer an invoice is addressed to: the saved entry with that name and
// address (ignoring case and surrounding spaces) when there is one, else a new entry when save is asked for. It runs
// in the invoice's own transaction, so an invoice and the use it records stand or fall together.
func recordPartyUse(ctx context.Context, tx pgx.Tx, name, address string, save bool, by string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE invoice_parties SET use_count = use_count + 1, last_used_at = NOW(), updated_at = NOW()
		WHERE lower(btrim(name)) = lower(btrim($1)) AND btrim(address) = btrim($2) AND deleted_at IS NULL`, name, address)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 || !save {
		return nil
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO invoice_parties (name, address, use_count, last_used_at, created_by) VALUES (btrim($1), btrim($2), 1, NOW(), $3)
		ON CONFLICT DO NOTHING`, name, address, by)
	return err
}
