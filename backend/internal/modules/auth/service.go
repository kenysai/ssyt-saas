package auth

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// User operations

func (s *Service) GetUser(ctx context.Context, id string) (*User, error) {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	// Load roles
	roles, err := s.repo.GetUserRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}
	user.Roles = roles

	// Load employee info if linked
	if user.EmployeeID != nil {
		emp, err := s.repo.GetEmployeeInfo(ctx, *user.EmployeeID)
		if err != nil {
			// Best-effort: the user is still valid without embedded employee info.
			zap.L().Warn("load employee info for user",
				zap.String("user_id", id), zap.Int("employee_id", *user.EmployeeID), zap.Error(err))
		}
		user.Employee = emp
	}

	return user, nil
}

// CreateUser creates a new user. The optional actorID (current admin's user id)
// is used for logging; empty when unavailable.
func (s *Service) CreateUser(ctx context.Context, req *CreateUserRequest, actorID string) (*User, error) {
	// Determine auth type
	authType := "wework"
	if req.Username != "" {
		authType = "local"
	}

	// For wework users, check if user already exists by ID
	if authType == "wework" {
		if req.ID == "" {
			return nil, apperrors.Required("username") // what the user form asks for; only the WeCom sync sends an id
		}
		existing, err := s.repo.GetUserByID(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrUserAlreadyExists
		}
	}

	// For local users, validate username, password strength, and uniqueness
	if authType == "local" {
		if req.Username == "" {
			return nil, apperrors.Required("username")
		}
		// A password is optional: without one the account is passwordless and can only
		// be used after its owner activates it with an invitation link.
		if req.Password != "" {
			if err := ValidatePasswordStrength(req.Password); err != nil {
				return nil, err
			}
		}
		existing, err := s.repo.GetUserByUsername(ctx, req.Username)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrUsernameExists
		}
	}

	if err := s.checkEmployee(ctx, req.EmployeeID); err != nil {
		return nil, err
	}

	// Hash password for local users — the plaintext never reaches the DB layer
	var passwordHash string
	if authType == "local" && req.Password != "" {
		hash, err := HashPassword(req.Password)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}
		passwordHash = hash
	}

	// Generate ID for local users if not provided
	userID := req.ID
	if authType == "local" && userID == "" {
		userID = "local_" + req.Username
	}

	user := &User{
		ID:           userID,
		EmployeeID:   req.EmployeeID,
		Name:         req.Name,
		Avatar:       req.Avatar,
		Status:       "active",
		PasswordHash: passwordHash,
		AuthType:     authType,
		Username:     req.Username,
	}

	err := s.repo.CreateUser(ctx, user)
	if err != nil {
		// Concurrent create with the same username hits the UNIQUE constraint
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "username") {
			return nil, ErrUsernameExists
		}
		return nil, err
	}

	zap.L().Info("user created",
		zap.String("user_id", user.ID),
		zap.String("auth_type", authType),
		zap.String("actor", actorID),
	)

	return user, nil
}

// checkEmployee refuses a link to an employee that does not exist or was deleted (nil = no link asked for).
func (s *Service) checkEmployee(ctx context.Context, employeeID *int) error {
	if employeeID == nil {
		return nil
	}
	emp, err := s.repo.GetEmployeeInfo(ctx, *employeeID)
	if err != nil {
		return err
	}
	if emp == nil {
		return ErrUserEmployeeNotFound
	}
	return nil
}

