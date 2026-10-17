package employee

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Handler handles employee HTTP requests
type Handler struct {
	service       *Service
	rbacMiddleware *auth.RBACMiddleware
}

// NewHandler creates a new employee handler
func NewHandler(service *Service, rbacMiddleware *auth.RBACMiddleware) *Handler {
	return &Handler{service: service, rbacMiddleware: rbacMiddleware}
}

// checkScopeAccess verifies a department-scoped user may access the given
// employee. Users with data_scope=all always pass.
func (h *Handler) checkScopeAccess(c *gin.Context, employeeID int) bool {
	if auth.GetDataScope(c) != "department" {
		return true
	}
	return h.service.IsEmployeeInDepartments(c.Request.Context(), employeeID, auth.GetScopeDeptIDs(c))
}

// desensitize clears HR-sensitive fields unless the caller holds
// employee:view-sensitive.
func (h *Handler) desensitize(c *gin.Context, emp *Employee) {
	if h.rbacMiddleware == nil || h.rbacMiddleware.HasDBPermission(c, "employee:view-sensitive") {
		return
	}
	emp.BirthDate = nil
	emp.Address = nil
	emp.EmergencyContact = nil
	emp.EmergencyPhone = nil
}

// Create handles POST /employees
func (h *Handler) Create(c *gin.Context) {
	var req CreateEmployeeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	userID := auth.GetUserID(c)

	emp, err := h.service.Create(c.Request.Context(), &req, userID)
	if err != nil {
		switch err {
		case ErrEmployeeNameRequired:
			response.BadRequest(c, err.Error())
		case ErrCompanyNotFound:
			response.BadRequest(c, "Company not found")
		case ErrProjectNotFound:
			response.BadRequest(c, "Project not found")
		case ErrWorkplaceNotFound, ErrWorkplaceInactive, ErrWorkplaceCompanyMismatch, ErrBaseCityTooLong:
			response.BadRequest(c, err.Error())
		case ErrDuplicateEmployeeNo:
			response.BadRequest(c, "Employee number already exists")
		case ErrDuplicateWeComUserID:
			response.BadRequest(c, "WeCom user ID already exists")
		default:
			response.InternalError(c, "Failed to create employee")
		}
		return
	}

	response.Created(c, emp)
}

// Get handles GET /employees/:id
func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	emp, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		default:
			response.InternalError(c, "Failed to get employee")
		}
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.NotFound(c, "Employee not found")
		return
	}

	h.desensitize(c, emp)

	response.OK(c, emp)
}

// List handles GET /employees
func (h *Handler) List(c *gin.Context) {
	filter := &EmployeeFilter{
		Name:        c.Query("name"),
		EmployeeNo:  c.Query("employee_no"),
		Status:      c.Query("status"),
		Gender:      c.Query("gender"),
		WeComUserID: c.Query("wecom_userid"),
		Page:        1,
		PageSize:    20,
	}

	if page, err := strconv.Atoi(c.Query("page")); err == nil && page > 0 {
		filter.Page = page
	}
	if pageSize, err := strconv.Atoi(c.Query("page_size")); err == nil && pageSize > 0 {
		filter.PageSize = pageSize
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)
	if cid := c.Query("company_id"); cid != "" {
		if id, err := strconv.Atoi(cid); err == nil {
			filter.CompanyID = &id
		}
	}
	if wid := c.Query("workplace_id"); wid != "" {
		id, err := strconv.Atoi(wid)
		if err != nil || id <= 0 {
			response.BadRequest(c, "invalid workplace_id: must be a positive integer")
			return
		}
		filter.WorkplaceID = &id
	}
	filter.BaseCity = c.Query("base_city")
	if deptID := c.Query("department_id"); deptID != "" {
		if id, err := strconv.Atoi(deptID); err == nil {
			filter.DepartmentID = &id
		}
	}

	// Apply data_scope: restrict to user's departments if scope is 'department'
	if auth.GetDataScope(c) == "department" {
		filter.DeptScoped = true
		filter.DepartmentIDs = auth.GetScopeDeptIDs(c)
	}

	result, err := h.service.List(c.Request.Context(), filter)
	if err != nil {
		response.InternalError(c, "Failed to list employees")
		return
	}

	// Desensitize HR-sensitive fields when the caller lacks the permission
	for _, emp := range result.Items {
		h.desensitize(c, emp)
	}

	response.OK(c, result)
}

// BaseCities handles GET /employees/base-cities: the options of the Base地 field (the maintained active
// cities, then other texts employees use), counted within the caller's data scope.
func (h *Handler) BaseCities(c *gin.Context) {
	scoped := auth.GetDataScope(c) == "department"
	var deptIDs []int
	if scoped {
		deptIDs = auth.GetScopeDeptIDs(c)
	}
	items, err := h.service.BaseCitySuggestions(c.Request.Context(), scoped, deptIDs)
	if err != nil {
		zap.L().Error("failed to list base city suggestions", zap.Error(err))
		response.InternalError(c, "Failed to list base cities")
		return
	}
	response.OK(c, items)
}

// maxEmployeeOptions bounds one picker response; a company has hundreds of people, not tens of thousands.
const maxEmployeeOptions = 5000

