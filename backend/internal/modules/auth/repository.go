package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// User operations

func (r *Repository) GetUserByID(ctx context.Context, id string) (*User, error) {
	query := `
		SELECT id, employee_id, name, avatar, status, last_login_at, created_at, updated_at, deleted_at,
		       password_hash, auth_type, username
		FROM users WHERE id = $1 AND deleted_at IS NULL
	`
	user := &User{}
	var lastLoginAt, deletedAt *time.Time
	var employeeID *int
	var username, avatar sql.NullString

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
		&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &deletedAt,
		&user.PasswordHash, &user.AuthType, &username,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	user.EmployeeID = employeeID
	user.LastLoginAt = lastLoginAt
	user.DeletedAt = deletedAt
	if username.Valid {
		user.Username = username.String
	}
	if avatar.Valid {
		user.Avatar = avatar.String
	}

	return user, nil
}

func (r *Repository) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	query := `
		SELECT id, employee_id, name, avatar, status, last_login_at, created_at, updated_at, deleted_at,
		       password_hash, auth_type, username
		FROM users WHERE username = $1 AND deleted_at IS NULL AND status = 'active'
	`
	user := &User{}
	var lastLoginAt, deletedAt *time.Time
	var employeeID *int
	var avatar, passwordHash, authType, usernameNull sql.NullString

	err := r.pool.QueryRow(ctx, query, username).Scan(
		&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
		&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &deletedAt,
		&passwordHash, &authType, &usernameNull,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	user.EmployeeID = employeeID
	user.LastLoginAt = lastLoginAt
	user.DeletedAt = deletedAt
	if avatar.Valid {
		user.Avatar = avatar.String
	}
	if usernameNull.Valid {
		user.Username = usernameNull.String
	}
	if passwordHash.Valid {
		user.PasswordHash = passwordHash.String
	}
	if authType.Valid {
		user.AuthType = authType.String
	}

	return user, nil
}

func (r *Repository) CreateUser(ctx context.Context, user *User) error {
	query := `
		INSERT INTO users (id, employee_id, name, avatar, status, password_hash, auth_type, username, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	now := time.Now()
	_, err := r.pool.Exec(ctx, query,
		user.ID, user.EmployeeID, user.Name, user.Avatar, user.Status,
		user.PasswordHash, user.AuthType, user.Username,
		now, now,
	)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	user.CreatedAt = now
	user.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateUser(ctx context.Context, user *User) error {
	query := `
		UPDATE users SET
			employee_id = $2, name = $3, avatar = $4, status = $5, password_hash = $6, updated_at = $7
		WHERE id = $1 AND deleted_at IS NULL
	`
	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		user.ID, user.EmployeeID, user.Name, user.Avatar, user.Status, user.PasswordHash, now,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return errors.New("user not found")
	}
	user.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateLastLogin(ctx context.Context, userID string) error {
	query := `UPDATE users SET last_login_at = $2 WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, userID, time.Now())
	return err
}

func (r *Repository) DeleteUser(ctx context.Context, id string) error {
	query := `UPDATE users SET deleted_at = $2 WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id, time.Now())
	return err
}

func (r *Repository) ListUsers(ctx context.Context, req *UserListRequest) ([]*User, int, error) {
	// Build query
	conditions := []string{"u.deleted_at IS NULL"}
	args := []interface{}{}
	argIdx := 1

	if req.Status != "" {
		conditions = append(conditions, fmt.Sprintf("u.status = $%d", argIdx))
		args = append(args, req.Status)
		argIdx++
	}
	if req.Search != "" {
		conditions = append(conditions, fmt.Sprintf("u.name ILIKE $%d", argIdx))
		args = append(args, "%"+req.Search+"%")
		argIdx++
	}
	if req.RoleCode != "" {
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON ur.role_id = r.id WHERE ur.user_id = u.id AND r.code = $%d)", argIdx))
		args = append(args, req.RoleCode)
		argIdx++
	}

	whereClause := strings.Join(conditions, " AND ")

	// Count total
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM users u WHERE %s", whereClause)
	var total int
	err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	// Get paginated results
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	query := fmt.Sprintf(`
		SELECT u.id, u.employee_id, u.name, u.avatar, u.status, u.last_login_at, u.created_at, u.updated_at, u.username, u.auth_type
		FROM users u
		WHERE %s
		ORDER BY u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)
	args = append(args, pageSize, offset)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	users := make([]*User, 0)
	for rows.Next() {
		user := &User{}
		var lastLoginAt *time.Time
		var employeeID *int
		var avatar *string
		var username, authType sql.NullString
		err := rows.Scan(
			&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
			&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &username, &authType,
		)
		if err != nil {
			return nil, 0, err
		}
		user.EmployeeID = employeeID
		user.LastLoginAt = lastLoginAt
		if avatar != nil {
			user.Avatar = *avatar
		}
		if username.Valid {
			user.Username = username.String
		}
		if authType.Valid {
			user.AuthType = authType.String
		}
		users = append(users, user)
	}

	return users, total, nil
}

