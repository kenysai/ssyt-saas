package tech_stack_config

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registers routes. Reads stay open to any authenticated user
// (used as pickers); writes require config:edit.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	edit := rbacMiddleware.RequireDBPermission("config:edit")

	g := r.Group("/tech-stack-configs")
	{
		g.GET("", h.List)
		g.GET("/active", h.ListActive)
		g.POST("", edit, h.Create)
		g.POST("/import", edit, h.Import)
		g.PUT("/reorder", edit, h.Reorder)
		g.PUT("/:id", edit, h.Update)
		g.DELETE("/:id", edit, h.Delete)
	}
}

func (h *Handler) List(c *gin.Context) {
	result, err := h.service.List(c.Request.Context(), false)
	if err != nil {
		response.InternalError(c, "Failed to list tech stack configs")
		return
	}
	response.OK(c, result)
}

func (h *Handler) ListActive(c *gin.Context) {
	result, err := h.service.List(c.Request.Context(), true)
	if err != nil {
		response.InternalError(c, "Failed to list active tech stack configs")
		return
	}
	response.OK(c, result.Items)
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cfg, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, ErrNameExists) {
			response.Conflict(c, err.Error())
			return
		}
		response.InternalError(c, "Failed to create tech stack config")
		return
	}
	response.Created(c, cfg)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cfg, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		if errors.Is(err, ErrNameExists) {
			response.Conflict(c, err.Error())
			return
		}
		response.InternalError(c, "Failed to update tech stack config")
		return
	}
	response.OK(c, cfg)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		response.InternalError(c, "Failed to delete tech stack config")
		return
	}
	response.OK(c, nil)
}

func (h *Handler) Reorder(c *gin.Context) {
	var req ReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if err := h.service.Reorder(c.Request.Context(), req.Items); err != nil {
		response.InternalError(c, "Failed to reorder tech stack configs")
		return
	}
	response.OK(c, nil)
}

func (h *Handler) Import(c *gin.Context) {
	var req ImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.Rows) == 0 {
		response.BadRequest(c, "No rows provided")
		return
	}
	result, err := h.service.Import(c.Request.Context(), &req)
	if err != nil {
		response.InternalError(c, "Import failed")
		return
	}
	response.OK(c, result)
}
