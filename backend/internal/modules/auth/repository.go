package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/orgscope"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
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
		SELECT u.id,
		       COALESCE(
		           u.employee_id,
		           (SELECT e.id FROM employees e WHERE e.deleted_at IS NULL AND (
		               e.wecom_userid = COALESCE(u.wecom_user_id, u.id)
		               OR EXISTS (
		                   SELECT 1 FROM wecom_sync_pending_changes pc
		                   WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.wecom_id = COALESCE(u.wecom_user_id, u.id)
		               )
		           ) LIMIT 1),
		           (SELECT (array_agg(e.id))[1] FROM employees e WHERE e.deleted_at IS NULL AND e.name = u.name HAVING COUNT(*) = 1)
		       ) AS employee_id,
		       u.name, u.avatar, u.status, u.last_login_at, u.created_at, u.updated_at, u.deleted_at,
		       u.auth_type, u.username, u.wecom_user_id
		FROM users u WHERE u.id = $1 AND u.deleted_at IS NULL
	`
	user := &User{}
	var lastLoginAt, deletedAt *time.Time
	var employeeID *int
	var username, avatar, wecomUserID, authType sql.NullString

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
		&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &deletedAt,
		&authType, &username, &wecomUserID,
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
	if wecomUserID.Valid {
		user.WeComUserID = &wecomUserID.String
	}
	if authType.Valid {
		user.AuthType = authType.String
	}
	if employeeID != nil {
		if emp, _ := r.GetEmployeeInfo(ctx, *employeeID); emp != nil {
			user.Employee = emp
			user.EmployeeName = emp.Name
		}
	}

	return user, nil
}

func (r *Repository) UpdateWeComUserID(ctx context.Context, userID, wecomUserID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE users SET wecom_user_id = $2, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
		userID, wecomUserID,
	)
	return err
}

func (r *Repository) ClearWeComUserID(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE users SET wecom_user_id = NULL, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
		userID,
	)
	return err
}

func (r *Repository) GetUserByWeComUserID(ctx context.Context, wecomUserID string) (*User, error) {
	query := `
		SELECT id, employee_id, name, avatar, status, last_login_at, created_at, updated_at, deleted_at,
		       auth_type, username, wecom_user_id
		FROM users WHERE wecom_user_id = $1 AND deleted_at IS NULL AND status = 'active'
	`
	user := &User{}
	var lastLoginAt, deletedAt *time.Time
	var employeeID *int
	var username, avatar, wecomUID, authType sql.NullString

	err := r.pool.QueryRow(ctx, query, wecomUserID).Scan(
		&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
		&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &deletedAt,
		&authType, &username, &wecomUID,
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
	if wecomUID.Valid {
		user.WeComUserID = &wecomUID.String
	}
	if authType.Valid {
		user.AuthType = authType.String
	}
	return user, nil
}

func (r *Repository) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	query := `
		SELECT id, employee_id, name, avatar, status, last_login_at, created_at, updated_at, deleted_at,
		       auth_type, username
		FROM users WHERE username = $1 AND deleted_at IS NULL AND status = 'active'
	`
	user := &User{}
	var lastLoginAt, deletedAt *time.Time
	var employeeID *int
	var avatar, authType, usernameNull sql.NullString

	err := r.pool.QueryRow(ctx, query, username).Scan(
		&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
		&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &deletedAt,
		&authType, &usernameNull,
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
	if authType.Valid {
		user.AuthType = authType.String
	}

	return user, nil
}

func (r *Repository) CreateUser(ctx context.Context, user *User) error {
	query := `
		INSERT INTO users (id, employee_id, name, avatar, status, auth_type, username, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	now := time.Now()
	_, err := r.pool.Exec(ctx, query,
		user.ID, user.EmployeeID, user.Name, user.Avatar, user.Status,
		user.AuthType, user.Username,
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
			employee_id = $2, name = $3, avatar = $4, status = $5, updated_at = $6
		WHERE id = $1 AND deleted_at IS NULL
	`
	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		user.ID, user.EmployeeID, user.Name, user.Avatar, user.Status, now,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrUserNotFound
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

// The direct user columns the list may sort by. Roles, passkeys and the linked employee are extra
// lookups per row, so they are not sortable.
var userSortFields = map[string]string{
	"username":      "u.username",
	"name":          "u.name",
	"status":        "u.status",
	"auth_type":     "u.auth_type",
	"created_at":    "u.created_at",
	"last_login_at": "u.last_login_at",
}

const userDefaultOrder = "u.created_at DESC, u.id DESC"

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

	orderBy, err := sorting.OrderBy(req.Sort, req.Order, userSortFields, userDefaultOrder, "u.id")
	if err != nil {
		return nil, 0, err
	}

	// Count total
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM users u WHERE %s", whereClause)
	var total int
	err = r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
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
		SELECT u.id,
		       COALESCE(
		           u.employee_id,
		           (SELECT e.id FROM employees e WHERE e.deleted_at IS NULL AND (
		               e.wecom_userid = COALESCE(u.wecom_user_id, u.id)
		               OR EXISTS (
		                   SELECT 1 FROM wecom_sync_pending_changes pc
		                   WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.wecom_id = COALESCE(u.wecom_user_id, u.id)
		               )
		           ) LIMIT 1),
		           (SELECT (array_agg(e.id))[1] FROM employees e WHERE e.deleted_at IS NULL AND e.name = u.name HAVING COUNT(*) = 1)
		       ) AS employee_id,
		       u.name, u.avatar, u.status, u.last_login_at, u.created_at, u.updated_at, u.username, u.auth_type,
		       (SELECT count(*) FROM user_passkeys p WHERE p.user_id = u.id)
		FROM users u
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, whereClause, orderBy, argIdx, argIdx+1)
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
		var passkeys int
		err := rows.Scan(
			&user.ID, &employeeID, &user.Name, &avatar, &user.Status,
			&lastLoginAt, &user.CreatedAt, &user.UpdatedAt, &username, &authType, &passkeys,
		)
		if err != nil {
			return nil, 0, err
		}
		user.PasskeyCount = &passkeys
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

	for _, u := range users {
		if u.EmployeeID != nil {
			if emp, _ := r.GetEmployeeInfo(ctx, *u.EmployeeID); emp != nil {
				u.Employee = emp
				u.EmployeeName = emp.Name
			}
		}
	}

	return users, total, nil
}

// Role operations

func (r *Repository) GetRoleByID(ctx context.Context, id int) (*Role, error) {
	query := `SELECT id, code, name, COALESCE(description,''), menu_codes, is_system,
		COALESCE(data_scope,'all'), COALESCE(recruit_data_scope,'all'), COALESCE(project_data_scope,'own')
		FROM roles WHERE id = $1`
	role := &Role{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem, &role.DataScope, &role.RecruitDataScope, &role.ProjectDataScope,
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
	query := `SELECT id, code, name, COALESCE(description,''), menu_codes, is_system,
		COALESCE(data_scope,'all'), COALESCE(recruit_data_scope,'all'), COALESCE(project_data_scope,'own')
		FROM roles WHERE code = $1`
	role := &Role{}
	err := r.pool.QueryRow(ctx, query, code).Scan(
		&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem, &role.DataScope, &role.RecruitDataScope, &role.ProjectDataScope,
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
	query := `SELECT id, code, name, COALESCE(description,''), menu_codes, is_system,
		COALESCE(data_scope,'all'), COALESCE(recruit_data_scope,'all'), COALESCE(project_data_scope,'own')
		FROM roles ORDER BY id`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roles := make([]*Role, 0)
	for rows.Next() {
		role := &Role{}
		err := rows.Scan(
			&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem, &role.DataScope, &role.RecruitDataScope, &role.ProjectDataScope,
		)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, nil
}

func (r *Repository) CreateRole(ctx context.Context, role *Role) error {
	if role.DataScope == "" {
		role.DataScope = "all"
	}
	if role.RecruitDataScope == "" {
		role.RecruitDataScope = "all"
	}
	if role.ProjectDataScope == "" {
		role.ProjectDataScope = "own"
	}
	if role.MenuCodes == nil {
		role.MenuCodes = []string{} // the column is NOT NULL: a role created without menus has none
	}
	query := `
		INSERT INTO roles (code, name, description, menu_codes, is_system, data_scope, recruit_data_scope, project_data_scope)
		VALUES ($1, $2, $3, $4, false, $5, $6, $7)
		RETURNING id
	`
	err := r.pool.QueryRow(ctx, query,
		role.Code, role.Name, role.Description, role.MenuCodes, role.DataScope, role.RecruitDataScope, role.ProjectDataScope,
	).Scan(&role.ID)
	return err
}

func (r *Repository) UpdateRole(ctx context.Context, role *Role) error {
	query := `
		UPDATE roles SET name = $2, description = $3, menu_codes = $4, data_scope = $5, recruit_data_scope = $6,
			project_data_scope = $7
		WHERE id = $1
	`
	result, err := r.pool.Exec(ctx, query,
		role.ID, role.Name, role.Description, role.MenuCodes, role.DataScope, role.RecruitDataScope, role.ProjectDataScope,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrRoleNotFound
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
		return ErrRoleNotFound // or it became a system role: both were checked just before
	}
	return nil
}

// Permission CRUD

func (r *Repository) ListPermissions(ctx context.Context) ([]*Permission, error) {
	query := `SELECT id, code, name, resource, action, COALESCE(parent_code,''), COALESCE(description,'') FROM permissions ORDER BY id`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	perms := make([]*Permission, 0)
	for rows.Next() {
		p := &Permission{}
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Resource, &p.Action, &p.ParentCode, &p.Description); err != nil {
			return nil, err
		}
		perms = append(perms, p)
	}
	return perms, nil
}

func (r *Repository) GetRolePermissionCodes(ctx context.Context, roleID int) ([]string, error) {
	query := `SELECT p.code FROM permissions p JOIN role_permissions rp ON p.id = rp.permission_id WHERE rp.role_id = $1`
	rows, err := r.pool.Query(ctx, query, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	codes := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, nil
}

func (r *Repository) SetRolePermissions(ctx context.Context, roleID int, permCodes []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return err
	}

	if len(permCodes) > 0 {
		query := `
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT $1, id FROM permissions WHERE code = ANY($2)
			ON CONFLICT DO NOTHING
		`
		if _, err := tx.Exec(ctx, query, roleID, permCodes); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// GetUserDepartmentIDs returns all department IDs the user's employee belongs to (including sub-departments for data_scope=department)
// and the ones whose leader they are. Being a leader is decided by departments.leader_id alone: the WeCom
// department_leader text column is what the WeCom side says, shown as a suggestion in the approval screen, and it
// grants nothing until someone confirms it into leader_id.
func (r *Repository) GetUserDepartmentIDs(ctx context.Context, userID string) ([]int, error) {
	query := `
		WITH RECURSIVE linked_emp AS (
			SELECT COALESCE(
				u.employee_id,
				(SELECT e.id FROM employees e WHERE e.deleted_at IS NULL AND (
					e.wecom_userid = COALESCE(u.wecom_user_id, u.id)
					OR EXISTS (
						SELECT 1 FROM wecom_sync_pending_changes pc
						WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.wecom_id = COALESCE(u.wecom_user_id, u.id)
					)
				) LIMIT 1),
				(SELECT (array_agg(e.id))[1] FROM employees e WHERE e.deleted_at IS NULL AND e.name = u.name HAVING COUNT(*) = 1)
			) AS emp_id
			FROM users u
			WHERE u.id = $1 AND u.deleted_at IS NULL
		),
		subdepts AS (
			SELECT d.id FROM departments d
			JOIN linked_emp le ON le.emp_id IS NOT NULL
			JOIN employees e ON e.id = le.emp_id AND e.deleted_at IS NULL
			WHERE d.deleted_at IS NULL
			  AND (
				d.leader_id = e.id
				OR EXISTS (
					SELECT 1 FROM employee_departments ed
					WHERE ed.department_id = d.id AND ed.employee_id = e.id
				)
			  )
			UNION ALL
			SELECT d2.id FROM departments d2
			JOIN subdepts s ON d2.parent_id = s.id
			WHERE d2.deleted_at IS NULL
		)
		SELECT DISTINCT id FROM subdepts
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// GetUserEmployeeID resolves the employee ID for a user account (explicit employee_id, or fallback by wecom_userid / pending change / unique name).
func (r *Repository) GetUserEmployeeID(ctx context.Context, userID string) (*int, error) {
	query := `
		SELECT COALESCE(
			u.employee_id,
			(SELECT e.id FROM employees e WHERE e.deleted_at IS NULL AND (
				e.wecom_userid = COALESCE(u.wecom_user_id, u.id)
				OR EXISTS (
					SELECT 1 FROM wecom_sync_pending_changes pc
					WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.wecom_id = COALESCE(u.wecom_user_id, u.id)
				)
			) LIMIT 1),
			(SELECT (array_agg(e.id))[1] FROM employees e WHERE e.deleted_at IS NULL AND e.name = u.name HAVING COUNT(*) = 1)
		)
		FROM users u
		WHERE u.id = $1 AND u.deleted_at IS NULL
	`
	var empID *int
	err := r.pool.QueryRow(ctx, query, userID).Scan(&empID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return empID, nil
}

// GetUserDataScope returns the most permissive data_scope across all of a user's roles
func (r *Repository) GetUserDataScope(ctx context.Context, userID string) (string, error) {
	query := `
		SELECT COALESCE(
			CASE WHEN bool_or(ro.data_scope = 'all') THEN 'all'
			     WHEN bool_or(ro.data_scope = 'department') THEN 'department'
			     WHEN bool_or(ro.data_scope = 'own') THEN 'own'
			     ELSE 'all' END,
			'all'
		)
		FROM roles ro
		JOIN user_roles ur ON ro.id = ur.role_id
		WHERE ur.user_id = $1
	`
	var scope string
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&scope); err != nil {
		return "", err
	}
	return scope, nil
}

// GetUserRecruitScope returns the widest recruit_data_scope (all > department > own) among the user's roles
// that hold any recruit:* permission. Roles that grant nothing in recruitment do not count: a role that only
// has the default 'all' must not widen the reach of the user's actual recruiting role. A user with no such
// role gets 'own' (fail closed).
func (r *Repository) GetUserRecruitScope(ctx context.Context, userID string) (string, error) {
	query := `
		SELECT COALESCE(
			CASE WHEN bool_or(ro.recruit_data_scope = 'all') THEN 'all'
			     WHEN bool_or(ro.recruit_data_scope = 'department') THEN 'department'
			     ELSE 'own' END,
			'own')
		FROM roles ro
		JOIN user_roles ur ON ur.role_id = ro.id
		WHERE ur.user_id = $1
		  AND EXISTS (SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id
		              WHERE rp.role_id = ro.id AND p.resource = 'recruit')
	`
	var scope string
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&scope); err != nil {
		return "", err
	}
	return scope, nil
}

// GetUserProjectScope returns the widest project_data_scope (bu > own) among the user's roles, the way
// GetUserDataScope takes the widest of the people scope. Every role counts, whatever it grants: the column's
// only values are 'bu' and 'own', so a role can never widen the reach beyond what an admin ticked on it, and the
// reports that read projects are one permission code (report:view) that no project role need carry. A user with
// no role at all gets 'own' (fail closed). This answers the project dimension only; GetUserDataScope answers the
// people dimension.
func (r *Repository) GetUserProjectScope(ctx context.Context, userID string) (string, error) {
	query := `
		SELECT COALESCE(
			CASE WHEN bool_or(ro.project_data_scope = 'bu') THEN 'bu'
			     ELSE 'own' END,
			'own')
		FROM roles ro
		JOIN user_roles ur ON ur.role_id = ro.id
		WHERE ur.user_id = $1
	`
	var scope string
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&scope); err != nil {
		return "", err
	}
	return scope, nil
}

