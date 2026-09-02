package auth

import (
	"context"
	"errors"
	"fmt"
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
		return nil, errors.New("user not found")
	}

	// Load roles
	roles, err := s.repo.GetUserRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}
	user.Roles = roles

	// Load employee info if linked
	if user.EmployeeID != nil {
		emp, _ := s.repo.GetEmployeeInfo(ctx, *user.EmployeeID)
		user.Employee = emp
	}

	return user, nil
}

func (s *Service) CreateUser(ctx context.Context, req *CreateUserRequest) (*User, error) {
	// Determine auth type
	authType := "wework"
	if req.Username != "" && req.Password != "" {
		authType = "local"
	}

	// For wework users, check if user already exists by ID
	if authType == "wework" {
		if req.ID == "" {
			return nil, errors.New("wework user ID is required")
		}
		existing, err := s.repo.GetUserByID(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, errors.New("user already exists")
		}
	}

	// For local users, check if username already exists
	if authType == "local" {
		if req.Username == "" {
			return nil, errors.New("username is required for local auth")
		}
		if req.Password == "" {
			return nil, errors.New("password is required for local auth")
		}
		existing, err := s.repo.GetUserByUsername(ctx, req.Username)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, errors.New("username already exists")
		}
	}

	// Validate password strength for local users
	if authType == "local" {
		if err := ValidatePasswordStrength(req.Password); err != nil {
			return nil, err
		}
	}

	// Hash password for local users
	var passwordHash string
	var err error
	if authType == "local" {
		passwordHash, err = HashPassword(req.Password)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}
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

	err = s.repo.CreateUser(ctx, user)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (s *Service) UpdateUser(ctx context.Context, id string, req *UpdateUserRequest) (*User, error) {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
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
		if req.Status != "active" && req.Status != "inactive" && req.Status != "suspended" {
			return nil, errors.New("invalid status")
		}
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

	err = s.repo.UpdateUser(ctx, user)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (s *Service) DeleteUser(ctx context.Context, id string) error {
	return s.repo.DeleteUser(ctx, id)
}

func (s *Service) ListUsers(ctx context.Context, req *UserListRequest) (*UserListResponse, error) {
	users, total, err := s.repo.ListUsers(ctx, req)
	if err != nil {
		return nil, err
	}

	// Load roles for each user
	for _, user := range users {
		roles, _ := s.repo.GetUserRoles(ctx, user.ID)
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
		return errors.New("user not found")
	}

	// Verify all roles exist
	for _, roleID := range roleIDs {
		role, err := s.repo.GetRoleByID(ctx, roleID)
		if err != nil {
			return err
		}
		if role == nil {
			return fmt.Errorf("role %d not found", roleID)
		}
	}

	return s.repo.SetUserRoles(ctx, userID, roleIDs, assignedBy)
}

func (s *Service) UpdateLastLogin(ctx context.Context, userID string) error {
	return s.repo.UpdateLastLogin(ctx, userID)
}

// Role operations

func (s *Service) GetRole(ctx context.Context, id int) (*Role, error) {
	return s.repo.GetRoleByID(ctx, id)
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

func (s *Service) CreateRole(ctx context.Context, req *CreateRoleRequest) (*Role, error) {
	// Check if code already exists
	existing, _ := s.repo.GetRoleByCode(ctx, req.Code)
	if existing != nil {
		return nil, errors.New("role code already exists")
	}

	role := &Role{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		MenuCodes:   req.MenuCodes,
		DataScope:   req.DataScope,
	}

	err := s.repo.CreateRole(ctx, role)
	if err != nil {
		return nil, err
	}

	return role, nil
}

func (s *Service) UpdateRole(ctx context.Context, id int, req *UpdateRoleRequest) (*Role, error) {
	role, err := s.repo.GetRoleByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, errors.New("role not found")
	}

	if req.Name != "" {
		role.Name = req.Name
	}
	if req.Description != "" {
		role.Description = req.Description
	}
	if req.MenuCodes != nil {
		role.MenuCodes = req.MenuCodes
	}
	if req.DataScope != "" {
		role.DataScope = req.DataScope
	}

	err = s.repo.UpdateRole(ctx, role)
	if err != nil {
		return nil, err
	}

	return role, nil
}

func (s *Service) DeleteRole(ctx context.Context, id int) error {
	return s.repo.DeleteRole(ctx, id)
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
	return s.repo.GetRolePermissionCodes(ctx, roleID)
}

func (s *Service) SetRolePermissions(ctx context.Context, roleID int, req *SetRolePermissionsRequest) error {
	role, err := s.repo.GetRoleByID(ctx, roleID)
	if err != nil {
		return err
	}
	if role == nil {
		return errors.New("role not found")
	}
	return s.repo.SetRolePermissions(ctx, roleID, req.PermissionCodes)
}

// Menu & Permission operations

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
		role, _ := s.repo.GetRoleByCode(ctx, "employee")
		if role != nil {
			s.repo.SetUserRoles(ctx, weworkUserID, []int{role.ID}, weworkUserID)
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
		return nil, errors.New("invalid username or password")
	}

	// Verify it's a local auth user
	if user.AuthType != "local" {
		return nil, errors.New("this account uses enterprise WeChat login")
	}

	// Verify password
	if !CheckPassword(password, user.PasswordHash) {
		return nil, errors.New("invalid username or password")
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
		return nil, errors.New("user not found")
	}
	roles, err := s.repo.GetUserRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get roles: %w", err)
	}
	user.Roles = roles
	return user, nil
}

var ErrWeComAlreadyBound = errors.New("this WeChat Work account is already bound to another user")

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
