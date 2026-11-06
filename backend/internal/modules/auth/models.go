package auth

import (
	"time"
)

// User represents a system user
type User struct {
	ID           string     `json:"id"`
	EmployeeID   *int       `json:"employee_id,omitempty"`
	Name         string     `json:"name"`
	Avatar       string     `json:"avatar,omitempty"`
	Status       string     `json:"status"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"`
	AuthType     string     `json:"auth_type"` // "local" or "wework"
	Username     string     `json:"username,omitempty"`
	WeComUserID  *string    `json:"wecom_user_id,omitempty"` // bound WeCom identity
	// PasskeyCount is how many Passkeys the account has registered. It is only filled in
	// the user list (a pointer, so a real 0 is still sent), to show who has switched over.
	PasskeyCount *int `json:"passkey_count,omitempty"`

	// Related data
	Roles        []Role    `json:"roles,omitempty"`
	Employee     *Employee `json:"employee,omitempty"`
	EmployeeName string    `json:"employee_name,omitempty"`
}

// Employee basic info for user
type Employee struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	EmployeeNo string `json:"employee_no"`
}

// Role represents a user role
type Role struct {
	ID          int      `json:"id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	MenuCodes   []string `json:"menu_codes,omitempty"`
	IsSystem    bool     `json:"is_system"`
	DataScope   string   `json:"data_scope"` // all | department | own
	// RecruitDataScope is which recruitment candidates the role sees: all | department | own (entered by the user).
	RecruitDataScope string `json:"recruit_data_scope"`
	// ProjectDataScope is which projects the role sees: bu (the BUs the person answers for, plus the projects
	// they own or manage) | own (only the latter). People are governed by DataScope, projects by this.
	ProjectDataScope string `json:"project_data_scope"`
}

// Permission represents a permission
type Permission struct {
	ID          int    `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	ParentCode  string `json:"parent_code,omitempty"`
	Description string `json:"description,omitempty"`
}

// Request/Response types

type UserListRequest struct {
	Status   string `form:"status"`
	RoleCode string `form:"role_code"`
	Search   string `form:"search"`
	Sort     string `form:"sort"`
	Order    string `form:"order"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
}

type UserListResponse struct {
	Items    []*User `json:"items"`
	Total    int     `json:"total"`
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
}

type CreateUserRequest struct {
	ID         string `json:"id" binding:"max=64"`          // wework user_id (optional for local users)
	EmployeeID *int   `json:"employee_id"` // link to employee
	Name       string `json:"name" binding:"max=100"`
	Avatar     string `json:"avatar,omitempty" binding:"max=500"`
	// Local auth fields
	Username string `json:"username,omitempty" binding:"max=58"` // required for local auth; max: the id is "local_" + username (users.id is VARCHAR(64))
}

type UpdateUserRequest struct {
	EmployeeID *int   `json:"employee_id"`
	Name       string `json:"name,omitempty" binding:"max=100"`
	Avatar     string `json:"avatar,omitempty" binding:"max=500"`
	Status     string `json:"status,omitempty"`
}

type SetUserRolesRequest struct {
	RoleIDs []int `json:"role_ids"`
}

type RoleListResponse struct {
	Items []*Role `json:"items"`
	Total int     `json:"total"`
}

type CreateRoleRequest struct {
	Code        string   `json:"code" binding:"max=50"`
	Name        string   `json:"name" binding:"max=100"`
	Description string   `json:"description,omitempty"`
	MenuCodes   []string `json:"menu_codes"`
	DataScope   string   `json:"data_scope"`
	RecruitDataScope string `json:"recruit_data_scope"`
	ProjectDataScope string `json:"project_data_scope"`
}

type UpdateRoleRequest struct {
	Name        string   `json:"name,omitempty" binding:"max=100"`
	Description string   `json:"description,omitempty"`
	MenuCodes   []string `json:"menu_codes,omitempty"`
	DataScope   string   `json:"data_scope,omitempty"`
	RecruitDataScope string `json:"recruit_data_scope,omitempty"`
	ProjectDataScope string `json:"project_data_scope,omitempty"`
}

type SetRolePermissionsRequest struct {
	PermissionCodes []string `json:"permission_codes"`
}

type PermissionListResponse struct {
	Items []*Permission `json:"items"`
}

type UserMenusResponse struct {
	Menus []string `json:"menus"`
}

type UserPermissionsResponse struct {
	Permissions []string `json:"permissions"`
}
