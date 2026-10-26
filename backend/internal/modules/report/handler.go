package report

import (
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
)

type Handler struct {
	service *Service
	log     *zap.Logger
	store   *ExportStore
	rr      *RecruitReports // the recruitment reports; nil until WithRecruit
}

// WithExport enables the download route's dependency.
func (h *Handler) WithExport(store *ExportStore) *Handler {
	h.store = store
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
		// The dashboard and the trend also follow the data scope: a department-scoped request counts only its people.
		g.GET("/dashboard", auth.ScopeContext(), dashboard, h.GetDashboard)
		g.GET("/monthly-trend", auth.ScopeContext(), dashboard, h.GetMonthlyTrend)
		// The employee allocation report (and an export of it) follows the request's data scope: a department-scoped
		// request gets only its own department's people. The other reports are company-wide for now.
		g.GET("/employee-allocation", auth.ScopeContext(), reports, h.GetEmployeeAllocation)
		g.GET("/project-summary", reports, h.GetProjectSummary)
		g.GET("/department-summary", reports, h.GetDepartmentSummary)
		g.GET("/bench-overload", auth.ScopeContext(), reports, h.GetBenchOverload)
		g.GET("/client-manmonth", auth.ScopeContext(), reports, h.GetClientManmonth)
		g.GET("/headcount-structure", auth.ScopeContext(), reports, h.GetHeadcountStructure)
		g.GET("/certification-coverage", auth.ScopeContext(), reports, h.GetCertificationCoverage)
		g.GET("/project-churn", auth.ScopeContext(), reports, h.GetProjectChurn)
		g.POST("/export", auth.ScopeContext(), reports, h.Export)
		g.GET("/download", reports, h.Download)
	}
	h.registerRecruitRoutes(r, rbac)
}

// intQuery parses an optional integer query param; ok=false means a 400 was written.
func intQuery(c *gin.Context, key string, def int) (int, bool) {
	v := c.Query(key)
	if v == "" {
		return def, true
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		response.Error(c, apperrors.Param(key))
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

func (h *Handler) GetDashboard(c *gin.Context) {
	res, err := h.service.GetDashboard(c.Request.Context())
	if err != nil {
		response.Error(c, err)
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
		response.Error(c, err)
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
		response.Error(c, err)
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
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetMonthlyTrend(c *gin.Context) {
	metric := c.Query("metric")
	if metric == "" {
		response.Error(c, apperrors.Param("metric"))
		return
	}
	res, err := h.service.GetMonthlyTrend(c.Request.Context(), metric, c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetBenchOverload(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	deptID, ok := intQuery(c, "department_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetBenchOverload(c.Request.Context(), &BenchOverloadFilter{
		Month: c.Query("month"), StartMonth: c.Query("start_month"), EndMonth: c.Query("end_month"),
		DepartmentID: deptID, Category: c.Query("category"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetClientManmonth(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	clientID, ok := intQuery(c, "client_id", 0)
	if !ok {
		return
	}
	projectID, ok := intQuery(c, "project_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetClientManmonth(c.Request.Context(), &ClientManmonthFilter{
		Month: c.Query("month"), StartMonth: c.Query("start_month"), EndMonth: c.Query("end_month"),
		ClientID: clientID, ProjectID: projectID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetHeadcountStructure(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	deptID, ok := intQuery(c, "department_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetHeadcountStructure(c.Request.Context(), &HeadcountStructureFilter{
		Month: c.Query("month"), StartMonth: c.Query("start_month"), EndMonth: c.Query("end_month"),
		DepartmentID: deptID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetCertificationCoverage(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	clientID, ok := intQuery(c, "client_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetCertificationCoverage(c.Request.Context(), &CertificationCoverageFilter{
		ClientID: clientID, Status: c.Query("status"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) GetProjectChurn(c *gin.Context) {
	page, pageSize, ok := pageParams(c)
	if !ok {
		return
	}
	clientID, ok := intQuery(c, "client_id", 0)
	if !ok {
		return
	}
	res, err := h.service.GetProjectChurn(c.Request.Context(), &ProjectChurnFilter{
		Month: c.Query("month"), StartMonth: c.Query("start_month"), EndMonth: c.Query("end_month"),
		ClientID: clientID, Status: c.Query("status"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) Export(c *gin.Context) {
	var req ExportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.ReportType == "" {
		response.Error(c, apperrors.Required("report_type"))
		return
	}
	res, err := h.service.Export(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

// Download serves a previously exported file; the name is resolved by ExportStore.Open only.
func (h *Handler) Download(c *gin.Context) {
	if h.store == nil {
		response.Error(c, ErrExportNotFound)
		return
	}
	path, err := h.store.Open(c.Query("name"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.FileAttachment(path, filepath.Base(path))
}