// Options handles GET /employees/options: people to choose from, with the data scope applied. Active people by
// default; ?status= overrides, ?name= searches, ?limit= bounds the answer.
func (h *Handler) Options(c *gin.Context) {
	filter := &EmployeeFilter{Name: c.Query("name"), Status: "active", Page: 1, PageSize: 200}
	if st, ok := c.GetQuery("status"); ok {
		filter.Status = st
	}
	if limit, err := strconv.Atoi(c.Query("limit")); err == nil && limit > 0 {
		filter.PageSize = limit
	}
	if filter.PageSize > maxEmployeeOptions {
		filter.PageSize = maxEmployeeOptions
	}
	if auth.GetDataScope(c) == "department" {
		filter.DeptScoped = true
		filter.DepartmentIDs = auth.GetScopeDeptIDs(c)
	}
	items, err := h.service.ListOptions(c.Request.Context(), filter)
	if err != nil {
		response.InternalError(c, "Failed to list employees")
		return
	}
	response.OK(c, items)
}

// Update handles PUT /employees/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	var req UpdateEmployeeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	zap.L().Debug("update employee request", zap.Int("employee_id", id), zap.Any("department_ids", req.DepartmentIDs), zap.Int("primary_dept_id", req.PrimaryDeptID))

	if !h.checkScopeAccess(c, id) {
		response.NotFound(c, "Employee not found")
		return
	}

	userID := auth.GetUserID(c)

	emp, err := h.service.Update(c.Request.Context(), id, &req, userID)
	if err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		case ErrCompanyNotFound:
			response.BadRequest(c, "Company not found")
		case ErrWorkplaceNotFound, ErrWorkplaceInactive, ErrWorkplaceCompanyMismatch, ErrBaseCityTooLong:
			response.BadRequest(c, err.Error())
		default:
			response.InternalError(c, "Failed to update employee: "+err.Error())
		}
		return
	}

	h.desensitize(c, emp)
	response.OK(c, emp)
}

// Delete handles DELETE /employees/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.NotFound(c, "Employee not found")
		return
	}

	userID := auth.GetUserID(c)

	if err := h.service.Delete(c.Request.Context(), id, userID); err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		default:
			response.InternalError(c, "Failed to delete employee")
		}
		return
	}

	response.NoContent(c)
}

// AssignDepartment handles POST /employees/:id/departments
func (h *Handler) AssignDepartment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	var req AssignDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.NotFound(c, "Employee not found")
		return
	}

	userID := auth.GetUserID(c)

	if err := h.service.AssignDepartment(c.Request.Context(), id, &req, userID); err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		default:
			response.InternalError(c, "Failed to assign department")
		}
		return
	}

	response.NoContent(c)
}

// RemoveDepartment handles DELETE /employees/:id/departments/:dept_id
func (h *Handler) RemoveDepartment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	deptID, err := strconv.Atoi(c.Param("dept_id"))
	if err != nil {
		response.BadRequest(c, "Invalid department ID")
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.NotFound(c, "Employee not found")
		return
	}

	userID := auth.GetUserID(c)

	if err := h.service.RemoveDepartment(c.Request.Context(), id, deptID, userID); err != nil {
		response.InternalError(c, "Failed to remove department")
		return
	}

	response.NoContent(c)
}

// Resign handles POST /employees/:id/resign
func (h *Handler) Resign(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	var req ResignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.NotFound(c, "Employee not found")
		return
	}

	userID := auth.GetUserID(c)

	emp, err := h.service.Resign(c.Request.Context(), id, &req, userID)
	if err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		case ErrEmployeeAlreadyResigned:
			response.BadRequest(c, "Employee already resigned")
		case ErrInvalidResignDate:
			response.BadRequest(c, "Invalid resign date format (use YYYY-MM-DD)")
		default:
			response.InternalError(c, "Failed to process resignation")
		}
		return
	}

	response.OK(c, emp)
}

// GetAuditLogs handles GET /employees/:id/audit-logs
func (h *Handler) GetAuditLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 50
	}
	if limit > pagination.MaxPageSize {
		limit = pagination.MaxPageSize
	}

	result, err := h.service.GetAuditLogs(c.Request.Context(), id, limit)
	if err != nil {
		response.InternalError(c, "Failed to get audit logs")
		return
	}

	response.OK(c, result)
}

// GetHRProfile handles GET /employees/:id/hr-profile
func (h *Handler) GetHRProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	profile, err := h.service.GetHRProfile(c.Request.Context(), id)
	if err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		default:
			response.InternalError(c, "Failed to get HR profile")
		}
		return
	}

	response.OK(c, profile)
}

// UpdateHRProfile handles PUT /employees/:id/hr-profile
func (h *Handler) UpdateHRProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid employee ID")
		return
	}

	var req UpdateHRProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	userID := auth.GetUserID(c)

	profile, err := h.service.UpdateHRProfile(c.Request.Context(), id, &req, userID)
	if err != nil {
		switch err {
		case ErrEmployeeNotFound:
			response.NotFound(c, "Employee not found")
		case ErrInvalidEffectiveDate:
			response.BadRequest(c, err.Error())
		default:
			response.InternalError(c, "Failed to update HR profile")
		}
		return
	}

	response.OK(c, profile)
}

// Import handles POST /employees/import
func (h *Handler) Import(c *gin.Context) {
	var req ImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.Rows) == 0 {
		response.BadRequest(c, "No rows provided")
		return
	}

	userID := auth.GetUserID(c)
	result, err := h.service.Import(c.Request.Context(), &req, userID)
	if err != nil {
		response.InternalError(c, "Import failed")
		return
	}

	response.OK(c, result)
}