package employee

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/modules/employment"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Handler handles employee HTTP requests
type Handler struct {
	service        *Service
	rbacMiddleware *auth.RBACMiddleware
}

// NewHandler creates a new employee handler
func NewHandler(service *Service, rbacMiddleware *auth.RBACMiddleware) *Handler {
	return &Handler{service: service, rbacMiddleware: rbacMiddleware}
}

// checkScopeAccess verifies a department- or own-scoped user may access the given
// employee. Users with data_scope=all always pass.
func (h *Handler) checkScopeAccess(c *gin.Context, employeeID int) bool {
	switch auth.GetDataScope(c) {
	case "department":
		return h.service.IsEmployeeInDepartments(c.Request.Context(), employeeID, auth.GetScopeDeptIDs(c))
	case "own":
		selfID := auth.GetScopeEmployeeID(c)
		if selfID <= 0 {
			return false
		}
		if selfID == employeeID {
			return true
		}
		return h.service.IsEmployeeInManagedProjects(c.Request.Context(), employeeID, selfID)
	default:
		return true
	}
}

// desensitize clears HR-sensitive fields unless the caller holds
// employee:view-sensitive. The pay is not one of them: it never travels in the
// employee payload, only through the salary-records endpoints (employee:view-salary).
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
		response.BindError(c, err)
		return
	}

	userID := auth.GetUserID(c)

	emp, err := h.service.Create(c.Request.Context(), &req, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, emp)
}

