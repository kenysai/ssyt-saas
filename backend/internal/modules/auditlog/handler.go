package auditlog

import (
	"errors"
	"net/http"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: everything needs audit:view (administrators by default, grantable in the role editor).
// There is no route that creates, changes or deletes an event. Viewing is itself audited by the global
// audit middleware (a read of audit/events; the CSV is an export).
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("audit:view")
	g := r.Group("/audit")
	{
		g.GET("/events", view, h.List)
		g.GET("/events/:id", view, h.Get)
		g.GET("/export", view, h.Export)
		g.GET("/status", view, h.Status)
	}
}

func rawFilter(c *gin.Context) RawFilter {
	q := c.Query
	return RawFilter{From: q("from"), To: q("to"), User: q("user"), Category: q("category"), Action: q("action"),
		Resource: q("resource"), Outcome: q("outcome"), IP: q("ip"), Q: q("q"), Cursor: q("cursor"), PageSize: q("page_size")}
}

func (h *Handler) List(c *gin.Context) {
	res, err := h.service.List(c.Request.Context(), rawFilter(c))
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) Get(c *gin.Context) {
	e, err := h.service.Get(c.Request.Context(), c.Param("id"), c.Query("occurred_at"))
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, e)
}

func (h *Handler) Status(c *gin.Context) {
	st, err := h.service.Status(c.Request.Context())
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, st)
}

// Export streams a CSV of the filtered events, at most 50000 rows; X-Audit-Truncated: true says it was cut.
func (h *Handler) Export(c *gin.Context) {
	f, truncated, err := h.service.ExportPlan(c.Request.Context(), rawFilter(c))
	if err != nil {
		handleError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="audit-events.csv"`)
	c.Header("Access-Control-Expose-Headers", "X-Audit-Truncated, Content-Disposition")
	if truncated {
		c.Header("X-Audit-Truncated", "true")
	}
	c.Status(http.StatusOK)
	if _, err := h.service.WriteCSV(c.Request.Context(), c.Writer, f); err != nil {
		// The status line is already out; all we can do is stop and say so.
		zap.L().Error("audit export aborted", zap.Error(err))
	}
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidParam):
		response.BadRequest(c, err.Error())
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, err.Error())
	default:
		zap.L().Error("audit viewer failed", zap.Error(err))
		response.InternalError(c, "failed to read the audit log")
	}
}
