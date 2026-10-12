package report

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
)

type Handler struct {
	service *Service
	log     *zap.Logger
	store   *ExportStore
	insight *InsightService
}

// WithExport enables the download and AI-summary routes' dependencies.
func (h *Handler) WithExport(store *ExportStore, insight *InsightService) *Handler {
	h.store = store
	h.insight = insight
	return h
}

func NewHandler(service *Service, log *zap.Logger) *Handler {
	if log == nil {
		log = zap.NewNop()
	}
	return &Handler{service: service, log: log}
}

// RegisterRoutes registers the report routes under /reports.
// Reports need report:view; the dashboard and monthly trend also accept dashboard:view (admin passes every
// check). Export, download and the AI summary stream need report:view.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	reports := rbac.RequireDBPermission("report:view")
	dashboard := rbac.RequireAnyDBPermission("dashboard:view", "report:view")

	g := r.Group("/reports")
	{
		g.GET("/dashboard", dashboard, h.GetDashboard)
		g.GET("/monthly-trend", dashboard, h.GetMonthlyTrend)
		// The employee allocation report (and an export of it) follows the request's data scope: a department-scoped
		// request gets only its own department's people. The other reports are company-wide for now.
		g.GET("/employee-allocation", auth.ScopeContext(), reports, h.GetEmployeeAllocation)
		g.GET("/project-summary", reports, h.GetProjectSummary)
		g.GET("/department-summary", reports, h.GetDepartmentSummary)
		g.GET("/recruitment-funnel", reports, h.GetRecruitmentFunnel)
		g.GET("/recruitment-funnel/ai-summary-stream", reports, h.StreamFunnelAISummary)
		g.POST("/export", auth.ScopeContext(), reports, h.Export)
		g.GET("/download", reports, h.Download)
	}
}

// intQuery parses an optional integer query param; ok=false means a 400 was written.
func intQuery(c *gin.Context, key string, def int) (int, bool) {
	v := c.Query(key)
	if v == "" {
		return def, true
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		response.BadRequest(c, key+" must be an integer")
		return 0, false
	}
	return n, true
}

// pageParams reads page/page_size; page_size is clamped to MaxPageSize (100).
func pageParams(c *gin.Context) (page, pageSize int, ok bool) {
	if page, ok = intQuery(c, "page", 1); !ok {
		return
	}
	if pageSize, ok = intQuery(c, "page_size", defaultPageSize); !ok {
		return
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return page, pageSize, true
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, allocation.ErrMonthRequired), errors.Is(err, allocation.ErrMonthFormat),
		errors.Is(err, allocation.ErrRangeRequired), errors.Is(err, allocation.ErrRangeFormat),
		errors.Is(err, allocation.ErrRangeOrder), errors.Is(err, allocation.ErrRangeTooLong),
		errors.Is(err, ErrInvalidMetric), errors.Is(err, ErrUnknownReportType), errors.Is(err, ErrUnsupportedFormat):
		response.BadRequest(c, err.Error())
	default:
		h.log.Error("report request failed", zap.String("path", c.FullPath()), zap.Error(err))
		response.InternalError(c, "failed to generate report")
	}
}

func (h *Handler) GetDashboard(c *gin.Context) {
	res, err := h.service.GetDashboard(c.Request.Context())
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetEmployeeAllocation(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	deptID, ok := intQuery(c, "department_id", 0)
	if !ok {
		return
	}
	empID, ok := intQuery(c, "employee_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetEmployeeAllocation(c.Request.Context(), &EmployeeAllocationFilter{
		Month: c.Query("month"), StartMonth: c.Query("start_month"), EndMonth: c.Query("end_month"),
		DepartmentID: deptID, EmployeeID: empID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetProjectSummary(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	clientID, ok := intQuery(c, "client_id", 0)
	if !ok {
		return
	}
	ownerID, ok := intQuery(c, "owner_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetProjectSummary(c.Request.Context(), &ProjectSummaryFilter{
		Status: c.Query("status"), ClientID: clientID, OwnerID: ownerID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetDepartmentSummary(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	res, err := h.service.GetDepartmentSummary(c.Request.Context(), page, pageSize)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetRecruitmentFunnel(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	deptID, ok := intQuery(c, "department_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetRecruitmentFunnel(c.Request.Context(), &RecruitmentFunnelFilter{
		DepartmentID: deptID, Status: c.Query("status"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetMonthlyTrend(c *gin.Context) {
	metric := c.Query("metric")
	if metric == "" {
		response.BadRequest(c, "metric is required")
		return
	}
	res, err := h.service.GetMonthlyTrend(c.Request.Context(), metric, c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) Export(c *gin.Context) {
	var req ExportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	if req.ReportType == "" {
		response.BadRequest(c, "report_type is required")
		return
	}
	res, err := h.service.Export(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.OK(c, res)
}

// Download serves a previously exported file; the name is resolved by ExportStore.Open only.
func (h *Handler) Download(c *gin.Context) {
	if h.store == nil {
		response.NotFound(c, "file not found")
		return
	}
	path, err := h.store.Open(c.Query("name"))
	if err != nil {
		response.NotFound(c, "file not found")
		return
	}
	c.FileAttachment(path, filepath.Base(path))
}

// StreamFunnelAISummary streams the recruitment funnel AI summary as SSE (data: {json}\n\n).
func (h *Handler) StreamFunnelAISummary(c *gin.Context) {
	deptID, ok := intQuery(c, "department_id", 0)
	if !ok {
		return
	}
	status := c.Query("status")
	ctx := c.Request.Context()
	items, err := h.service.FunnelInsightInputs(ctx, deptID, status)
	if err != nil {
		h.handleError(c, err)
		return
	}
	insight := h.insight
	if insight == nil {
		insight = NewInsightService(nil)
	}

	hdr := c.Writer.Header()
	hdr.Set("Content-Type", "text/event-stream")
	hdr.Set("Cache-Control", "no-cache")
	hdr.Set("X-Accel-Buffering", "no")
	hdr.Set("Connection", "keep-alive")
	c.Status(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)
	emit := func(ev InsightEvent) {
		b, err := json.Marshal(ev)
		if err != nil {
			return
		}
		if _, err := c.Writer.Write([]byte("data: " + string(b) + "\n\n")); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
	if err := insight.StreamFunnelSummary(ctx, items, status, emit); err != nil && ctx.Err() == nil {
		h.log.Error("funnel ai summary stream failed", zap.Error(err))
		emit(InsightEvent{Stage: "error", Text: "生成摘要失败"})
	}
}
