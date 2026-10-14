package company

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reads open to any authenticated user; writes need config:edit.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	edit := rbacMiddleware.RequireDBPermission("config:edit")
	g := r.Group("/companies")
	{
		g.GET("", h.List)
		g.POST("", edit, h.Create)
		g.PUT("/:id", edit, h.Update)
		g.DELETE("/:id", edit, h.Delete)
	}
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrDuplicateName), errors.Is(err, ErrHasEmployees), errors.Is(err, ErrHasWorkplaces), errors.Is(err, ErrIsSyncedCompany):
		response.Conflict(c, err.Error())
	case errors.Is(err, ErrNameRequired), errors.Is(err, ErrInvalidName), errors.Is(err, ErrInvalidPrefix),
		errors.Is(err, ErrInvalidWidth), errors.Is(err, ErrInvalidNext):
		response.BadRequest(c, err.Error())
	default:
		zap.L().Error("company request failed", zap.Error(err))
		response.InternalError(c, "Internal error")
	}
}

func (h *Handler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) Create(c *gin.Context) {
	var req SaveCompanyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req SaveCompanyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}