// UpdateUser updates user fields. actorID is the current admin's user id (for audit).
func (s *Service) UpdateUser(ctx context.Context, id string, req *UpdateUserRequest, actorID string) (*User, error) {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	if req.Status != "" && req.Status != "active" && req.Status != "inactive" && req.Status != "suspended" {
		return nil, ErrInvalidStatus
	}

	oldName, oldStatus := user.Name, user.Status

	if err := s.checkEmployee(ctx, req.EmployeeID); err != nil {
		return nil, err
	}
	if req.EmployeeID != nil {
		user.EmployeeID = req.EmployeeID
	}
	if req.Name != "" {
		user.Name = req.Name
	}
	if req.Avatar != "" {
		user.Avatar = req.Avatar
	}
	if req.Status != "" {
		user.Status = req.Status
	}
	// Handle password update
	if req.Password != "" {
		if err := ValidatePasswordStrength(req.Password); err != nil {
			return nil, err
		}
		passwordHash, err := HashPassword(req.Password)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}
		user.PasswordHash = passwordHash
	}

	if err := s.repo.UpdateUser(ctx, user); err != nil {
		return nil, err
	}

	zap.L().Info("user updated",
		zap.String("user_id", user.ID),
		zap.Bool("name_changed", oldName != user.Name),
		zap.Bool("status_changed", oldStatus != user.Status),
		zap.Bool("password_reset", req.Password != ""),
		zap.String("actor", actorID),
	)

	return user, nil
}

// DeleteUser removes a user (soft delete). actorID must be a real user id
// when provided — deleting your own account is rejected.
func (s *Service) DeleteUser(ctx context.Context, id string, actorID string) error {
	if actorID != "" && actorID == id {
		return ErrCannotDeleteSelf
	}

	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}

	if err := s.repo.DeleteUser(ctx, id); err != nil {
		return err
	}

	zap.L().Warn("user deleted",
		zap.String("user_id", id),
		zap.String("name", user.Name),
		zap.String("actor", actorID),
	)

	return nil
}

func (s *Service) ListUsers(ctx context.Context, req *UserListRequest) (*UserListResponse, error) {
	users, total, err := s.repo.ListUsers(ctx, req)
	if err != nil {
		return nil, err
	}

	// Load roles for each user
	for _, user := range users {
		roles, err := s.repo.GetUserRoles(ctx, user.ID)
		if err != nil {
			return nil, fmt.Errorf("get roles for user %s: %w", user.ID, err)
		}
		user.Roles = roles
	}

	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	return &UserListResponse{
		Items:    users,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *Service) SetUserRoles(ctx context.Context, userID string, roleIDs []int, assignedBy string) error {
	// Verify user exists
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}

	// Verify all roles exist (one query, ordered to give a deterministic error)
	if len(roleIDs) > 0 {
		roleIDs = sortedUniqueRoleIDs(roleIDs)
		existing, err := s.repo.GetRoleIDs(ctx, roleIDs)
		if err != nil {
			return err
		}
		if len(existing) != len(roleIDs) {
			return ErrAssignedRoleNotFound.With("id", firstMissing(roleIDs, existing))
		}
	}

	if err := s.repo.SetUserRoles(ctx, userID, roleIDs, assignedBy); err != nil {
		return err
	}

	zap.L().Info("user roles updated",
		zap.String("user_id", userID),
		zap.Ints("role_ids", roleIDs),
		zap.String("assigned_by", assignedBy),
	)

	return nil
}

func sortedUniqueRoleIDs(ids []int) []int {
	seen := make(map[int]bool, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func firstMissing(ids []int, existing map[int]bool) int {
	for _, id := range ids {
		if !existing[id] {
			return id
		}
	}
	return 0
}

func (s *Service) UpdateLastLogin(ctx context.Context, userID string) error {
	return s.repo.UpdateLastLogin(ctx, userID)
}

// Role operations

func (s *Service) GetRole(ctx context.Context, id int) (*Role, error) {
	role, err := s.repo.GetRoleByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, ErrRoleNotFound
	}
	return role, nil
}

func (s *Service) ListRoles(ctx context.Context) (*RoleListResponse, error) {
	roles, err := s.repo.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	return &RoleListResponse{
		Items: roles,
		Total: len(roles),
	}, nil
}

func (s *Service) CreateRole(ctx context.Context, req *CreateRoleRequest, actorID string) (*Role, error) {
	if req.Code == "" {
		return nil, apperrors.Required("code")
	}
	if req.Name == "" {
		return nil, apperrors.Required("name")
	}
	if err := validateDataScope(req.DataScope); err != nil {
		return nil, err
	}
	if err := validateRecruitDataScope(req.RecruitDataScope); err != nil {
		return nil, err
	}
	if err := validateMenuCodes(req.MenuCodes); err != nil {
		return nil, err
	}

	existing, err := s.repo.GetRoleByCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrRoleCodeExists
	}

	role := &Role{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		MenuCodes:   req.MenuCodes,
		DataScope:   req.DataScope,

		RecruitDataScope: req.RecruitDataScope,
	}

	if err := s.repo.CreateRole(ctx, role); err != nil {
		return nil, err
	}

	zap.L().Info("role created",
		zap.Int("role_id", role.ID),
		zap.String("code", role.Code),
		zap.String("actor", actorID),
	)

	return role, nil
}

