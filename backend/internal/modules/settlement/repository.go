package settlement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// created_by holds the user id; the name is joined in because the screen shows who set the price.
const selectRateCard = `
	SELECT c.id, c.base_level, c.monthly_rate, to_char(c.valid_from, 'YYYY-MM-DD'), c.created_by,
		COALESCE(u.name, ''), c.created_at
	FROM internal_rate_cards c
	LEFT JOIN users u ON u.id = c.created_by`

func scanRateCard(row pgx.Row) (*RateCard, error) {
	c := &RateCard{}
	if err := row.Scan(&c.ID, &c.BaseLevel, &c.MonthlyRate, &c.ValidFrom, &c.CreatedBy, &c.CreatedByName, &c.CreatedAt); err != nil {
		return nil, err
	}
	return c, nil
}

// List returns every price, newest first within each level, so a screen can show a level's history without sorting.
func (r *Repository) List(ctx context.Context) ([]*RateCard, error) {
	rows, err := r.pool.Query(ctx, selectRateCard+` ORDER BY c.base_level, c.valid_from DESC, c.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("failed to list the rate cards: %w", err)
	}
	defer rows.Close()
	cards := make([]*RateCard, 0)
	for rows.Next() {
		c, err := scanRateCard(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan a rate card: %w", err)
		}
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

// Create appends a price. The rule is "later than everything the level already has": two writers entering rates for
// the same level at once would both pass that test against the same rows, so the transaction locks the level first.
func (r *Repository) Create(ctx context.Context, level string, rate float64, validFrom time.Time, createdBy string) (*RateCard, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1)::bigint)`, "internal_rate_cards:"+level); err != nil {
		return nil, fmt.Errorf("failed to lock the rate level: %w", err)
	}

	var latest *time.Time
	if err := tx.QueryRow(ctx,
		`SELECT MAX(valid_from) FROM internal_rate_cards WHERE base_level = $1`, level).Scan(&latest); err != nil {
		return nil, fmt.Errorf("failed to read the latest rate date: %w", err)
	}
	if latest != nil {
		switch {
		case validFrom.Equal(*latest):
			return nil, ErrExists
		case validFrom.Before(*latest):
			return nil, ErrBackdated.With("latest", latest.Format("2006-01-02"))
		}
	}

	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO internal_rate_cards (base_level, monthly_rate, valid_from, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id`, level, rate, validFrom, createdBy).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrExists
		}
		return nil, fmt.Errorf("failed to create the rate card: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return scanRateCard(r.pool.QueryRow(ctx, selectRateCard+` WHERE c.id = $1`, id))
}