// Get handles GET /employees/:id
func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	emp, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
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
		Position:    c.Query("position"),
		BaseLevel:   c.Query("base_level"),
		WeComUserID: c.Query("wecom_userid"),
		Sort:        c.Query("sort"),
		Order:       c.Query("order"),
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
	// An id filter that is not an id is refused: ignoring it would answer with everybody as if it had matched.
	// department_id, project_id and workplace_id also accept -1 to mean "unassigned / no data".
	for _, f := range []struct {
		param           string
		dst             **int
		allowUnassigned bool
	}{
		{"company_id", &filter.CompanyID, false},
		{"workplace_id", &filter.WorkplaceID, true},
		{"department_id", &filter.DepartmentID, true},
		{"project_id", &filter.ProjectID, true},
	} {
		if v := c.Query(f.param); v != "" {
			id, err := strconv.Atoi(v)
			if err != nil || (id <= 0 && !(f.allowUnassigned && id == -1)) {
				response.Error(c, apperrors.Param(f.param))
				return
			}
			*f.dst = &id
		}
	}
	filter.BaseCity = c.Query("base_city")
	// The dictionary code: a province also answers for its cities (the repository applies that).
	filter.DistrictCode = c.Query("district_code")
	if v := c.Query("no_base_city"); v != "" {
		noBaseCity, err := strconv.ParseBool(v)
		if err != nil {
			response.Error(c, apperrors.Param("no_base_city"))
			return
		}
		filter.NoBaseCity = noBaseCity
	}
	// current / upcoming / left / all; empty keeps the old unfiltered answer.
	if v := c.Query("employment"); v != "" {
		state, ok := employment.ParseState(v)
		if !ok {
			response.Error(c, apperrors.Param("employment"))
			return
		}
		filter.Employment = state
	}

	// Apply data_scope: restrict to user's departments or self if scoped
	switch auth.GetDataScope(c) {
	case "department":
		filter.DeptScoped = true
		filter.DepartmentIDs = auth.GetScopeDeptIDs(c)
	case "own":
		selfID := auth.GetScopeEmployeeID(c)
		filter.SelfEmployeeID = &selfID
	}

	result, err := h.service.List(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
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
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

// maxEmployeeOptions bounds one picker response; a company has hundreds of people, not tens of thousands.
const maxEmployeeOptions = 5000

// Options handles GET /employees/options: people to choose from, with the data scope applied. People employed today
// by default; ?status= overrides, ?name= searches, ?limit= bounds the answer.
func (h *Handler) Options(c *gin.Context) {
	// People employed today by default, up to 1000 so pickers in companies with several hundred employees get the full
	// list; ?employment= or ?status= overrides, ?name= searches, ?limit= bounds the answer.
	filter := &EmployeeFilter{Name: c.Query("name"), Employment: employment.Current, Page: 1, PageSize: 1000}
	if st, ok := c.GetQuery("employment"); ok {
		state, parsed := employment.ParseState(st)
		if !parsed {
			response.Error(c, apperrors.Param("employment"))
			return
		}
		filter.Employment = state
	} else if st, ok := c.GetQuery("status"); ok {
		// The stored status, as before: ?status=active still means status='active', not "employed today".
		filter.Employment = employment.All
		if st == "all" {
			filter.Status = ""
		} else {
			filter.Status = st
		}
	}
	if limit, err := strconv.Atoi(c.Query("limit")); err == nil && limit > 0 {
		filter.PageSize = limit
	}
	if filter.PageSize > maxEmployeeOptions {
		filter.PageSize = maxEmployeeOptions
	}
	switch auth.GetDataScope(c) {
	case "department":
		filter.DeptScoped = true
		filter.DepartmentIDs = auth.GetScopeDeptIDs(c)
	case "own":
		// A caller with allocation:edit (such as a project manager staffing a project) may pick
		// any active employee to add to their project; read-only own-scoped callers see only
		// themselves and their managed project members.
		if h.rbacMiddleware == nil || !h.rbacMiddleware.HasDBPermission(c, "allocation:edit") {
			selfID := auth.GetScopeEmployeeID(c)
			filter.SelfEmployeeID = &selfID
		}
	}
	items, err := h.service.ListOptions(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

// Update handles PUT /employees/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req UpdateEmployeeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	zap.L().Debug("update employee request", zap.Int("employee_id", id), zap.Any("department_ids", req.DepartmentIDs), zap.Int("primary_dept_id", req.PrimaryDeptID))

	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return
	}

	userID := auth.GetUserID(c)

	emp, err := h.service.Update(c.Request.Context(), id, &req, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	h.desensitize(c, emp)
	response.OK(c, emp)
}

// Delete handles DELETE /employees/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return
	}

	userID := auth.GetUserID(c)

	if err := h.service.Delete(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// AssignDepartment handles POST /employees/:id/departments
func (h *Handler) AssignDepartment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req AssignDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return
	}

	userID := auth.GetUserID(c)

	if err := h.service.AssignDepartment(c.Request.Context(), id, &req, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// RemoveDepartment handles DELETE /employees/:id/departments/:dept_id
func (h *Handler) RemoveDepartment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	deptID, err := strconv.Atoi(c.Param("dept_id"))
	if err != nil {
		response.Error(c, apperrors.Param("dept_id"))
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return
	}

	userID := auth.GetUserID(c)

	// The day the posting should end: today unless asked otherwise, so a removal decided late lands in the month it
	// belongs to.
	effectiveDate := c.Query("effective_date")

	if err := h.service.RemoveDepartment(c.Request.Context(), id, deptID, effectiveDate, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Resign handles POST /employees/:id/resign
func (h *Handler) Resign(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req ResignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return
	}

	userID := auth.GetUserID(c)

	emp, err := h.service.Resign(c.Request.Context(), id, &req, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, emp)
}

// Timeline handles GET /employees/:id/timeline: where the person was posted and what they worked on, the record as it
// was written rather than today's answer.
func (h *Handler) Timeline(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	if !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return
	}
	tl, err := h.service.Timeline(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, tl)
}

// GetAuditLogs handles GET /employees/:id/audit-logs
func (h *Handler) GetAuditLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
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
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

// scopedEmployee resolves the employee of a salary or discipline route: it must be inside the caller's data scope, and an own-scoped
// caller never reads or writes anybody's pay.
func (h *Handler) scopedEmployee(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return 0, false
	}
	if auth.GetDataScope(c) == "own" || !h.checkScopeAccess(c, id) {
		response.Error(c, ErrEmployeeNotFound)
		return 0, false
	}
	return id, true
}

// ListSalaryRecords handles GET /employees/:id/salary-records
func (h *Handler) ListSalaryRecords(c *gin.Context) {
	id, ok := h.scopedEmployee(c)
	if !ok {
		return
	}
	records, err := h.service.ListSalaryRecords(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, records)
}

// CreateSalaryRecord handles POST /employees/:id/salary-records
func (h *Handler) CreateSalaryRecord(c *gin.Context) {
	id, ok := h.scopedEmployee(c)
	if !ok {
		return
	}
	var req CreateSalaryRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	rec, err := h.service.CreateSalaryRecord(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, rec)
}

// DeleteSalaryRecord handles DELETE /employees/:id/salary-records/:record_id
func (h *Handler) DeleteSalaryRecord(c *gin.Context) {
	id, ok := h.scopedEmployee(c)
	if !ok {
		return
	}
	recordID, err := strconv.Atoi(c.Param("record_id"))
	if err != nil {
		response.Error(c, apperrors.Param("record_id"))
		return
	}
	if err := h.service.DeleteSalaryRecord(c.Request.Context(), id, recordID, auth.GetUserID(c)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, nil)
}