func (s *Service) UpdateRole(ctx context.Context, id int, req *UpdateRoleRequest, actorID string) (*Role, error) {
	role, err := s.repo.GetRoleByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, ErrRoleNotFound
	}

	if req.DataScope != "" {
		if err := validateDataScope(req.DataScope); err != nil {
			return nil, err
		}
		role.DataScope = req.DataScope
	}
	if req.RecruitDataScope != "" {
		if err := validateRecruitDataScope(req.RecruitDataScope); err != nil {
			return nil, err
		}
		role.RecruitDataScope = req.RecruitDataScope
	}

	oldName := role.Name
	if req.Name != "" {
		role.Name = req.Name
	}
	if req.Description != "" {
		role.Description = req.Description
	}
	if req.MenuCodes != nil {
		if err := validateMenuCodes(req.MenuCodes); err != nil {
			return nil, err
		}
		role.MenuCodes = req.MenuCodes
	}

	if err := s.repo.UpdateRole(ctx, role); err != nil {
		return nil, err
	}

	zap.L().Info("role updated",
		zap.Int("role_id", role.ID),
		zap.Bool("name_changed", oldName != role.Name),
		zap.Bool("menu_changed", req.MenuCodes != nil),
		zap.String("actor", actorID),
	)

	return role, nil
}

func (s *Service) DeleteRole(ctx context.Context, id int, actorID string) error {
	role, err := s.repo.GetRoleByID(ctx, id)
	if err != nil {
		return err
	}
	if role == nil {
		return ErrRoleNotFound
	}
	if role.IsSystem {
		return ErrRoleIsSystem
	}

	if err := s.repo.DeleteRole(ctx, id); err != nil {
		return err
	}

	zap.L().Warn("role deleted",
		zap.Int("role_id", id),
		zap.String("code", role.Code),
		zap.String("actor", actorID),
	)

	return nil
}

func validateDataScope(scope string) error {
	if scope == "" || scope == "all" || scope == "department" {
		return nil
	}
	return ErrInvalidDataScope
}

func validateRecruitDataScope(scope string) error {
	if scope == "" || scope == "all" || scope == "department" || scope == "own" {
		return nil
	}
	return ErrInvalidRecruitDataScope
}

// Permission operations

func (s *Service) ListPermissions(ctx context.Context) (*PermissionListResponse, error) {
	perms, err := s.repo.ListPermissions(ctx)
	if err != nil {
		return nil, err
	}
	return &PermissionListResponse{Items: perms}, nil
}

func (s *Service) GetRolePermissions(ctx context.Context, roleID int) ([]string, error) {
	if _, err := s.GetRole(ctx, roleID); err != nil {
		return nil, err
	}
	return s.repo.GetRolePermissionCodes(ctx, roleID)
}

func (s *Service) SetRolePermissions(ctx context.Context, roleID int, req *SetRolePermissionsRequest, actorID string) error {
	role, err := s.repo.GetRoleByID(ctx, roleID)
	if err != nil {
		return err
	}
	if role == nil {
		return ErrRoleNotFound
	}
	// Menu codes are not permissions: a menu is set on the role itself (menu_codes). A client that still sends
	// them (an old role editor) must not write them to the permissions side, where nothing reads them.
	codes := make([]string, 0, len(req.PermissionCodes))
	for _, code := range req.PermissionCodes {
		if !strings.HasPrefix(code, "menu:") {
			codes = append(codes, code)
		}
	}
	req.PermissionCodes = codes
	if err := s.repo.SetRolePermissions(ctx, roleID, req.PermissionCodes); err != nil {
		return err
	}

	zap.L().Info("role permissions updated",
		zap.Int("role_id", roleID),
		zap.Int("permission_count", len(req.PermissionCodes)),
		zap.String("actor", actorID),
	)

	return nil
}