// Role operations

func (r *Repository) GetRoleByID(ctx context.Context, id int) (*Role, error) {
	query := `SELECT id, code, name, description, menu_codes, is_system FROM roles WHERE id = $1`
	role := &Role{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return role, nil
}

func (r *Repository) GetRoleByCode(ctx context.Context, code string) (*Role, error) {
	query := `SELECT id, code, name, description, menu_codes, is_system FROM roles WHERE code = $1`
	role := &Role{}
	err := r.pool.QueryRow(ctx, query, code).Scan(
		&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return role, nil
}

func (r *Repository) ListRoles(ctx context.Context) ([]*Role, error) {
	query := `SELECT id, code, name, description, menu_codes, is_system FROM roles ORDER BY id`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roles := make([]*Role, 0)
	for rows.Next() {
		role := &Role{}
		err := rows.Scan(
			&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem,
		)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, nil
}

func (r *Repository) CreateRole(ctx context.Context, role *Role) error {
	query := `
		INSERT INTO roles (code, name, description, menu_codes, is_system)
		VALUES ($1, $2, $3, $4, false)
		RETURNING id
	`
	err := r.pool.QueryRow(ctx, query,
		role.Code, role.Name, role.Description, role.MenuCodes,
	).Scan(&role.ID)
	return err
}

func (r *Repository) UpdateRole(ctx context.Context, role *Role) error {
	query := `
		UPDATE roles SET name = $2, description = $3, menu_codes = $4
		WHERE id = $1 AND is_system = false
	`
	result, err := r.pool.Exec(ctx, query,
		role.ID, role.Name, role.Description, role.MenuCodes,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return errors.New("role not found or is system role")
	}
	return nil
}

func (r *Repository) DeleteRole(ctx context.Context, id int) error {
	query := `DELETE FROM roles WHERE id = $1 AND is_system = false`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return errors.New("role not found or is system role")
	}
	return nil
}

// User-Role operations

func (r *Repository) GetUserRoles(ctx context.Context, userID string) ([]Role, error) {
	query := `
		SELECT r.id, r.code, r.name, r.description, r.menu_codes, r.is_system
		FROM roles r
		JOIN user_roles ur ON r.id = ur.role_id
		WHERE ur.user_id = $1
		ORDER BY r.id
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roles := make([]Role, 0)
	for rows.Next() {
		role := Role{}
		err := rows.Scan(
			&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem,
		)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, nil
}

func (r *Repository) SetUserRoles(ctx context.Context, userID string, roleIDs []int, assignedBy string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Delete existing roles
	_, err = tx.Exec(ctx, "DELETE FROM user_roles WHERE user_id = $1", userID)
	if err != nil {
		return err
	}

	// Insert new roles
	if len(roleIDs) > 0 {
		query := `INSERT INTO user_roles (user_id, role_id, assigned_at, assigned_by) VALUES ($1, $2, $3, $4)`
		now := time.Now()
		for _, roleID := range roleIDs {
			_, err = tx.Exec(ctx, query, userID, roleID, now, assignedBy)
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit(ctx)
}

// Menu permissions

func (r *Repository) GetUserMenus(ctx context.Context, userID string) ([]string, error) {
	query := `
		SELECT DISTINCT unnest(menu_codes)
		FROM roles r
		JOIN user_roles ur ON r.id = ur.role_id
		WHERE ur.user_id = $1
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	menus := make([]string, 0)
	for rows.Next() {
		var menu string
		if err := rows.Scan(&menu); err != nil {
			return nil, err
		}
		menus = append(menus, menu)
	}
	return menus, nil
}

func (r *Repository) GetUserPermissions(ctx context.Context, userID string) ([]string, error) {
	query := `
		SELECT DISTINCT p.code
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		JOIN user_roles ur ON rp.role_id = ur.role_id
		WHERE ur.user_id = $1
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	perms := make([]string, 0)
	for rows.Next() {
		var perm string
		if err := rows.Scan(&perm); err != nil {
			return nil, err
		}
		perms = append(perms, perm)
	}
	return perms, nil
}

// Employee lookup for linking
func (r *Repository) GetEmployeeInfo(ctx context.Context, employeeID int) (*Employee, error) {
	query := `SELECT id, name, employee_no FROM employees WHERE id = $1 AND deleted_at IS NULL`
	emp := &Employee{}
	err := r.pool.QueryRow(ctx, query, employeeID).Scan(&emp.ID, &emp.Name, &emp.EmployeeNo)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return emp, nil
}
