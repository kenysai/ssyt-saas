package position_config

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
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

	positions := r.Group("/position-configs")
	{
		positions.GET("", h.List)
		positions.GET("/active", h.GetActivePositions)
		positions.PUT("/reorder", edit, h.Reorder)
		positions.POST("/import", edit, h.Import)
		positions.GET("/:id", h.Get)
		positions.POST("", edit, h.Create)
		positions.PUT("/:id", edit, h.Update)
		positions.DELETE("/:id", edit, h.Delete)
	}
}

// Create creates a new position config
func (h *Handler) Create(c *gin.Context) {
	var req CreatePositionConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	config, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, ErrPositionNameExists) {
			response.Conflict(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, config)
}

// Get gets a position config by ID
func (h *Handler) Get(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	config, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	if config == nil {
		response.NotFound(c, "position config not found")
		return
	}

	response.OK(c, config)
}

// List lists position configs
func (h *Handler) List(c *gin.Context) {
	filter := PositionConfigFilter{
		Category: c.Query("category"),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	// Parse is_active filter
	isActiveStr := c.Query("is_active")
	if isActiveStr != "" {
		isActive := isActiveStr == "true"
		filter.IsActive = &isActive
	}

	result, err := h.service.List(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

// GetActivePositions gets all active position configs
func (h *Handler) GetActivePositions(c *gin.Context) {
	configs, err := h.service.GetActivePositions(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, configs)
}

// Update updates a position config
func (h *Handler) Update(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdatePositionConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	config, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		if errors.Is(err, ErrPositionNameExists) {
			response.Conflict(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, config)
}

// Delete deletes a position config
func (h *Handler) Delete(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.Delete(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"message": "position config deleted"})
}

// Reorder handles PUT /position-configs/reorder
func (h *Handler) Reorder(c *gin.Context) {
	var req ReorderPositionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if len(req.Items) == 0 {
		response.BadRequest(c, "No items to reorder")
		return
	}

	if err := h.service.Reorder(c.Request.Context(), req.Items); err != nil {
		response.InternalError(c, "Failed to reorder positions")
		return
	}

	response.OK(c, nil)
}

// Import handles POST /position-configs/import
func (h *Handler) Import(c *gin.Context) {
	var req ImportPositionRequest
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

// Helper
func parseIntParam(c *gin.Context, key string, defaultVal int) int {
	val := c.Query(key)
	if val == "" {
		return defaultVal
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return i
}