package auth

import (
	"context"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// rbacRepo is the subset of Repository used by RBACMiddleware (a seam for tests).
type rbacRepo interface {
	GetUserDataScope(ctx context.Context, userID string) (string, error)
	GetUserDepartmentIDs(ctx context.Context, userID string) ([]int, error)
	GetUserProjectScope(ctx context.Context, userID string) (string, error)
	GetEmployeeBusinessUnitIDs(ctx context.Context, employeeID int) ([]int, error)
	GetUserRecruitScope(ctx context.Context, userID string) (string, error)
	GetUserPermissions(ctx context.Context, userID string) ([]string, error)
}

type rbacEmployeeIDRepo interface {
	GetUserEmployeeID(ctx context.Context, userID string) (*int, error)
}

// RBACMiddleware provides role-based access control middleware
type RBACMiddleware struct {
	repo rbacRepo
}

// NewRBACMiddleware creates a new RBAC middleware
func NewRBACMiddleware(repo *Repository) *RBACMiddleware {
	rm := &RBACMiddleware{}
	if repo != nil {
		rm.repo = repo
	}
	return rm
}

// InjectDataScope reads the user's data scope from DB and stores it in context: whose people the request
// may see (data_scope: all | department | own) and which projects (project_data_scope: bu | own). It fails
// closed: a DB error aborts the request with 500 instead of silently widening the scope to "all".
// scope_dept_ids is always a non-nil slice for a department scope (possibly empty, meaning no departments).
// scope_bu_ids is filled only when the project scope is 'bu' (empty then means no BUs, not all of them).
func (rm *RBACMiddleware) InjectDataScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := GetUserID(c)
		if userID == "" || rm.repo == nil || IsAdmin(c) {
			c.Set("data_scope", "all")
			c.Next()
			return
		}
		ctx := c.Request.Context()
		scope, err := rm.repo.GetUserDataScope(ctx, userID)
		if err != nil {
			zap.L().Error("load user data scope", zap.String("user_id", userID), zap.Error(err))
			response.Error(c, apperrors.Internal) // logged just above
			c.Abort()
			return
		}
		if scope != "department" && scope != "own" {
			c.Set("data_scope", "all")
			c.Next()
			return
		}

		projectScope, err := rm.repo.GetUserProjectScope(ctx, userID)
		if err != nil {
			zap.L().Error("load user project scope", zap.String("user_id", userID), zap.Error(err))
			response.Error(c, apperrors.Internal) // logged just above
			c.Abort()
			return
		}
		empID := GetEmployeeID(c)
		if empID <= 0 {
			if empRepo, ok := rm.repo.(rbacEmployeeIDRepo); ok {
				if resolved, err := empRepo.GetUserEmployeeID(ctx, userID); err == nil && resolved != nil {
					empID = *resolved
				}
			}
		}
		buIDs := []int{}
		if projectScope == "bu" {
			buIDs, err = rm.repo.GetEmployeeBusinessUnitIDs(ctx, empID)
			if err != nil {
				zap.L().Error("load user business unit ids", zap.String("user_id", userID), zap.Error(err))
				response.Error(c, apperrors.Internal) // logged just above
				c.Abort()
				return
			}
			if buIDs == nil {
				buIDs = []int{}
			}
		}
		c.Set("data_scope", scope)
		c.Set("project_data_scope", projectScope)
		c.Set("scope_employee_id", empID)
		c.Set("scope_bu_ids", buIDs)
		if scope == "department" {
			deptIDs, err := rm.repo.GetUserDepartmentIDs(ctx, userID)
			if err != nil {
				zap.L().Error("load user department ids", zap.String("user_id", userID), zap.Error(err))
				response.Error(c, apperrors.Internal) // logged just above
				c.Abort()
				return
			}
			if deptIDs == nil {
				deptIDs = []int{}
			}
			c.Set("scope_dept_ids", deptIDs)
		}
		c.Next()
	}
}

// InjectRecruitScope puts the request's recruitment owner scope (see datascope.Owner) into the request
// context; mount it on the recruitment routes only. Administrators see everything. For anyone else it is
// the widest recruit_data_scope among the roles that hold a recruit:* permission, and "own" when there is
// none. It fails closed: a database error aborts the request with 500 instead of widening the scope.
func (rm *RBACMiddleware) InjectRecruitScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := GetUserID(c)
		owner := datascope.Owner{Mode: datascope.OwnerSelf, UserID: userID}
		switch {
		case IsAdmin(c):
			owner.Mode = datascope.OwnerAll
		case userID == "" || rm.repo == nil:
			// no identity to compare against: sees nothing but its own (nothing)
		default:
			ctx := c.Request.Context()
			scope, err := rm.repo.GetUserRecruitScope(ctx, userID)
			if err != nil {
				zap.L().Error("load user recruit scope", zap.String("user_id", userID), zap.Error(err))
				response.Error(c, apperrors.Internal) // logged just above
				c.Abort()
				return
			}
			switch scope {
			case "all":
				owner.Mode = datascope.OwnerAll
			case "department":
				deptIDs, err := rm.repo.GetUserDepartmentIDs(ctx, userID)
				if err != nil {
					zap.L().Error("load user department ids", zap.String("user_id", userID), zap.Error(err))
					response.Error(c, apperrors.Internal) // logged just above
					c.Abort()
					return
				}
				owner.Mode = datascope.OwnerDepartment
				owner.DeptIDs = deptIDs
			}
		}
		c.Request = c.Request.WithContext(datascope.WithOwner(c.Request.Context(), owner))
		c.Next()
	}
}

