package auth

import (
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// RBACMiddleware provides role-based access control middleware
type RBACMiddleware struct {
	rbac *RBACManager
	repo *Repository
}

// NewRBACMiddleware creates a new RBAC middleware
func NewRBACMiddleware(rbac *RBACManager, repo *Repository) *RBACMiddleware {
	return &RBACMiddleware{rbac: rbac, repo: repo}
}

// InjectDataScope reads the user's data_scope from DB and stores it in context
func (rm *RBACMiddleware) InjectDataScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := GetUserID(c)
		if userID == "" || rm.repo == nil {
			c.Set("data_scope", "all")
			c.Next()
			return
		}
		scope, err := rm.repo.GetUserDataScope(c.Request.Context(), userID)
		if err != nil || scope != "department" {
			c.Set("data_scope", "all")
			c.Next()
			return
		}
		deptIDs, _ := rm.repo.GetUserDepartmentIDs(c.Request.Context(), userID)
		c.Set("data_scope", "department")
		c.Set("scope_dept_ids", deptIDs)
		c.Next()
	}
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
			response.Unauthorized(c, "No roles found")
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

		response.Forbidden(c, "Insufficient role permissions")
		c.Abort()
	}
}

// RequirePermission requires specific permission
func (rm *RBACMiddleware) RequirePermission(permCode string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles := GetRoles(c)
		if roles == nil {
			response.Unauthorized(c, "No roles found")
			c.Abort()
			return
		}

		// Convert role codes to role IDs
		roleIDs := make([]int, 0, len(roles))
		for _, roleCode := range roles {
			role := rm.rbac.GetRoleByCode(roleCode)
			if role != nil {
				roleIDs = append(roleIDs, role.ID)
			}
		}

		if rm.rbac.CheckUserPermission(roleIDs, permCode) {
			c.Next()
			return
		}

		response.Forbidden(c, "Insufficient permissions")
		c.Abort()
	}
}

// RequireDBPermission requires a permission granted through the database
// (permissions/role_permissions tables). Unlike RequirePermission, which checks
// the in-memory RBACManager whose codes don't match the seeded DB codes, this
// reflects what RoleManagement actually assigns. Admin passes all checks.
func (rm *RBACMiddleware) RequireDBPermission(permCode string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles := GetRoles(c)
		if roles == nil {
			response.Unauthorized(c, "No roles found")
			c.Abort()
			return
		}

		if !rm.checkDBPermission(c, permCode) {
			response.Forbidden(c, "Insufficient permissions")
			c.Abort()
			return
		}
		c.Next()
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

// RequireResourceAction requires permission on resource with action
func (rm *RBACMiddleware) RequireResourceAction(resource, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roles := GetRoles(c)
		if roles == nil {
			response.Unauthorized(c, "No roles found")
			c.Abort()
			return
		}

		roleIDs := make([]int, 0, len(roles))
		for _, roleCode := range roles {
			role := rm.rbac.GetRoleByCode(roleCode)
			if role != nil {
				roleIDs = append(roleIDs, role.ID)
			}
		}

		for _, roleID := range roleIDs {
			if rm.rbac.HasResourceAction(roleID, resource, action) {
				c.Next()
				return
			}
		}

		response.Forbidden(c, "Insufficient permissions")
		c.Abort()
	}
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

// IsManager checks if user is manager or admin
func IsManager(c *gin.Context) bool {
	roles := GetRoles(c)
	for _, role := range roles {
		if role == "admin" || role == "manager" {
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