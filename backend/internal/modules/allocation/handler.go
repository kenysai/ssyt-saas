package allocation

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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

// RegisterRoutes registers allocation and certification routes: reads require
// allocation:view, all writes (including recalculate) require allocation:edit.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	view := rbacMiddleware.RequireDBPermission("allocation:view")
	edit := rbacMiddleware.RequireDBPermission("allocation:edit")
	withdraw := rbacMiddleware.RequireDBPermission("allocation:withdraw")

	// A department-scoped request sees only the employees of its departments and their assignments, adjustments and
	// allocation figures. (Certifications are not limited yet.)
	scoped := auth.ScopeContext()

	assignments := r.Group("/allocations/assignments", scoped)
	{
		assignments.GET("", view, h.ListAssignments)
		assignments.POST("", edit, h.JoinProject)
		assignments.GET("/:id", view, h.GetAssignment)
		assignments.PUT("/:id", edit, h.UpdateAssignment)
		assignments.POST("/:id/withdraw", withdraw, h.WithdrawAssignment)
		assignments.POST("/:id/leave", edit, h.LeaveProject)
		assignments.POST("/:id/transfer", edit, h.TransferAssignment)
	}

	adjustments := r.Group("/allocations/adjustments", scoped)
	{
		adjustments.GET("", view, h.ListAdjustments)
		adjustments.POST("", edit, h.CreateAdjustment)
		adjustments.POST("/:id/approve", edit, h.ApproveAdjustment)
	}

	// 项目认证路由
	certifications := r.Group("/certifications")
	{
		certifications.GET("", view, h.ListCertifications)
		certifications.POST("", edit, h.CreateCertification)
		certifications.GET("/:id", view, h.GetCertification)
		certifications.DELETE("/:id", edit, h.DeleteCertification)
	}

	// 客户认证路由
	clientCertifications := r.Group("/client-certifications")
	{
		clientCertifications.GET("", view, h.ListClientCertifications)
		clientCertifications.POST("", edit, h.CreateClientCertification)
		clientCertifications.GET("/:id", view, h.GetClientCertification)
		clientCertifications.PUT("/:id", edit, h.UpdateClientCertification)
		clientCertifications.DELETE("/:id", edit, h.DeleteClientCertification)
	}

	allocations := r.Group("/allocations", scoped)
	{
		allocations.GET("/monthly", view, h.GetMonthlyAllocations)
		allocations.GET("/validate", view, h.ValidateAllocations)
		allocations.GET("/employee/:employeeID", view, h.GetEmployeeAllocations)
		allocations.GET("/project/:projectID", view, h.GetProjectAllocations)
		allocations.GET("/unallocated", view, h.GetUnallocatedEmployees)
		allocations.GET("/anomalies", view, h.GetAllocationAnomalies)
		allocations.POST("/rebalance", edit, h.RebalanceEmployee)
		allocations.POST("/recalculate", edit, h.RecalculateAllocations)
		// 聚合查询：获取员工所有认证（客户认证 + 项目认证）
		allocations.GET("/certifications/employee/:employeeID", view, h.GetEmployeeAllCertifications)
	}
}

// Assignment handlers

func (h *Handler) JoinProject(c *gin.Context) {
	var req CreateAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.EmployeeID == 0 {
		response.BadRequest(c, "employee_id is required")
		return
	}
	if req.ProjectID == 0 {
		response.BadRequest(c, "project_id is required")
		return
	}
	if req.JoinDate == "" {
		response.BadRequest(c, "join_date is required")
		return
	}

	createdBy := auth.GetUserID(c)
	assignment, err := h.service.JoinProject(c.Request.Context(), &req, createdBy)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Created(c, assignment)
}

func (h *Handler) RebalanceEmployee(c *gin.Context) {
	var req RebalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.EmployeeID == 0 {
		response.BadRequest(c, "employee_id is required")
		return
	}

	assignments, err := h.service.RebalanceEmployee(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, assignments)
}

func (h *Handler) GetAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	assignment, err := h.service.GetAssignment(c.Request.Context(), id)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, assignment)
}

func (h *Handler) ListAssignments(c *gin.Context) {
	filter := &AssignmentFilter{
		Status:   AssignmentStatus(c.Query("status")),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	if employeeID := c.Query("employee_id"); employeeID != "" {
		if id, err := strconv.Atoi(employeeID); err == nil {
			filter.EmployeeID = &id
		}
	}
	if projectID := c.Query("project_id"); projectID != "" {
		if id, err := strconv.Atoi(projectID); err == nil {
			filter.ProjectID = &id
		}
	}

	resp, err := h.service.ListAssignments(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) UpdateAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	assignment, err := h.service.UpdateAssignment(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, assignment)
}

func (h *Handler) WithdrawAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req WithdrawAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	result, err := h.service.WithdrawAssignment(c.Request.Context(), id, req.Reason, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) LeaveProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req LeaveProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.LeaveDate == "" {
		response.BadRequest(c, "leave_date is required")
		return
	}

	assignment, err := h.service.LeaveProject(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, assignment)
}

