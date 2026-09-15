package auth

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	service *Service
}

func NewUserHandler(service *Service) *UserHandler {
	return &UserHandler{service: service}
}

func (h *UserHandler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *RBACMiddleware) {
	users := r.Group("/users")
	users.Use(rbacMiddleware.RequireRole("admin"))
	{
		users.GET("", h.ListUsers)
		users.POST("", h.CreateUser)
		users.GET("/:id", h.GetUser)
		users.PUT("/:id", h.UpdateUser)
		users.DELETE("/:id", h.DeleteUser)
		users.PUT("/:id/roles", h.SetUserRoles)
		users.GET("/:id/menus", h.GetUserMenus)
		users.GET("/:id/permissions", h.GetUserPermissions)
	}

	roles := r.Group("/roles")
	roles.Use(rbacMiddleware.RequireRole("admin"))
	{
		roles.GET("", h.ListRoles)
		roles.POST("", h.CreateRole)
		roles.GET("/:id", h.GetRole)
		roles.PUT("/:id", h.UpdateRole)
		roles.DELETE("/:id", h.DeleteRole)
		roles.GET("/:id/permissions", h.GetRolePermissions)
		roles.PUT("/:id/permissions", h.SetRolePermissions)
	}

	perms := r.Group("/permissions")
	perms.Use(rbacMiddleware.RequireRole("admin"))
	{
		perms.GET("", h.ListPermissions)
	}
}

// User handlers

func (h *UserHandler) ListUsers(c *gin.Context) {
	var req UserListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	result, err := h.service.ListUsers(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

func (h *UserHandler) GetUser(c *gin.Context) {
	id := c.Param("id")

	user, err := h.service.GetUser(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, user)
}

func (h *UserHandler) CreateUser(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	user, err := h.service.CreateUser(c.Request.Context(), &req, GetUserID(c))
	if err != nil {
		switch err {
		case ErrUsernameExists, ErrUserAlreadyExists:
			response.Conflict(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.Created(c, user)
}

func (h *UserHandler) UpdateUser(c *gin.Context) {
	id := c.Param("id")

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	user, err := h.service.UpdateUser(c.Request.Context(), id, &req, GetUserID(c))
	if err != nil {
		switch err {
		case ErrUserNotFound:
			response.NotFound(c, err.Error())
		case ErrInvalidStatus:
			response.BadRequest(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.OK(c, user)
}

func (h *UserHandler) DeleteUser(c *gin.Context) {
	id := c.Param("id")

	err := h.service.DeleteUser(c.Request.Context(), id, GetUserID(c))
	if err != nil {
		switch err {
		case ErrUserNotFound:
			response.NotFound(c, err.Error())
		case ErrCannotDeleteSelf:
			response.Forbidden(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.NoContent(c)
}

func (h *UserHandler) SetUserRoles(c *gin.Context) {
	userID := c.Param("id")

	var req SetUserRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// assigned_by records who made the change; the dev/mock token has no
	// users row, so the repository falls back to NULL for that case.
	assignedBy := GetUserID(c)

	err := h.service.SetUserRoles(c.Request.Context(), userID, req.RoleIDs, assignedBy)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *UserHandler) GetUserMenus(c *gin.Context) {
	userID := c.Param("id")

	menus, err := h.service.GetUserMenus(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, menus)
}

func (h *UserHandler) GetUserPermissions(c *gin.Context) {
	userID := c.Param("id")

	perms, err := h.service.GetUserPermissions(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, perms)
}

// Role handlers

func (h *UserHandler) ListRoles(c *gin.Context) {
	result, err := h.service.ListRoles(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

func (h *UserHandler) GetRole(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid role id")
		return
	}

	role, err := h.service.GetRole(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, role)
}

func (h *UserHandler) CreateRole(c *gin.Context) {
	var req CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	role, err := h.service.CreateRole(c.Request.Context(), &req, GetUserID(c))
	if err != nil {
		if err == ErrRoleCodeExists {
			response.Conflict(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, role)
}

func (h *UserHandler) UpdateRole(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid role id")
		return
	}

	var req UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	role, err := h.service.UpdateRole(c.Request.Context(), id, &req, GetUserID(c))
	if err != nil {
		switch err {
		case ErrRoleNotFound:
			response.NotFound(c, err.Error())
		case ErrInvalidDataScope:
			response.BadRequest(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.OK(c, role)
}

func (h *UserHandler) DeleteRole(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid role id")
		return
	}

	err = h.service.DeleteRole(c.Request.Context(), id, GetUserID(c))
	if err != nil {
		switch err {
		case ErrRoleNotFound:
			response.NotFound(c, err.Error())
		case ErrRoleIsSystem:
			response.Forbidden(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.NoContent(c)
}

func (h *UserHandler) ListPermissions(c *gin.Context) {
	result, err := h.service.ListPermissions(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *UserHandler) GetRolePermissions(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid role id")
		return
	}
	codes, err := h.service.GetRolePermissions(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"permission_codes": codes})
}

func (h *UserHandler) SetRolePermissions(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid role id")
		return
	}
	var req SetRolePermissionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if err := h.service.SetRolePermissions(c.Request.Context(), id, &req, GetUserID(c)); err != nil {
		if err == ErrRoleNotFound {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}
