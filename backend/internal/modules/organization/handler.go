package organization

import (
	"errors"
	"strconv"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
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
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	dept, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		switch err {
		case ErrDepartmentNameRequired:
			response.BadRequest(c, err.Error())
		case ErrDepartmentNotFound:
			response.NotFound(c, "Parent department not found")
		default:
			response.InternalError(c, "Failed to create department")
		}
		return
	}

	response.Created(c, dept)
}

// Get handles GET /departments/:id
func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid department ID")
		return
	}

	dept, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		switch err {
		case ErrDepartmentNotFound:
			response.NotFound(c, "Department not found")
		default:
			response.InternalError(c, "Failed to get department")
		}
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
		response.InternalError(c, "Failed to list departments")
		return
	}

	response.OK(c, result)
}

// Tree handles GET /departments/tree
func (h *Handler) Tree(c *gin.Context) {
	departments, err := h.service.GetTree(c.Request.Context())
	if err != nil {
		zap.L().Error("failed to get department tree", zap.Error(err))
		response.InternalError(c, "Failed to get department tree")
		return
	}

	response.OK(c, &DepartmentTreeResponse{Departments: departments})
}

// Update handles PUT /departments/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid department ID")
		return
	}

	var req UpdateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	dept, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		switch err {
		case ErrDepartmentNotFound:
			response.NotFound(c, "Department not found")
		case ErrDepartmentCycle:
			response.BadRequest(c, "Cannot create cycle in department hierarchy")
		default:
			response.InternalError(c, "Failed to update department")
		}
		return
	}

	response.OK(c, dept)
}

// Move handles PUT /departments/:id/move
func (h *Handler) Move(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid department ID")
		return
	}
	var req MoveDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	dept, err := h.service.Move(c.Request.Context(), id, &req)
	if err != nil {
		switch err {
		case ErrDepartmentNotFound:
			response.NotFound(c, "Department not found")
		case ErrDepartmentCycle:
			response.BadRequest(c, "Cannot move a department under itself or one of its own sub-departments")
		default:
			response.InternalError(c, "Failed to move department")
		}
		return
	}
	response.OK(c, dept)
}

// Delete handles DELETE /departments/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid department ID")
		return
	}

	// ?move_to=<id>: where the department's people (and WeCom mappings) go, when it has any
	var moveTo *int
	if q := c.Query("move_to"); q != "" {
		v, err := strconv.Atoi(q)
		if err != nil {
			response.BadRequest(c, "Invalid move_to")
			return
		}
		moveTo = &v
	}

	if err := h.service.Delete(c.Request.Context(), id, moveTo); err != nil {
		var inUse *DepartmentInUseError
		switch {
		case errors.As(err, &inUse):
			// 409 with the facts, so the screen can ask where to move them
			response.AppError(c, &apperrors.AppError{
				Code: apperrors.ErrConflict, Message: err.Error(),
				Details: map[string]string{
					"reason":        "department_in_use",
					"member_count":  strconv.Itoa(inUse.Usage.Members),
					"mapping_count": strconv.Itoa(inUse.Usage.Mappings),
				},
			})
		case err == ErrDepartmentNotFound:
			response.NotFound(c, "Department not found")
		case err == ErrDepartmentHasChildren:
			response.BadRequest(c, "Cannot delete department with children")
		case err == ErrBadMergeTarget:
			response.BadRequest(c, err.Error())
		default:
			response.InternalError(c, "Failed to delete department")
		}
		return
	}

	response.NoContent(c)
}

// Usage handles GET /departments/:id/usage: what still points at the department.
func (h *Handler) Usage(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid department ID")
		return
	}
	u, err := h.service.Usage(c.Request.Context(), id)
	if err != nil {
		if err == ErrDepartmentNotFound {
			response.NotFound(c, "Department not found")
		} else {
			response.InternalError(c, "Failed to read the department's usage")
		}
		return
	}
	response.OK(c, u)
}

// Reorder handles PUT /departments/reorder
func (h *Handler) Reorder(c *gin.Context) {
	var req ReorderDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if len(req.Items) == 0 {
		response.BadRequest(c, "No items to reorder")
		return
	}

	if err := h.service.Reorder(c.Request.Context(), req.Items); err != nil {
		switch err {
		case ErrDepartmentNotFound:
			response.NotFound(c, "One or more departments not found")
		default:
			response.InternalError(c, "Failed to reorder departments")
		}
		return
	}

	response.OK(c, nil)
}

// Import handles POST /departments/import
func (h *Handler) Import(c *gin.Context) {
	var req ImportDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.Rows) == 0 {
		response.BadRequest(c, "No rows provided")
		return
	}

	result, err := h.service.Import(c.Request.Context(), &req, req.Overwrite)
	if err != nil {
		response.InternalError(c, "Import failed")
		return
	}

	response.OK(c, result)
}