// TransferAssignment moves a person to another project from a date (all of the share, or part of it).
func (h *Handler) TransferAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid assignment id")
		return
	}
	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.TargetProjectID == 0 || req.EffectiveDate == "" {
		response.BadRequest(c, "target_project_id and effective_date are required")
		return
	}
	result, err := h.service.TransferAssignment(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, result)
}

// Adjustment handlers

func (h *Handler) CreateAdjustment(c *gin.Context) {
	var req CreateAdjustmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.AssignmentID == 0 {
		response.BadRequest(c, "assignment_id is required")
		return
	}
	if req.Month == "" {
		response.BadRequest(c, "month is required")
		return
	}
	if req.Reason == "" {
		response.BadRequest(c, "reason is required")
		return
	}

	createdBy := auth.GetUserID(c)
	adjustment, err := h.service.CreateAdjustment(c.Request.Context(), &req, createdBy)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Created(c, adjustment)
}

func (h *Handler) ListAdjustments(c *gin.Context) {
	var employeeID *int
	if eid := c.Query("employee_id"); eid != "" {
		if id, err := strconv.Atoi(eid); err == nil {
			employeeID = &id
		}
	}
	month := c.Query("month")

	adjustments, err := h.service.ListAdjustments(c.Request.Context(), employeeID, month)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, adjustments)
}

func (h *Handler) ApproveAdjustment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	if auth.GetUserID(c) == "" {
		response.Unauthorized(c, "unauthorized")
		return
	}

	// approved_by points at an employee, not at a user: an account without an employee (the dev admin) approves
	// with it empty.
	var approvedBy *int
	if eid := auth.GetEmployeeID(c); eid > 0 {
		approvedBy = &eid
	}
	err = h.service.ApproveAdjustment(c.Request.Context(), id, approvedBy, auth.GetUserID(c))
	if err != nil {
		handleError(c, err)
		return
	}

	response.NoContent(c)
}

// Allocation handlers

func (h *Handler) GetMonthlyAllocations(c *gin.Context) {
	months, err := parseMonthRange(c.Query("month"), c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		handleError(c, err)
		return
	}

	allocations, err := h.service.GetMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, allocations)
}

func (h *Handler) GetEmployeeAllocations(c *gin.Context) {
	employeeID, err := strconv.Atoi(c.Param("employeeID"))
	if err != nil {
		response.BadRequest(c, "invalid employee_id")
		return
	}

	month := c.Query("month")
	if month == "" {
		response.BadRequest(c, "month is required (YYYY-MM format)")
		return
	}

	allocation, err := h.service.GetEmployeeAllocations(c.Request.Context(), employeeID, month)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, allocation)
}

func (h *Handler) GetProjectAllocations(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("projectID"))
	if err != nil {
		response.BadRequest(c, "invalid project_id")
		return
	}

	month := c.Query("month")
	if month == "" {
		response.BadRequest(c, "month is required (YYYY-MM format)")
		return
	}

	allocations, err := h.service.GetProjectAllocations(c.Request.Context(), projectID, month)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, allocations)
}

func (h *Handler) GetUnallocatedEmployees(c *gin.Context) {
	month := c.Query("month")
	if month == "" {
		response.BadRequest(c, "month is required (YYYY-MM format)")
		return
	}

	employees, err := h.service.GetUnallocatedEmployees(c.Request.Context(), month)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, gin.H{"employees": employees})
}

func (h *Handler) GetAllocationAnomalies(c *gin.Context) {
	months, err := parseMonthRange(c.Query("month"), c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		handleError(c, err)
		return
	}

	result, err := h.service.ValidateMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, result)
}

func (h *Handler) ValidateAllocations(c *gin.Context) {
	months, err := parseMonthRange(c.Query("month"), c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		handleError(c, err)
		return
	}

	result, err := h.service.ValidateMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, result)
}

