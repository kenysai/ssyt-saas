package assignmentlog

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reading the history takes allocation:view (what it shows is what that permission already
// shows), adding a remark allocation:edit. Both follow the department scope of the allocation module.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("allocation:view")
	edit := rbac.RequireDBPermission("allocation:edit")
	g := r.Group("/allocations/changes", auth.ScopeContext())
	{
		g.GET("", view, h.List)
		g.POST("/remarks", edit, h.AddRemark)
	}
}

func (h *Handler) List(c *gin.Context) {
	q := c.Query
	page, _ := strconv.Atoi(q("page"))
	pageSize, _ := strconv.Atoi(q("page_size"))
	res, err := h.service.List(c.Request.Context(), ListParams{
		Project: q("project"), Employee: q("employee"), Operator: q("operator"), Remark: q("remark"),
		ProjectID: q("project_id"), EmployeeID: q("employee_id"), Action: q("action"),
		StartDate: q("start_date"), EndDate: q("end_date"), HasRemark: q("has_remark"), Source: q("source"),
		Sort: q("sort"), Order: q("order"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) AddRemark(c *gin.Context) {
	var req AddRemarkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.EmployeeID < 1 {
		response.BadRequest(c, "employee_id is required")
		return
	}
	item, err := h.service.AddRemark(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}
	response.Created(c, item)
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidParam), errors.Is(err, ErrRemarkRequired), errors.Is(err, ErrRemarkTooLong), errors.Is(err, ErrAssignmentMismatch):
		response.BadRequest(c, err.Error())
	// Each "not found" has its own code, so the screen can say which of the three it was.
	case errors.Is(err, ErrEmployeeNotFound):
		response.Fail(c, http.StatusNotFound, "ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrProjectNotFound):
		response.Fail(c, http.StatusNotFound, "ALLOCATION_CHANGE_PROJECT_NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrAssignmentNotFound):
		response.Fail(c, http.StatusNotFound, "ALLOCATION_CHANGE_ASSIGNMENT_NOT_FOUND", err.Error(), nil)
	default:
		response.Error(c, err)
	}
}
