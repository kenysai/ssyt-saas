package tech_stack_config

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, cfg *TechStackConfig) error {
	now := time.Now()
	err := r.pool.QueryRow(ctx,
		`INSERT INTO tech_stack_configs (name, sort_order, is_active, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at, updated_at`,
		cfg.Name, cfg.SortOrder, cfg.IsActive, now, now,
	).Scan(&cfg.ID, &cfg.CreatedAt, &cfg.UpdatedAt)
	if isUniqueViolation(err) {
		return ErrNameExists
	}
	return err
}

func (r *Repository) GetByID(ctx context.Context, id int) (*TechStackConfig, error) {
	cfg := &TechStackConfig{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, sort_order, is_active, created_at, updated_at, deleted_at
		 FROM tech_stack_configs WHERE id = $1 AND deleted_at IS NULL`, id,
	).Scan(&cfg.ID, &cfg.Name, &cfg.SortOrder, &cfg.IsActive, &cfg.CreatedAt, &cfg.UpdatedAt, &cfg.DeletedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return cfg, err
}

func (r *Repository) GetByName(ctx context.Context, name string) (*TechStackConfig, error) {
	cfg := &TechStackConfig{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, sort_order, is_active, created_at, updated_at, deleted_at
		 FROM tech_stack_configs WHERE name = $1 AND deleted_at IS NULL`, name,
	).Scan(&cfg.ID, &cfg.Name, &cfg.SortOrder, &cfg.IsActive, &cfg.CreatedAt, &cfg.UpdatedAt, &cfg.DeletedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return cfg, err
}

func (r *Repository) List(ctx context.Context, activeOnly bool) ([]*TechStackConfig, int, error) {
	where := "WHERE deleted_at IS NULL"
	if activeOnly {
		where += " AND is_active = TRUE"
	}

	var total int
	if err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM tech_stack_configs %s", where)).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, fmt.Sprintf(
		`SELECT id, name, sort_order, is_active, created_at, updated_at, deleted_at
		 FROM tech_stack_configs %s ORDER BY sort_order ASC, name ASC`, where))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]*TechStackConfig, 0)
	for rows.Next() {
		cfg := &TechStackConfig{}
		if err := rows.Scan(&cfg.ID, &cfg.Name, &cfg.SortOrder, &cfg.IsActive, &cfg.CreatedAt, &cfg.UpdatedAt, &cfg.DeletedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, cfg)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) Update(ctx context.Context, cfg *TechStackConfig) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE tech_stack_configs SET name=$2, sort_order=$3, is_active=$4, updated_at=NOW()
		 WHERE id=$1 AND deleted_at IS NULL`,
		cfg.ID, cfg.Name, cfg.SortOrder, cfg.IsActive)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrNameExists
		}
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("tech stack config not found")
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id int) error {
	result, err := r.pool.Exec(ctx, `UPDATE tech_stack_configs SET deleted_at=NOW() WHERE id=$1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("tech stack config not found")
	}
	return nil
}

func (r *Repository) BatchUpdateSortOrder(ctx context.Context, items []ReorderItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int, len(items))
	orders := make([]int, len(items))
	for i, item := range items {
		ids[i] = item.ID
		orders[i] = item.SortOrder
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE tech_stack_configs SET sort_order = data.new_order, updated_at = NOW()
		FROM (SELECT unnest($1::int[]) as id, unnest($2::int[]) as new_order) as data
		WHERE tech_stack_configs.id = data.id AND tech_stack_configs.deleted_at IS NULL`,
		ids, orders)
	return err
}

// isUniqueViolation reports whether err is a Postgres unique_violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