func (h *Handler) RecalculateAllocations(c *gin.Context) {
	var req struct {
		Month      string `json:"month"`
		StartMonth string `json:"start_month"`
		EndMonth   string `json:"end_month"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	months, err := parseMonthRange(req.Month, req.StartMonth, req.EndMonth)
	if err != nil {
		handleError(c, err)
		return
	}

	err = h.service.RecalculateMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, gin.H{"message": "recalculation completed"})
}

// Certification handlers

func (h *Handler) CreateCertification(c *gin.Context) {
	var req CreateCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request")
		return
	}

	cert, err := h.service.CreateCertification(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Created(c, cert)
}

func (h *Handler) ListCertifications(c *gin.Context) {
	employeeID := parseIntParam(c, "employee_id", 0)
	projectID := parseIntParam(c, "project_id", 0)

	var certs []*EmployeeProjectCertification
	var err error

	if employeeID > 0 {
		certs, err = h.service.GetCertificationsByEmployee(c.Request.Context(), employeeID)
	} else if projectID > 0 {
		certs, err = h.service.GetCertificationsByProject(c.Request.Context(), projectID)
	} else {
		response.BadRequest(c, "employee_id or project_id required")
		return
	}

	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, certs)
}

func (h *Handler) GetCertification(c *gin.Context) {
	// This endpoint is not implemented - use ListCertifications with filters
	response.BadRequest(c, "use employee_id or project_id filter")
}

func (h *Handler) DeleteCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteCertification(c.Request.Context(), id)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, gin.H{"message": "certification deleted"})
}

// Client Certification handlers

func (h *Handler) CreateClientCertification(c *gin.Context) {
	var req CreateClientCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request")
		return
	}

	cert, err := h.service.CreateClientCertification(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Created(c, cert)
}

func (h *Handler) ListClientCertifications(c *gin.Context) {
	employeeID := parseIntParam(c, "employee_id", 0)
	clientID := parseIntParam(c, "client_id", 0)

	var certs []*EmployeeClientCertification
	var err error

	if employeeID > 0 {
		certs, err = h.service.GetClientCertificationsByEmployee(c.Request.Context(), employeeID)
	} else if clientID > 0 {
		certs, err = h.service.GetClientCertificationsByClient(c.Request.Context(), clientID)
	} else {
		response.BadRequest(c, "employee_id or client_id required")
		return
	}

	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, certs)
}

func (h *Handler) GetClientCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	cert, err := h.service.GetClientCertificationByID(c.Request.Context(), id)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, cert)
}

func (h *Handler) UpdateClientCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request")
		return
	}

	cert, err := h.service.UpdateClientCertification(c.Request.Context(), id, &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, cert)
}

func (h *Handler) DeleteClientCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteClientCertification(c.Request.Context(), id)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, gin.H{"message": "client certification deleted"})
}

// GetEmployeeAllCertifications 获取员工所有认证（客户认证 + 项目认证）
func (h *Handler) GetEmployeeAllCertifications(c *gin.Context) {
	employeeIDStr := c.Param("employeeID")
	employeeID, err := strconv.Atoi(employeeIDStr)
	if err != nil {
		response.BadRequest(c, "invalid employee_id")
		return
	}

	allCerts, err := h.service.GetEmployeeAllCertifications(c.Request.Context(), employeeID)
	if err != nil {
		handleError(c, err)
		return
	}

	response.OK(c, allCerts)
}

// Helpers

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

func handleError(c *gin.Context, err error) {
	errStr := err.Error()
	var overlapsEnded *OverlapsEndedError
	switch {
	case errors.As(err, &overlapsEnded):
		// 409 with the facts, so the screen can say which earlier assignment it clashes with
		response.AppError(c, &apperrors.AppError{
			Code: apperrors.ErrConflict, Message: errStr,
			Details: map[string]string{
				"reason": "overlaps_ended_assignment", "project": overlapsEnded.Project,
				"join_date": overlapsEnded.JoinDate, "end_date": overlapsEnded.EndDate,
			},
		})
	case errors.Is(err, ErrMonthRequired) || errors.Is(err, ErrMonthFormat) || errors.Is(err, ErrRangeRequired) || errors.Is(err, ErrRangeFormat) || errors.Is(err, ErrRangeOrder) || errors.Is(err, ErrRangeTooLong):
		response.BadRequest(c, errStr)
	case errors.Is(err, ErrTransferDateFormat) || errors.Is(err, ErrTransferSameProject) || errors.Is(err, ErrTransferDate) || errors.Is(err, ErrTransferShare) || errors.Is(err, ErrAssignmentAlreadyLeft):
		response.BadRequest(c, errStr)
	case errors.Is(err, ErrAdjustmentApproved):
		response.Conflict(c, errStr)
	case errors.Is(err, ErrWithdrawReasonRequired) || errors.Is(err, ErrWithdrawReasonTooLong) || errors.Is(err, ErrLeaveReasonTooLong):
		response.BadRequest(c, errStr)
	case errors.Is(err, ErrSharesMismatch) || errors.Is(err, ErrSharesRange) || errors.Is(err, ErrSharesSum) || errors.Is(err, ErrUseRebalance):
		response.BadRequest(c, errStr)
	case errors.Is(err, ErrJoinDateFormat) || errors.Is(err, ErrLeaveDateFormat) || errors.Is(err, ErrPlannedLeaveFormat) ||
		errors.Is(err, ErrLeaveBeforeJoin) || errors.Is(err, ErrAllocationPctRange) || errors.Is(err, ErrAdjustedPctRange) ||
		errors.Is(err, ErrAdjustmentMonthFormat) || errors.Is(err, ErrCertifiedAtFormat):
		response.BadRequest(c, errStr)
	case errStr == "assignment not found" || errStr == "employee not found" || errStr == "project not found" || errStr == "adjustment not found" || errStr == "certification not found":
		response.NotFound(c, errStr)
	case errStr == "employee already assigned to this project" || errStr == "cannot update left assignment" || errStr == "employee already left this project":
		response.BadRequest(c, errStr)
	default:
		response.Error(c, err)
	}
}