// Menu & Permission operations

// validateMenuCodes refuses a menu that is not in Menus, so a role cannot be given an entry nothing shows.
func validateMenuCodes(codes []string) error {
	for _, c := range codes {
		if !IsMenuCode(c) {
			return ErrUnknownMenu.With("menu", c)
		}
	}
	return nil
}

func (s *Service) GetUserMenus(ctx context.Context, userID string) (*UserMenusResponse, error) {
	menus, err := s.repo.GetUserMenus(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &UserMenusResponse{Menus: menus}, nil
}

func (s *Service) GetUserPermissions(ctx context.Context, userID string) (*UserPermissionsResponse, error) {
	perms, err := s.repo.GetUserPermissions(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &UserPermissionsResponse{Permissions: perms}, nil
}

// EnsureUserExists creates user if not exists (for WeCom login)
func (s *Service) EnsureUserExists(ctx context.Context, weworkUserID, name, avatar string) (*User, error) {
	user, err := s.repo.GetUserByID(ctx, weworkUserID)
	if err != nil {
		return nil, err
	}

	if user == nil {
		// Create new user
		user = &User{
			ID:     weworkUserID,
			Name:   name,
			Avatar: avatar,
			Status: "active",
		}
		err = s.repo.CreateUser(ctx, user)
		if err != nil {
			return nil, fmt.Errorf("create user: %w", err)
		}

		// Assign default role (employee)
		role, err := s.repo.GetRoleByCode(ctx, "employee")
		if err != nil {
			return nil, fmt.Errorf("get default role: %w", err)
		}
		if role != nil {
			if err := s.repo.SetUserRoles(ctx, weworkUserID, []int{role.ID}, weworkUserID); err != nil {
				return nil, fmt.Errorf("assign default role: %w", err)
			}
		}
	}

	return user, nil
}

// LocalLogin authenticates a user with username and password
func (s *Service) LocalLogin(ctx context.Context, username, password string) (*User, error) {
	// Get user by username
	user, err := s.repo.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, &LoginFailure{Reason: "unknown_or_inactive_user"}
	}

	// Verify it's a local auth user
	if user.AuthType != "local" {
		return nil, &LoginFailure{Reason: "not_local_account"}
	}

	// Verify password
	if !CheckPassword(password, user.PasswordHash) {
		return nil, &LoginFailure{Reason: "wrong_password"}
	}

	// Load roles
	roles, err := s.repo.GetUserRoles(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}
	user.Roles = roles

	// Update last login time
	s.repo.UpdateLastLogin(ctx, user.ID)

	return user, nil
}

func (s *Service) GetUserByID(ctx context.Context, id string) (*User, error) {
	return s.repo.GetUserByID(ctx, id)
}

func (s *Service) UpdatePasswordHash(ctx context.Context, userID, hash string) error {
	return s.repo.UpdatePasswordHash(ctx, userID, hash)
}

// GetMe returns full user profile including wecom_user_id.
func (s *Service) GetMe(ctx context.Context, userID string) (*User, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	roles, err := s.repo.GetUserRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get roles: %w", err)
	}
	user.Roles = roles
	return user, nil
}

// BindWeComUser sets wecom_user_id on a local user after OAuth verification.
func (s *Service) BindWeComUser(ctx context.Context, userID, wecomUserID string) error {
	// Check not already used by a different account
	existing, err := s.repo.GetUserByWeComUserID(ctx, wecomUserID)
	if err != nil {
		return fmt.Errorf("lookup wecom user: %w", err)
	}
	if existing != nil && existing.ID != userID {
		return ErrWeComAlreadyBound
	}
	return s.repo.UpdateWeComUserID(ctx, userID, wecomUserID)
}

func (s *Service) UnbindWeComUser(ctx context.Context, userID string) error {
	return s.repo.ClearWeComUserID(ctx, userID)
}
