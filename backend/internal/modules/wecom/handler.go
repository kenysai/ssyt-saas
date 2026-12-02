package wecom

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// syncAuthorizer answers whether the current user holds a permission; the RBAC middleware
// is the production implementation.
type syncAuthorizer interface {
	HasDBPermission(c *gin.Context, permCode string) bool
}

type Handler struct {
	authz syncAuthorizer

	approvalService     *ApprovalService
	calendarService     *CalendarService
	notificationService *NotificationService
	orgSyncService      *OrgSyncService
	outboundService     *OutboundService
}

func NewHandler(
	approvalService *ApprovalService,
	calendarService *CalendarService,
	notificationService *NotificationService,
	orgSyncService *OrgSyncService,
	outboundService *OutboundService,
) *Handler {
	return &Handler{
		approvalService:     approvalService,
		calendarService:     calendarService,
		notificationService: notificationService,
		orgSyncService:      orgSyncService,
		outboundService:     outboundService,
	}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	h.authz = rbacMiddleware
	// Approval / calendar / notification management, gated by wecom:manage.
	// NOTE: the approval-result callback is not here (JWT-protected routes are
	// unreachable for WeCom and forgeable by any logged-in user). It lives in
	// CallbackHandler as a public, signature-verified route.
	manage := rbacMiddleware.RequireDBPermission("wecom:manage")

	approvals := r.Group("/approvals", manage)
	{
		approvals.GET("", h.ListApprovals)
		approvals.POST("", h.InitiateApproval)
		approvals.GET("/:id", h.GetApproval)
		approvals.PUT("/:id/cancel", h.CancelApproval)
	}

	// Calendar routes
	calendar := r.Group("/calendar", manage)
	{
		calendar.GET("/events", h.ListEvents)
		calendar.POST("/events", h.CreateEvent)
		calendar.GET("/events/:id", h.GetEvent)
		calendar.PUT("/events/:id", h.UpdateEvent)
		calendar.PUT("/events/:id/cancel", h.CancelEvent)
		calendar.PUT("/events/:id/complete", h.CompleteEvent)
		calendar.POST("/events/:id/attendees", h.AddAttendee)
		calendar.DELETE("/events/:id/attendees/:employee_id", h.RemoveAttendee)
		calendar.GET("/upcoming", h.GetUpcomingEvents)
	}

	// Notification routes
	notifications := r.Group("/notifications", manage)
	{
		notifications.GET("", h.ListNotifications)
		notifications.POST("", h.SendNotification)
		notifications.GET("/:id", h.GetNotification)
	}

	// Org sync. Departments and employees are separate permissions: a department sync
	// can remove departments from the whole organization, an employee sync only touches
	// people. Triggering is split by route. Reviewing is not: a staged change is either
	// kind, so the review handlers check the permission of the change's own type.
	syncDepartments := rbacMiddleware.RequireDBPermission(permSyncDepartments)
	syncEmployees := rbacMiddleware.RequireDBPermission(permSyncEmployees)
	syncAny := rbacMiddleware.RequireAnyDBPermission(permSyncDepartments, permSyncEmployees)

	sync := r.Group("/sync")
	{
		sync.GET("/status", syncAny, h.SyncStatus)
		sync.GET("/records", syncAny, h.ListSyncRecords)
		sync.GET("/records/:id", syncAny, h.GetSyncRecord)
		sync.POST("/departments", syncDepartments, h.SyncDepartments)
		sync.POST("/employees", syncEmployees, h.SyncEmployees)

		// What pushing the local employees into the WeCom address book would change. Read-only: it computes the review
		// list and writes nothing.
		sync.GET("/outbound/preview", syncEmployees, h.PreviewOutboundEmployees)
		// Writing the selected employees into the address book. The diff is recomputed before anything is written.
		sync.POST("/outbound/apply", syncEmployees, h.ApplyOutboundEmployees)

		sync.GET("/pending", syncAny, h.ListPendingChanges)
		sync.GET("/pending/:id", syncAny, h.GetPendingChange)
		sync.POST("/pending/:id/approve", syncAny, h.ApprovePendingChange)
		sync.POST("/pending/:id/reject", syncAny, h.RejectPendingChange)
		// "This new member is somebody we already have": the create becomes a review of that employee.
		sync.POST("/pending/:id/link", syncAny, h.LinkPendingChange)
		sync.POST("/pending/approve-all-new", syncAny, h.ApproveAllNew)

		// Which local department each WeCom department stands for, and giving the employees who have no
		// department theirs from that. It decides who is in which department, so it needs the departments right.
		sync.GET("/department-map", syncDepartments, h.GetDepartmentMap)
		sync.PUT("/department-map", syncDepartments, h.SaveDepartmentMap)
		sync.GET("/department-map/employees", syncDepartments, h.PreviewEmployeeDepartments)
		sync.POST("/department-map/employees", syncDepartments, h.ApplyEmployeeDepartments)

		// Where a mapped department differs from WeCom (its name, which department it is under), and taking over the
		// differences that were chosen.
		sync.GET("/department-diff", syncDepartments, h.GetDepartmentDiff)
		sync.POST("/department-diff", syncDepartments, h.ApplyDepartmentDiff)
	}
}

