package organization

import (
	"strconv"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// Handler handles department HTTP requests
type Handler struct {
	service *Service
}

// NewHandler creates a new department handler
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Create handles POST /departments
func (h *Handler) Create(c *gin.Context) {
	var req CreateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	dept, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, dept)
}

// Get handles GET /departments/:id
func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	dept, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, dept)
}

// List handles GET /departments
func (h *Handler) List(c *gin.Context) {
	filter := &DepartmentFilter{
		Name:     c.Query("name"),
		Page:     1,
		PageSize: 20,
	}

	if page, err := strconv.Atoi(c.Query("page")); err == nil && page > 0 {
		filter.Page = page
	}
	if pageSize, err := strconv.Atoi(c.Query("page_size")); err == nil && pageSize > 0 {
		filter.PageSize = pageSize
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)
	if parentID := c.Query("parent_id"); parentID != "" {
		if id, err := strconv.Atoi(parentID); err == nil {
			filter.ParentID = &id
		}
	}
	if wecomID := c.Query("wecom_id"); wecomID != "" {
		if id, err := strconv.Atoi(wecomID); err == nil {
			filter.WeComID = id
		}
	}

	result, err := h.service.List(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

// Tree handles GET /departments/tree
func (h *Handler) Tree(c *gin.Context) {
	departments, err := h.service.GetTree(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, &DepartmentTreeResponse{Departments: departments})
}

// Update handles PUT /departments/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req UpdateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	dept, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, dept)
}

// Move handles PUT /departments/:id/move
func (h *Handler) Move(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req MoveDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	dept, err := h.service.Move(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, dept)
}

// Delete handles DELETE /departments/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	// ?move_to=<id>: where the department's people (and WeCom mappings) go, when it has any
	var moveTo *int
	if q := c.Query("move_to"); q != "" {
		v, err := strconv.Atoi(q)
		if err != nil {
			response.Error(c, apperrors.Param("move_to"))
			return
		}
		moveTo = &v
	}

	if err := h.service.Delete(c.Request.Context(), id, moveTo); err != nil {
		// DEPARTMENT_IN_USE is a 409 with the facts, so the screen can ask where to move them
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Usage handles GET /departments/:id/usage: what still points at the department.
func (h *Handler) Usage(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	u, err := h.service.Usage(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, u)
}

// Reorder handles PUT /departments/reorder
func (h *Handler) Reorder(c *gin.Context) {
	var req ReorderDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if len(req.Items) == 0 {
		response.Error(c, apperrors.ReorderNoItems)
		return
	}

	if err := h.service.Reorder(c.Request.Context(), req.Items); err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, nil)
}

// Import handles POST /departments/import
func (h *Handler) Import(c *gin.Context) {
	var req ImportDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if len(req.Rows) == 0 {
		response.Error(c, apperrors.ImportNoRows)
		return
	}

	result, err := h.service.Import(c.Request.Context(), &req, req.Overwrite)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}