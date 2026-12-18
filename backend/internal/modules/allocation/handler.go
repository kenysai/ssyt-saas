package allocation

import (
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// permissionChecker answers whether the caller holds a permission; the RBAC middleware is the production
// implementation.
type permissionChecker interface {
	HasDBPermission(c *gin.Context, permCode string) bool
}

type Handler struct {
	service *Service
	authz   permissionChecker
}

func NewHandler(service *Service, authz permissionChecker) *Handler {
	return &Handler{service: service, authz: authz}
}

// canActOnProject reports whether the caller may read (write=false) or change the people of this project:
// holding the module's permission is enough, and so is running the project. A request that names no project
// is cross-project and keeps the permission alone.
func (h *Handler) canActOnProject(c *gin.Context, write bool, projectID int) bool {
	perm := "allocation:view"
	if write {
		perm = "allocation:edit"
	}
	if h.authz != nil && h.authz.HasDBPermission(c, perm) {
		return true
	}
	employeeID := auth.GetEmployeeID(c)
	if employeeID <= 0 || projectID <= 0 {
		return false
	}
	var one int
	err := h.service.repo.pool.QueryRow(c.Request.Context(), `
		SELECT 1 FROM projects
		WHERE id = $1 AND deleted_at IS NULL AND (owner_id = $2 OR project_manager_id = $2)`,
		projectID, employeeID).Scan(&one)
	return err == nil
}

// projectOfAssignment names the project an assignment belongs to, or 0 when there is no live assignment with
// that id (the handler then answers "not found" as it always did).
func (h *Handler) projectOfAssignment(c *gin.Context, id int) int {
	var projectID int
	err := h.service.repo.pool.QueryRow(c.Request.Context(),
		`SELECT project_id FROM project_assignments WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&projectID)
	if err != nil {
		return 0
	}
	return projectID
}

// guard answers 403 when the caller may neither hold the permission nor run the project.
func (h *Handler) guard(c *gin.Context, write bool, projectID int) bool {
	if h.canActOnProject(c, write, projectID) {
		return true
	}
	response.Error(c, apperrors.Forbidden)
	return false
}

// RegisterRoutes registers allocation and certification routes: reads require
// allocation:view, all writes require allocation:edit.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	view := rbacMiddleware.RequireDBPermission("allocation:view")
	edit := rbacMiddleware.RequireDBPermission("allocation:edit")
	withdraw := rbacMiddleware.RequireDBPermission("allocation:withdraw")

	// A department-scoped request sees only the employees of its departments and their assignments and allocation
	// figures. (Certifications are not limited yet.)
	scoped := auth.ScopeContext()

	assignments := r.Group("/allocations/assignments", scoped)
	{
		// These six answer to the project as well as to the module: whoever runs a project manages the people on
		// it (see canActOnProject). The permission is checked in the handlers, where the project is known.
		assignments.GET("", h.ListAssignments)
		assignments.POST("", h.JoinProject)
		assignments.GET("/:id", h.GetAssignment)
		assignments.PUT("/:id", h.UpdateAssignment)
		assignments.POST("/:id/withdraw", withdraw, h.WithdrawAssignment)
		assignments.POST("/:id/leave", h.LeaveProject)
		assignments.POST("/:id/transfer", h.TransferAssignment)
	}

	trackingNotes := r.Group("/allocations/tracking-notes", scoped)
	{
		trackingNotes.GET("", view, h.ListTrackingNotes)
		trackingNotes.POST("", edit, h.CreateTrackingNote)
		trackingNotes.PUT("/:id", edit, h.UpdateTrackingNote)
		trackingNotes.DELETE("/:id", edit, h.DeleteTrackingNote)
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
		allocations.GET("/employee/:employee_id", view, h.GetEmployeeAllocations)
		allocations.GET("/project/:project_id", view, h.GetProjectAllocations)
		allocations.GET("/unallocated", view, h.GetUnallocatedEmployees)
		allocations.GET("/anomalies", view, h.GetAllocationAnomalies)
		allocations.POST("/rebalance", edit, h.RebalanceEmployee)
		// 聚合查询：获取员工所有认证（客户认证 + 项目认证）
		allocations.GET("/certifications/employee/:employee_id", view, h.GetEmployeeAllCertifications)
		// the same for several employees at once: ?ids=1,2,3
		allocations.GET("/certifications/employees", view, h.GetCertificationsOfEmployees)
	}
}

// Assignment handlers

func (h *Handler) JoinProject(c *gin.Context) {
	var req CreateAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.EmployeeID == 0 {
		response.Error(c, apperrors.Required("employee_id"))
		return
	}
	if req.ProjectID == 0 {
		response.Error(c, apperrors.Required("project_id"))
		return
	}
	if req.JoinDate == "" {
		response.Error(c, apperrors.Required("join_date"))
		return
	}

	if !h.guard(c, true, req.ProjectID) {
		return
	}

	createdBy := auth.GetUserID(c)
	assignment, err := h.service.JoinProject(c.Request.Context(), &req, createdBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, assignment)
}

func (h *Handler) RebalanceEmployee(c *gin.Context) {
	var req RebalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.EmployeeID == 0 {
		response.Error(c, apperrors.Required("employee_id"))
		return
	}

	assignments, err := h.service.RebalanceEmployee(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, assignments)
}

func (h *Handler) GetAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	assignment, err := h.service.GetAssignment(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if !h.guard(c, false, assignment.ProjectID) {
		return
	}

	response.OK(c, assignment)
}

func (h *Handler) ListAssignments(c *gin.Context) {
	filter := &AssignmentFilter{
		Status:        AssignmentStatus(c.Query("status")),
		ExcludeStatus: AssignmentStatus(c.Query("exclude_status")),
		Page:          parseIntParam(c, "page", 1),
		PageSize:      parseIntParam(c, "page_size", 20),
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

	projectID := 0
	if filter.ProjectID != nil {
		projectID = *filter.ProjectID
	}
	if !h.guard(c, false, projectID) {
		return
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
		response.Error(c, apperrors.Param("id"))
		return
	}

	if projectID := h.projectOfAssignment(c, id); projectID > 0 {
		if !h.guard(c, true, projectID) {
			return
		}
	}

	var req UpdateAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	assignment, err := h.service.UpdateAssignment(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, assignment)
}

func (h *Handler) WithdrawAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req WithdrawAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	result, err := h.service.WithdrawAssignment(c.Request.Context(), id, req.Reason, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) LeaveProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	if projectID := h.projectOfAssignment(c, id); projectID > 0 {
		if !h.guard(c, true, projectID) {
			return
		}
	}

	var req LeaveProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.LeaveDate == "" {
		response.Error(c, apperrors.Required("leave_date"))
		return
	}

	assignment, err := h.service.LeaveProject(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, assignment)
}

// TransferAssignment moves a person to another project from a date (all of the share, or part of it).
func (h *Handler) TransferAssignment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	if projectID := h.projectOfAssignment(c, id); projectID > 0 {
		if !h.guard(c, true, projectID) {
			return
		}
	}
	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.TargetProjectID == 0 {
		response.Error(c, apperrors.Required("target_project_id"))
		return
	}
	if req.EffectiveDate == "" {
		response.Error(c, apperrors.Required("effective_date"))
		return
	}
	result, err := h.service.TransferAssignment(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

// Allocation handlers

func (h *Handler) GetMonthlyAllocations(c *gin.Context) {
	months, err := parseMonthRange(c.Query("month"), c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		response.Error(c, err)
		return
	}

	allocations, err := h.service.GetMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, allocations)
}

func (h *Handler) GetEmployeeAllocations(c *gin.Context) {
	employeeID, err := strconv.Atoi(c.Param("employee_id"))
	if err != nil {
		response.Error(c, apperrors.Param("employee_id"))
		return
	}

	month := c.Query("month")
	if month == "" {
		response.Error(c, ErrMonthRequired)
		return
	}

	allocation, err := h.service.GetEmployeeAllocations(c.Request.Context(), employeeID, month)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, allocation)
}

func (h *Handler) GetProjectAllocations(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("project_id"))
	if err != nil {
		response.Error(c, apperrors.Param("project_id"))
		return
	}

	month := c.Query("month")
	if month == "" {
		response.Error(c, ErrMonthRequired)
		return
	}

	allocations, err := h.service.GetProjectAllocations(c.Request.Context(), projectID, month)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, allocations)
}

func (h *Handler) GetUnallocatedEmployees(c *gin.Context) {
	month := c.Query("month")
	if month == "" {
		response.Error(c, ErrMonthRequired)
		return
	}

	employees, err := h.service.GetUnallocatedEmployees(c.Request.Context(), month)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"employees": employees})
}

func (h *Handler) GetAllocationAnomalies(c *gin.Context) {
	months, err := parseMonthRange(c.Query("month"), c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		response.Error(c, err)
		return
	}

	result, err := h.service.ValidateMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

func (h *Handler) ValidateAllocations(c *gin.Context) {
	months, err := parseMonthRange(c.Query("month"), c.Query("start_month"), c.Query("end_month"))
	if err != nil {
		response.Error(c, err)
		return
	}

	result, err := h.service.ValidateMonthlyAllocations(c.Request.Context(), months)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

// Certification handlers

func (h *Handler) CreateCertification(c *gin.Context) {
	var req CreateCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	cert, err := h.service.CreateCertification(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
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
		response.Error(c, ErrCertFilterRequired)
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
	response.Error(c, ErrCertFilterRequired)
}

func (h *Handler) DeleteCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.service.DeleteCertification(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"message": "certification deleted"})
}

// Client Certification handlers

func (h *Handler) CreateClientCertification(c *gin.Context) {
	var req CreateClientCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	cert, err := h.service.CreateClientCertification(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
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
		response.Error(c, ErrClientCertFilterRequired)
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
		response.Error(c, apperrors.Param("id"))
		return
	}

	cert, err := h.service.GetClientCertificationByID(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, cert)
}

func (h *Handler) UpdateClientCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req UpdateCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	cert, err := h.service.UpdateClientCertification(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, cert)
}

func (h *Handler) DeleteClientCertification(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.service.DeleteClientCertification(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"message": "client certification deleted"})
}

// GetEmployeeAllCertifications 获取员工所有认证（客户认证 + 项目认证）
func (h *Handler) GetEmployeeAllCertifications(c *gin.Context) {
	employeeIDStr := c.Param("employee_id")
	employeeID, err := strconv.Atoi(employeeIDStr)
	if err != nil {
		response.Error(c, apperrors.Param("employee_id"))
		return
	}

	allCerts, err := h.service.GetEmployeeAllCertifications(c.Request.Context(), employeeID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, allCerts)
}

// maxCertificationEmployees bounds how many employees one batch request may ask about.
const maxCertificationEmployees = 1000

// GetCertificationsOfEmployees 获取多个员工的认证（客户认证 + 项目认证），ids 是逗号分隔的员工 ID
func (h *Handler) GetCertificationsOfEmployees(c *gin.Context) {
	var ids []int
	if raw := c.Query("ids"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			id, err := strconv.ParseInt(part, 10, 32)
			if err != nil || id < 1 {
				response.Error(c, apperrors.Param("ids"))
				return
			}
			ids = append(ids, int(id))
		}
		if len(ids) > maxCertificationEmployees {
			response.Error(c, apperrors.Param("ids"))
			return
		}
	}
	certs, err := h.service.GetCertificationsOfEmployees(c.Request.Context(), ids)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, certs)
}

// Helpers

func (h *Handler) ListTrackingNotes(c *gin.Context) {
	filter := &TrackingNoteFilter{
		Category: strings.TrimSpace(c.Query("category")),
	}
	if eid := parseIntParam(c, "employee_id", 0); eid > 0 {
		filter.EmployeeID = &eid
	}
	if pid := parseIntParam(c, "project_id", 0); pid > 0 {
		filter.ProjectID = &pid
	}
	if aid := parseIntParam(c, "assignment_id", 0); aid > 0 {
		filter.AssignmentID = &aid
	}

	notes, err := h.service.ListTrackingNotes(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, notes)
}

func (h *Handler) CreateTrackingNote(c *gin.Context) {
	var req CreateTrackingNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	note, err := h.service.CreateTrackingNote(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, note)
}

func (h *Handler) UpdateTrackingNote(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req UpdateTrackingNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	note, err := h.service.UpdateTrackingNote(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, note)
}

func (h *Handler) DeleteTrackingNote(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	if err := h.service.DeleteTrackingNote(c.Request.Context(), id, auth.GetUserID(c)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"message": "tracking note deleted"})
}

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