// SyncStatus tells the sync pages how far the link between this system and WeCom has
// got. The employee page uses it to say "sync departments first" when no department is
// linked yet, instead of letting members arrive without their departments.
func (h *Handler) SyncStatus(c *gin.Context) {
	status, err := h.orgSyncService.Status(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, status)
}

// PreviewOutboundEmployees reports what pushing the local employees into the WeCom address book would change. It is
// read-only: the review list is computed from the WeCom directory and the local records, nothing is written.
func (h *Handler) PreviewOutboundEmployees(c *gin.Context) {
	preview, err := h.outboundService.PreviewEmployees(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, preview)
}

// outboundApplyRequest is the selection a reviewer confirmed: the employees to write into WeCom. There is no size
// limit: WeCom has none, and every employee is written by its own call. A very large selection is the page's problem
// (it sends the selection in batches so that one request does not outlast the gateway), not the API's.
type outboundApplyRequest struct {
	EmployeeIDs []int `json:"employee_ids" binding:"required,min=1,dive,gt=0"`
}

// ApplyOutboundEmployees writes the selected employees into the WeCom address book. The diff is recomputed first, and
// each employee is reported on its own: one refusal does not stop the rest.
func (h *Handler) ApplyOutboundEmployees(c *gin.Context) {
	var req outboundApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, ErrOutboundNoSelection)
		return
	}
	result, err := h.outboundService.ApplyEmployees(c.Request.Context(), req.EmployeeIDs)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

// allowedEntityTypes lists the staged-change types the current user may see and decide.
func (h *Handler) allowedEntityTypes(c *gin.Context) []string {
	var types []string
	if h.authz.HasDBPermission(c, permSyncDepartments) {
		types = append(types, "department")
	}
	if h.authz.HasDBPermission(c, permSyncEmployees) {
		types = append(types, "employee")
	}
	return types
}

// canHandleChange reports whether the current user may decide the staged change with this
// id: they need the permission for its entity type. A missing change and a forbidden one
// are indistinguishable to the caller.
func (h *Handler) canHandleChange(c *gin.Context, id int) bool {
	change, err := h.orgSyncService.GetPendingChange(c.Request.Context(), id)
	if err != nil || change == nil {
		return false
	}
	return h.authz.HasDBPermission(c, permForEntity(change.EntityType))
}

// The two organization-sync permissions (see migration 36).
const (
	permSyncDepartments = "wecom:sync-departments"
	permSyncEmployees   = "wecom:sync-employees"
)

// permForEntity maps a staged change's entity type to the permission needed to see or
// decide it.
func permForEntity(entityType string) string {
	if entityType == "department" {
		return permSyncDepartments
	}
	return permSyncEmployees
}

// Approval handlers

func (h *Handler) InitiateApproval(c *gin.Context) {
	var req InitiateApprovalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.InitiatorID == 0 {
		response.Error(c, apperrors.Required("initiator_id"))
		return
	}
	if req.Title == "" {
		response.Error(c, apperrors.Required("title"))
		return
	}
	if req.BusinessID == 0 {
		response.Error(c, apperrors.Required("business_id"))
		return
	}
	if req.BusinessType == "" {
		response.Error(c, apperrors.Required("business_type"))
		return
	}
	switch req.BusinessType {
	case ApprovalTypeOffer, ApprovalTypeResignation, ApprovalTypeTransfer, ApprovalTypeLeave, ApprovalTypeExpense:
	default:
		response.Error(c, ErrApprovalTypeInvalid)
		return
	}

	record, err := h.approvalService.InitiateApproval(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, record)
}

