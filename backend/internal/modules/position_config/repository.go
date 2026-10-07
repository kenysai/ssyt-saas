package position_config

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

// Create creates a new position config
func (r *Repository) Create(ctx context.Context, config *PositionConfig) error {
	query := `
		INSERT INTO position_configs (name, category, sort_order, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		config.Name, config.Category, config.SortOrder, config.IsActive, now, now,
	).Scan(&config.ID, &config.CreatedAt, &config.UpdatedAt)

	if err != nil {
		if isUniqueViolation(err) {
			return ErrPositionNameExists
		}
		return fmt.Errorf("failed to create position config: %w", err)
	}
	return nil
}

// GetByID gets a position config by ID
func (r *Repository) GetByID(ctx context.Context, id int) (*PositionConfig, error) {
	query := `
		SELECT id, name, category, sort_order, is_active, created_at, updated_at, deleted_at
		FROM position_configs
		WHERE id = $1 AND deleted_at IS NULL
	`

	config := &PositionConfig{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&config.ID, &config.Name, &config.Category, &config.SortOrder, &config.IsActive,
		&config.CreatedAt, &config.UpdatedAt, &config.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get position config: %w", err)
	}
	return config, nil
}

// GetByName gets a position config by name
func (r *Repository) GetByName(ctx context.Context, name string) (*PositionConfig, error) {
	query := `
		SELECT id, name, category, sort_order, is_active, created_at, updated_at, deleted_at
		FROM position_configs
		WHERE name = $1 AND deleted_at IS NULL
	`

	config := &PositionConfig{}
	err := r.pool.QueryRow(ctx, query, name).Scan(
		&config.ID, &config.Name, &config.Category, &config.SortOrder, &config.IsActive,
		&config.CreatedAt, &config.UpdatedAt, &config.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get position config by name: %w", err)
	}
	return config, nil
}

// List lists position configs with filter
func (r *Repository) List(ctx context.Context, filter PositionConfigFilter) ([]*PositionConfig, int, error) {
	whereClause := "WHERE deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1

	if filter.Category != "" {
		whereClause += fmt.Sprintf(" AND category = $%d", argIdx)
		args = append(args, filter.Category)
		argIdx++
	}

	if filter.IsActive != nil {
		whereClause += fmt.Sprintf(" AND is_active = $%d", argIdx)
		args = append(args, *filter.IsActive)
		argIdx++
	}

	// Count query
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM position_configs %s", whereClause)
	var total int
	err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count position configs: %w", err)
	}

	// Data query
	pageSize := filter.PageSize
	if pageSize == 0 {
		pageSize = 20
	}
	page := filter.Page
	if page == 0 {
		page = 1
	}
	offset := (page - 1) * pageSize

	dataQuery := fmt.Sprintf(`
		SELECT id, name, category, sort_order, is_active, created_at, updated_at, deleted_at
		FROM position_configs %s
		ORDER BY sort_order ASC, name ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)
	args = append(args, pageSize, offset)

	rows, err := r.pool.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list position configs: %w", err)
	}
	defer rows.Close()

	configs := make([]*PositionConfig, 0)
	for rows.Next() {
		config := &PositionConfig{}
		err := rows.Scan(
			&config.ID, &config.Name, &config.Category, &config.SortOrder, &config.IsActive,
			&config.CreatedAt, &config.UpdatedAt, &config.DeletedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan position config: %w", err)
		}
		configs = append(configs, config)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return configs, total, nil
}

// GetActivePositions gets all active position configs
func (r *Repository) GetActivePositions(ctx context.Context) ([]*PositionConfig, error) {
	query := `
		SELECT id, name, category, sort_order, is_active, created_at, updated_at
		FROM position_configs
		WHERE is_active = TRUE AND deleted_at IS NULL
		ORDER BY sort_order ASC, name ASC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get active positions: %w", err)
	}
	defer rows.Close()

	configs := make([]*PositionConfig, 0)
	for rows.Next() {
		config := &PositionConfig{}
		err := rows.Scan(
			&config.ID, &config.Name, &config.Category, &config.SortOrder, &config.IsActive,
			&config.CreatedAt, &config.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan position config: %w", err)
		}
		configs = append(configs, config)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return configs, nil
}

// Update updates a position config
func (r *Repository) Update(ctx context.Context, config *PositionConfig) error {
	query := `
		UPDATE position_configs
		SET name = $2, category = $3, sort_order = $4, is_active = $5, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`
	result, err := r.pool.Exec(ctx, query,
		config.ID, config.Name, config.Category, config.SortOrder, config.IsActive,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrPositionNameExists
		}
		return fmt.Errorf("failed to update position config: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("position config not found")
	}
	return nil
}

// Delete deletes a position config (soft delete)
func (r *Repository) Delete(ctx context.Context, id int) error {
	query := `UPDATE position_configs SET deleted_at = NOW() WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete position config: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("position config not found")
	}
	return nil
}

// CountEmployeesByPosition counts how many employees use a specific position name
func (r *Repository) CountEmployeesByPosition(ctx context.Context, positionName string) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM employees
		WHERE position = $1 AND deleted_at IS NULL
	`
	var count int
	err := r.pool.QueryRow(ctx, query, positionName).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count employees by position: %w", err)
	}
	return count, nil
}

// BatchUpdateSortOrder updates sort_order for multiple positions in a single query
func (r *Repository) BatchUpdateSortOrder(ctx context.Context, items []ReorderPositionItem) error {
	if len(items) == 0 {
		return nil
	}

	// Build arrays for unnest
	ids := make([]int, len(items))
	sortOrders := make([]int, len(items))
	for i, item := range items {
		ids[i] = item.ID
		sortOrders[i] = item.SortOrder
	}

	query := `
		UPDATE position_configs
		SET sort_order = data.new_sort_order, updated_at = NOW()
		FROM (
			SELECT unnest($1::int[]) as id, unnest($2::int[]) as new_sort_order
		) as data
		WHERE position_configs.id = data.id AND position_configs.deleted_at IS NULL
	`

	result, err := r.pool.Exec(ctx, query, ids, sortOrders)
	if err != nil {
		return fmt.Errorf("failed to batch update sort order: %w", err)
	}

	if result.RowsAffected() != int64(len(items)) {
		return fmt.Errorf("some positions not found or deleted")
	}

	return nil
}
// isUniqueViolation reports whether err is a Postgres unique_violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
