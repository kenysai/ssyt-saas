package auth

import (
	"errors"
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type UserHandler struct {
	service     *Service
	invitations *InvitationService
	publicURL   string // base URL for activation links, e.g. https://app.example.com
}

func NewUserHandler(service *Service) *UserHandler {
	return &UserHandler{service: service}
}

// WithInvitations enables activation links. publicURL is the address people open in
// their browser; without it the response carries the path only.
func (h *UserHandler) WithInvitations(inv *InvitationService, publicURL string) *UserHandler {
	h.invitations = inv
	h.publicURL = strings.TrimRight(publicURL, "/")
	return h
}

func (h *UserHandler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *RBACMiddleware) {
	users := r.Group("/users")
	users.Use(rbacMiddleware.RequireRole("admin"))
	{
		users.GET("", h.ListUsers)
		users.POST("", h.CreateUser)
		users.POST("/:id/invitation", h.CreateInvitation)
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

	// The sidebar's menus, which the role editor offers (see menus.go).
	menus := r.Group("/menus")
	menus.Use(rbacMiddleware.RequireRole("admin"))
	{
		menus.GET("", h.MenuList)
	}
}

// User handlers

// MenuList returns the sidebar's menus with the permissions each page needs, for the role editor.
func (h *UserHandler) MenuList(c *gin.Context) {
	response.OK(c, Menus)
}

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

// CreateInvitation issues an activation link for the account, replacing any earlier
// unused one. It is how a new person gets in and how someone who lost their device gets
// back in; either way the link is shown once and only its hash is kept.
func (h *UserHandler) CreateInvitation(c *gin.Context) {
	if h.invitations == nil {
		response.Error(c, errors.New("activation links are not available"))
		return
	}
	id := c.Param("id")
	actor := GetUserID(c)

	token, expires, err := h.invitations.Create(c.Request.Context(), id, actor)
	if err != nil {
		switch {
		case errors.Is(err, ErrUserNotFound):
			response.NotFound(c, err.Error())
		case errors.Is(err, ErrInvalidStatus):
			response.BadRequest(c, "the account is not active")
		default:
			response.Error(c, err)
		}
		return
	}
	zap.L().Info("activation link issued", zap.String("user_id", id), zap.String("by", actor))

	path := "/activate/" + token
	response.Created(c, gin.H{"url": h.publicURL + path, "path": path, "expires_at": expires})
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
		if errors.Is(err, ErrUnknownMenu) {
			response.BadRequest(c, err.Error())
			return
		}
		if err == ErrRoleCodeExists {
			response.Conflict(c, err.Error())
			return
		}
		if err == ErrInvalidRecruitDataScope {
			response.BadRequest(c, err.Error())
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
		if errors.Is(err, ErrUnknownMenu) {
			response.BadRequest(c, err.Error())
			return
		}
		switch err {
		case ErrRoleNotFound:
			response.NotFound(c, err.Error())
		case ErrInvalidDataScope, ErrInvalidRecruitDataScope:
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