// Import handles POST /employees/import
func (h *Handler) Import(c *gin.Context) {
	var req ImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if len(req.Rows) == 0 {
		response.Error(c, apperrors.ImportNoRows)
		return
	}

	userID := auth.GetUserID(c)
	scope := ImportScope{
		DataScope:     auth.GetDataScope(c),
		DepartmentIDs: auth.GetScopeDeptIDs(c),
	}
	result, err := h.service.Import(c.Request.Context(), &req, userID, scope)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

// ListDisciplineRecords handles GET /employees/:id/discipline-records
func (h *Handler) ListDisciplineRecords(c *gin.Context) {
	id, ok := h.scopedEmployee(c)
	if !ok {
		return
	}
	records, err := h.service.ListDisciplineRecords(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, records)
}

// CreateDisciplineRecord handles POST /employees/:id/discipline-records
func (h *Handler) CreateDisciplineRecord(c *gin.Context) {
	id, ok := h.scopedEmployee(c)
	if !ok {
		return
	}
	var req CreateDisciplineRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	d, err := h.service.CreateDisciplineRecord(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, d)
}

// disciplineIDs resolves the employee (inside the data scope) and the record of the path.
func (h *Handler) disciplineIDs(c *gin.Context) (employeeID, recordID int, ok bool) {
	employeeID, ok = h.scopedEmployee(c)
	if !ok {
		return
	}
	recordID, err := strconv.Atoi(c.Param("record_id"))
	if err != nil {
		response.Error(c, apperrors.Param("record_id"))
		return 0, 0, false
	}
	return employeeID, recordID, true
}

// DeleteDisciplineRecord handles DELETE /employees/:id/discipline-records/:record_id
func (h *Handler) DeleteDisciplineRecord(c *gin.Context) {
	id, rid, ok := h.disciplineIDs(c)
	if !ok {
		return
	}
	if err := h.service.DeleteDisciplineRecord(c.Request.Context(), id, rid, auth.GetUserID(c)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, nil)
}

// ListDisciplineAttachments handles GET .../discipline-records/:record_id/attachments
func (h *Handler) ListDisciplineAttachments(c *gin.Context) {
	id, rid, ok := h.disciplineIDs(c)
	if !ok {
		return
	}
	list, err := h.service.ListDisciplineAttachments(c.Request.Context(), id, rid)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, list)
}

// UploadDisciplineAttachment handles POST .../discipline-records/:record_id/attachments (multipart, field "file")
func (h *Handler) UploadDisciplineAttachment(c *gin.Context) {
	id, rid, ok := h.disciplineIDs(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAttachmentBytes+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			response.Error(c, ErrAttachmentTooLarge)
		} else {
			response.Error(c, ErrAttachmentRequired)
		}
		return
	}
	if fh.Size > maxAttachmentBytes {
		response.Error(c, ErrAttachmentTooLarge)
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.Error(c, ErrAttachmentRequired)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxAttachmentBytes+1))
	if err != nil {
		response.Error(c, err)
		return
	}
	a, err := h.service.AddDisciplineAttachment(c.Request.Context(), id, rid, fh.Filename, data, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, a)
}

// DownloadDisciplineAttachment handles GET .../attachments/:attachment_id: the bytes, only after the permission
// and data-scope checks, as a download (never rendered inside the app's origin).
func (h *Handler) DownloadDisciplineAttachment(c *gin.Context) {
	id, rid, ok := h.disciplineIDs(c)
	if !ok {
		return
	}
	aid, err := strconv.Atoi(c.Param("attachment_id"))
	if err != nil {
		response.Error(c, apperrors.Param("attachment_id"))
		return
	}
	a, data, err := h.service.GetDisciplineAttachment(c.Request.Context(), id, rid, aid)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.FileName}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, a.ContentType, data)
}

// DeleteDisciplineAttachment handles DELETE .../attachments/:attachment_id
func (h *Handler) DeleteDisciplineAttachment(c *gin.Context) {
	id, rid, ok := h.disciplineIDs(c)
	if !ok {
		return
	}
	aid, err := strconv.Atoi(c.Param("attachment_id"))
	if err != nil {
		response.Error(c, apperrors.Param("attachment_id"))
		return
	}
	if err := h.service.DeleteDisciplineAttachment(c.Request.Context(), id, rid, aid, auth.GetUserID(c)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, nil)
}
