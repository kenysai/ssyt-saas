package auth

import (
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// RBACMiddleware provides role-based access control middleware
type RBACMiddleware struct {
	rbac *RBACManager
}

// NewRBACMiddleware creates a new RBAC middleware
func NewRBACMiddleware(rbac *RBACManager) *RBACMiddleware {
	return &RBACMiddleware{rbac: rbac}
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