// ScopeContext puts a department- or own-scoped request's scope into the request context (see package
// datascope): whose people, and which projects. Requests that are not limited pass untouched.
func ScopeContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		scope := datascope.Scope{
			EmpID:     GetScopeEmployeeID(c),
			BUIDs:     GetScopeBUIDS(c),
			ProjectBU: GetProjectDataScope(c) == "bu",
		}
		switch GetDataScope(c) {
		case "department":
			scope.DeptIDs = GetScopeDeptIDs(c)
			c.Request = c.Request.WithContext(datascope.WithScope(c.Request.Context(), scope))
		case "own":
			scope.Self = true
			c.Request = c.Request.WithContext(datascope.WithScope(c.Request.Context(), scope))
		}
		c.Next()
	}
}

// GetProjectDataScope retrieves project_data_scope (bu | own) for limited requests; unscoped requests read
// as "all" and never reach the queries that ask.
func GetProjectDataScope(c *gin.Context) string {
	if v, exists := c.Get("project_data_scope"); exists {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return "own"
}

// GetScopeBUIDS retrieves the BUs a limited request may see projects of (empty when the project scope is own).
func GetScopeBUIDS(c *gin.Context) []int {
	if v, exists := c.Get("scope_bu_ids"); exists {
		if ids, ok := v.([]int); ok {
			return ids
		}
	}
	return nil
}

// GetScopeEmployeeID retrieves the employee ID for own-scoped requests
func GetScopeEmployeeID(c *gin.Context) int {
	if v, exists := c.Get("scope_employee_id"); exists {
		if id, ok := v.(int); ok {
			return id
		}
	}
	return GetEmployeeID(c)
}

// GetDataScope retrieves data_scope from context
func GetDataScope(c *gin.Context) string {
	if v, exists := c.Get("data_scope"); exists {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return "all"
}

// GetScopeDeptIDs retrieves department IDs for department-scoped requests
func GetScopeDeptIDs(c *gin.Context) []int {
	if v, exists := c.Get("scope_dept_ids"); exists {
		if ids, ok := v.([]int); ok {
			return ids
		}
	}
	return nil
}

// RequireRole requires specific role(s)
func (rm *RBACMiddleware) RequireRole(requiredRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles := GetRoles(c)
		if roles == nil {
			response.Error(c, ErrNoRoles)
			c.Abort()
			return
		}

		for _, required := range requiredRoles {
			for _, userRole := range roles {
				if userRole == required {
					c.Next()
					return
				}
			}
		}

		response.Error(c, apperrors.Forbidden)
		c.Abort()
	}
}

// RequireDBPermission requires a permission granted through the database
// (permissions/role_permissions tables), i.e. what RoleManagement actually
// assigns. Admin passes all checks.
func (rm *RBACMiddleware) RequireDBPermission(permCode string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles := GetRoles(c)
		if roles == nil {
			response.Error(c, ErrNoRoles)
			c.Abort()
			return
		}

		if !rm.checkDBPermission(c, permCode) {
			response.Error(c, apperrors.Forbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireAnyDBPermission passes when the user holds at least one of the given
// DB-granted permissions. Admin passes all checks.
func (rm *RBACMiddleware) RequireAnyDBPermission(permCodes ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles := GetRoles(c)
		if roles == nil {
			response.Error(c, ErrNoRoles)
			c.Abort()
			return
		}

		for _, code := range permCodes {
			if rm.checkDBPermission(c, code) {
				c.Next()
				return
			}
		}
		response.Error(c, apperrors.Forbidden)
		c.Abort()
	}
}

// HasDBPermission reports whether the current user holds a DB-granted
// permission, without aborting the request. Intended for optional checks
// such as field-level desensitization.
func (rm *RBACMiddleware) HasDBPermission(c *gin.Context, permCode string) bool {
	return rm.checkDBPermission(c, permCode)
}

// checkDBPermission verifies permCode against the user's DB permission list.
// The list is loaded once per request and cached in the gin context.
func (rm *RBACMiddleware) checkDBPermission(c *gin.Context, permCode string) bool {
	if IsAdmin(c) {
		return true
	}
	if rm.repo == nil {
		return false
	}

	var perms []string
	if v, ok := c.Get("db_permissions"); ok {
		perms, _ = v.([]string)
	} else {
		var err error
		perms, err = rm.repo.GetUserPermissions(c.Request.Context(), GetUserID(c))
		if err != nil {
			return false
		}
		c.Set("db_permissions", perms)
	}

	for _, p := range perms {
		if p == permCode {
			return true
		}
	}
	return false
}

// IsAdmin checks if user is admin
func IsAdmin(c *gin.Context) bool {
	roles := GetRoles(c)
	for _, role := range roles {
		if role == "admin" {
			return true
		}
	}
	return false
}

// IsManager checks if user is manager, bu_leader, or admin
func IsManager(c *gin.Context) bool {
	roles := GetRoles(c)
	for _, role := range roles {
		if role == "admin" || role == "manager" || role == "bu_leader" {
			return true
		}
	}
	return false
}

// IsHR checks if user is HR or admin
func IsHR(c *gin.Context) bool {
	roles := GetRoles(c)
	for _, role := range roles {
		if role == "admin" || role == "hr" {
			return true
		}
	}
	return false
}