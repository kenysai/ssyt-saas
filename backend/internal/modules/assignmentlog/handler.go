package assignmentlog

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) AddRemark(c *gin.Context) {
	var req AddRemarkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.EmployeeID < 1 {
		response.Error(c, apperrors.Required("employee_id"))
		return
	}
	item, err := h.service.AddRemark(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, item)
}