// GetEmployeeBusinessUnitIDs is orgscope.BusinessUnitIDs for an employee: the BUs the person answers for.
func (r *Repository) GetEmployeeBusinessUnitIDs(ctx context.Context, employeeID int) ([]int, error) {
	return orgscope.BusinessUnitIDs(ctx, r.pool, employeeID)
}

// GetRoleIDs returns which of the given role IDs exist in the database
func (r *Repository) GetRoleIDs(ctx context.Context, ids []int) (map[int]bool, error) {
	rows, err := r.pool.Query(ctx, "SELECT id FROM roles WHERE id = ANY($1)", ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	existing := make(map[int]bool, len(ids))
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		existing[id] = true
	}
	return existing, nil
}

// GetUserRoles gets roles assigned to a user
func (r *Repository) GetUserRoles(ctx context.Context, userID string) ([]Role, error) {
	query := `
		SELECT r.id, r.code, r.name, COALESCE(r.description,''), r.menu_codes, r.is_system,
		COALESCE(r.data_scope,'all'), COALESCE(r.recruit_data_scope,'all'), COALESCE(r.project_data_scope,'own')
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
			&role.ID, &role.Code, &role.Name, &role.Description, &role.MenuCodes, &role.IsSystem, &role.DataScope, &role.RecruitDataScope, &role.ProjectDataScope,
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

	// assigned_by has a FK to users(id); dev/mock sessions use a synthetic
	// user_id (e.g. "dev_user") with no row in `users`, so fall back to NULL
	// instead of violating the constraint.
	var assignedByPtr *string
	if assignedBy != "" {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)", assignedBy).Scan(&exists); err != nil {
			return err
		}
		if exists {
			assignedByPtr = &assignedBy
		}
	}

	// Insert new roles
	if len(roleIDs) > 0 {
		query := `INSERT INTO user_roles (user_id, role_id, assigned_at, assigned_by) VALUES ($1, $2, $3, $4)`
		now := time.Now()
		for _, roleID := range roleIDs {
			_, err = tx.Exec(ctx, query, userID, roleID, now, assignedByPtr)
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

// EnsureMockUser gives the development mock login a real user holding exactly one role, so
// everything downstream (permissions, menus, profile, data scope) behaves as for a person.
// The user is created on first use and reused after. Only reachable with mock login on.
func (r *Repository) EnsureMockUser(ctx context.Context, roleCode string) (string, string, error) {
	var roleID int
	var roleName string
	if err := r.pool.QueryRow(ctx, `SELECT id, name FROM roles WHERE code = $1`, roleCode).Scan(&roleID, &roleName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrUnknownMockRole
		}
		return "", "", err
	}
	userID := "mock_" + roleCode
	name := "Mock · " + roleName

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id, name, status, auth_type) VALUES ($1, $2, 'active', 'mock')
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, status = 'active', deleted_at = NULL`, userID, name); err != nil {
		return "", "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, roleID); err != nil {
		return "", "", err
	}
	// If the user is not yet linked to an employee, try to link a suitable active employee for this mock role
	// so department/project/own data scopes work out of the box in local development.
	var defaultEmpID *int
	switch roleCode {
	case "manager", "bu_leader":
		_ = tx.QueryRow(ctx, `
			SELECT e.id FROM employees e
			JOIN employee_departments ed ON ed.employee_id = e.id AND ed.is_primary = true
			WHERE e.deleted_at IS NULL AND e.status = 'active'
			  AND NOT EXISTS (SELECT 1 FROM users u WHERE u.employee_id = e.id AND u.id <> $1 AND u.id LIKE 'mock_%')
			ORDER BY (e.id = 1) DESC, e.id ASC LIMIT 1
		`, userID).Scan(&defaultEmpID)
	case "project_manager":
		_ = tx.QueryRow(ctx, `
			SELECT e.id FROM employees e
			WHERE e.deleted_at IS NULL AND e.status = 'active'
			  AND NOT EXISTS (SELECT 1 FROM users u WHERE u.employee_id = e.id AND u.id <> $1 AND u.id LIKE 'mock_%')
			ORDER BY (EXISTS (SELECT 1 FROM projects p WHERE p.deleted_at IS NULL AND (p.project_manager_id = e.id OR p.owner_id = e.id))) DESC,
			         (e.position ILIKE '%项目经理%') DESC,
			         (e.id = 3) DESC, e.id ASC LIMIT 1
		`, userID).Scan(&defaultEmpID)
	case "employee":
		_ = tx.QueryRow(ctx, `
			SELECT e.id FROM employees e
			WHERE e.deleted_at IS NULL AND e.status = 'active'
			  AND NOT EXISTS (SELECT 1 FROM users u WHERE u.employee_id = e.id AND u.id <> $1 AND u.id LIKE 'mock_%')
			ORDER BY (EXISTS (SELECT 1 FROM project_assignments pa WHERE pa.employee_id = e.id AND pa.status = 'active' AND pa.deleted_at IS NULL)) DESC,
			         (e.id = 4) DESC, e.id ASC LIMIT 1
		`, userID).Scan(&defaultEmpID)
	}
	if defaultEmpID != nil {
		_, _ = tx.Exec(ctx, `UPDATE users SET employee_id = $2 WHERE id = $1 AND employee_id IS NULL`, userID, *defaultEmpID)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return userID, name, nil
}

func (r *Repository) AccountMaySignIn(ctx context.Context, id string) (bool, error) {
	var allowed bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u WHERE u.id=$1 AND u.deleted_at IS NULL AND u.status='active'
 AND NOT EXISTS(SELECT 1 FROM employees e WHERE (e.id=u.employee_id OR (e.wecom_userid IS NOT NULL AND e.wecom_userid=COALESCE(u.wecom_user_id,u.id)))
 AND (e.deleted_at IS NOT NULL OR (e.status='resigned' AND e.resign_date<=business_today()))))`, id).Scan(&allowed)
	return allowed, err
}