func (h *Handler) GetApproval(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	record, err := h.approvalService.GetApproval(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if record == nil {
		response.Error(c, ErrApprovalNotFound)
		return
	}

	response.OK(c, record)
}

func (h *Handler) ListApprovals(c *gin.Context) {
	filter := &ApprovalFilter{
		BusinessType: ApprovalType(c.Query("type")),
		Status:       ApprovalStatus(c.Query("status")),
		Page:         parseIntParam(c, "page", 1),
		PageSize:     parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	if initiatorID := c.Query("initiator_id"); initiatorID != "" {
		if id, err := strconv.Atoi(initiatorID); err == nil {
			filter.InitiatorID = &id
		}
	}

	resp, err := h.approvalService.ListApprovals(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) CancelApproval(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.approvalService.CancelApproval(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Calendar handlers

func (h *Handler) CreateEvent(c *gin.Context) {
	var req CreateCalendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.Title == "" {
		response.Error(c, apperrors.Required("title"))
		return
	}
	if req.OrganizerID == 0 {
		response.Error(c, apperrors.Required("organizer_id"))
		return
	}

	event, err := h.calendarService.CreateEvent(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, event)
}

func (h *Handler) GetEvent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	event, err := h.calendarService.GetEvent(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, event)
}

func (h *Handler) ListEvents(c *gin.Context) {
	filter := &CalendarEventFilter{
		Status:    c.Query("status"),
		StartDate: c.Query("start_date"),
		EndDate:   c.Query("end_date"),
		Page:      parseIntParam(c, "page", 1),
		PageSize:  parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	if organizerID := c.Query("organizer_id"); organizerID != "" {
		if id, err := strconv.Atoi(organizerID); err == nil {
			filter.OrganizerID = &id
		}
	}

	resp, err := h.calendarService.ListEvents(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) UpdateEvent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req CreateCalendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	event, err := h.calendarService.UpdateEvent(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, event)
}

func (h *Handler) CancelEvent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.calendarService.CancelEvent(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) CompleteEvent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.calendarService.CompleteEvent(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) AddAttendee(c *gin.Context) {
	eventID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req struct {
		EmployeeID int `json:"employee_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.EmployeeID <= 0 {
		response.Error(c, apperrors.Required("employee_id"))
		return
	}

	err = h.calendarService.AddAttendee(c.Request.Context(), eventID, req.EmployeeID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) RemoveAttendee(c *gin.Context) {
	eventID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	employeeID, err := strconv.Atoi(c.Param("employee_id"))
	if err != nil {
		response.Error(c, apperrors.Param("employee_id"))
		return
	}

	err = h.calendarService.RemoveAttendee(c.Request.Context(), eventID, employeeID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) GetUpcomingEvents(c *gin.Context) {
	employeeIDStr := c.Query("employee_id")
	if employeeIDStr == "" {
		response.Error(c, apperrors.Param("employee_id"))
		return
	}

	employeeID, err := strconv.Atoi(employeeIDStr)
	if err != nil {
		response.Error(c, apperrors.Param("employee_id"))
		return
	}

	events, err := h.calendarService.GetEmployeeUpcomingEvents(c.Request.Context(), employeeID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, events)
}

// Notification handlers

func (h *Handler) SendNotification(c *gin.Context) {
	var req SendNotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.Content == "" {
		response.Error(c, apperrors.Required("content"))
		return
	}

	notification, err := h.notificationService.SendNotification(c.Request.Context(), &req, currentUserIDPtr(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, notification)
}

func (h *Handler) GetNotification(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	notification, err := h.notificationService.GetNotification(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if notification == nil {
		response.Error(c, ErrNotificationNotFound)
		return
	}

	response.OK(c, notification)
}

func (h *Handler) ListNotifications(c *gin.Context) {
	page, pageSize := pagination.Normalize(parseIntParam(c, "page", 1), parseIntParam(c, "page_size", 20))

	notifications, total, err := h.notificationService.ListNotifications(c.Request.Context(), page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{
		"items":     notifications,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// Org sync handlers

func (h *Handler) SyncDepartments(c *gin.Context) {
	triggeredBy := currentUserID(c)
	record, err := h.orgSyncService.StartDepartments(c.Request.Context(), triggeredBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
}

func (h *Handler) SyncEmployees(c *gin.Context) {
	triggeredBy := currentUserID(c)
	record, err := h.orgSyncService.StartEmployees(c.Request.Context(), triggeredBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
}

func (h *Handler) ListPendingChanges(c *gin.Context) {
	filter := &PendingChangeFilter{
		Status:     c.Query("status"),
		EntityType: c.Query("entity_type"),
		Sort:       c.Query("sort"),
		Order:      c.Query("order"),
		Page:       parseIntParam(c, "page", 1),
		PageSize:   parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	if syncRecordID := c.Query("sync_record_id"); syncRecordID != "" {
		if id, err := strconv.Atoi(syncRecordID); err == nil {
			filter.SyncRecordID = &id
		}
	}

	filter.AllowedEntityTypes = h.allowedEntityTypes(c)
	if filter.EntityType != "" && !contains(filter.AllowedEntityTypes, filter.EntityType) {
		response.Error(c, apperrors.Forbidden)
		return
	}

	resp, err := h.orgSyncService.ListPendingChanges(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) GetPendingChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	change, err := h.orgSyncService.GetPendingChange(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	// A change of a kind the user may not handle looks exactly like one that does not exist.
	if change == nil || !h.authz.HasDBPermission(c, permForEntity(change.EntityType)) {
		response.Error(c, ErrChangeNotFound)
		return
	}

	response.OK(c, change)
}

func (h *Handler) ApprovePendingChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	if !h.canHandleChange(c, id) {
		response.Error(c, ErrChangeNotFound)
		return
	}

	err = h.orgSyncService.ApprovePendingChange(c.Request.Context(), id, currentUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"id": id, "status": "approved"})
}

// LinkPendingChange handles POST /sync/pending/:id/link {"employee_id": N}: the reviewer says a staged new member is
// an existing local employee, so it is reviewed (and approved) as that employee instead of creating a new record.
func (h *Handler) LinkPendingChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	if !h.canHandleChange(c, id) {
		response.Error(c, ErrChangeNotFound)
		return
	}
	var req struct {
		EmployeeID int `json:"employee_id" binding:"required,gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	change, err := h.orgSyncService.LinkEmployeeChange(c.Request.Context(), id, req.EmployeeID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, change)
}

func (h *Handler) RejectPendingChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	if !h.canHandleChange(c, id) {
		response.Error(c, ErrChangeNotFound)
		return
	}

	err = h.orgSyncService.RejectPendingChange(c.Request.Context(), id, currentUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"id": id, "status": "rejected"})
}

func (h *Handler) ApproveAllNew(c *gin.Context) {
	var req struct {
		SyncRecordID int `json:"sync_record_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.SyncRecordID == 0 {
		response.Error(c, apperrors.Required("sync_record_id"))
		return
	}

	result, err := h.orgSyncService.ApproveAllNew(c.Request.Context(), req.SyncRecordID, currentUserID(c), h.allowedEntityTypes(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"synced_record_id": req.SyncRecordID, "applied": result.Applied, "skipped": result.Skipped})
}

func (h *Handler) GetSyncRecord(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	record, err := h.orgSyncService.GetSyncRecord(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if record == nil || !recordVisible(record, h.allowedEntityTypes(c)) {
		response.Error(c, ErrSyncRecordNotFound)
		return
	}

	response.OK(c, record)
}

func (h *Handler) ListSyncRecords(c *gin.Context) {
	_, limit := pagination.Normalize(1, parseIntParam(c, "limit", 20))

	records, err := h.orgSyncService.ListSyncRecords(c.Request.Context(), limit, h.allowedEntityTypes(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, records)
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

func currentUserID(c *gin.Context) string {
	return auth.GetUserID(c)
}

func currentUserIDPtr(c *gin.Context) *int {
	id, err := strconv.Atoi(auth.GetUserID(c))
	if err != nil {
		return nil
	}
	return &id
}
func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// GetDepartmentMap handles GET /wecom/sync/department-map.
func (h *Handler) GetDepartmentMap(c *gin.Context) {
	view, err := h.orgSyncService.ListDepartmentMap(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// SaveDepartmentMap handles PUT /wecom/sync/department-map: {"changes":[{"wx_dept_id":55,"department_id":12}, ...]};
// a null department_id removes the mapping.
func (h *Handler) SaveDepartmentMap(c *gin.Context) {
	var req struct {
		Changes []DepartmentMapChange `json:"changes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if err := h.orgSyncService.SaveDepartmentMap(c.Request.Context(), auth.GetUserID(c), req.Changes); err != nil {
		response.Error(c, err)
		return
	}
	h.GetDepartmentMap(c)
}

// GetDepartmentDiff handles GET /wecom/sync/department-diff.
func (h *Handler) GetDepartmentDiff(c *gin.Context) {
	view, err := h.orgSyncService.ListDepartmentDiff(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// ApplyDepartmentDiff handles POST /wecom/sync/department-diff: {"names":[12,13],"moves":[14]} (local department ids).
func (h *Handler) ApplyDepartmentDiff(c *gin.Context) {
	var req DepartmentDiffApply
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	res, err := h.orgSyncService.ApplyDepartmentDiff(c.Request.Context(), auth.GetUserID(c), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

// PreviewEmployeeDepartments handles GET /wecom/sync/department-map/employees: what applying would do.
func (h *Handler) PreviewEmployeeDepartments(c *gin.Context) {
	sum, err := h.orgSyncService.PreviewEmployeeDepartments(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, sum)
}

// ApplyEmployeeDepartments handles POST /wecom/sync/department-map/employees.
func (h *Handler) ApplyEmployeeDepartments(c *gin.Context) {
	sum, err := h.orgSyncService.ApplyEmployeeDepartments(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, sum)
}
