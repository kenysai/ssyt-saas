package wecom

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	approvalService     *ApprovalService
	calendarService     *CalendarService
	notificationService *NotificationService
	orgSyncService      *OrgSyncService
}

func NewHandler(
	approvalService *ApprovalService,
	calendarService *CalendarService,
	notificationService *NotificationService,
	orgSyncService *OrgSyncService,
) *Handler {
	return &Handler{
		approvalService:     approvalService,
		calendarService:     calendarService,
		notificationService: notificationService,
		orgSyncService:      orgSyncService,
	}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	// Approval / calendar / notification management, gated by wecom:manage.
	// NOTE: there is intentionally no approval-result callback route here.
	// WeCom cannot call a JWT-protected route, and a JWT-only route would let
	// any logged-in user forge approval results. A callback must be a public
	// route that verifies msg_signature and decrypts the payload.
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
		calendar.DELETE("/events/:id/attendees/:employeeID", h.RemoveAttendee)
		calendar.GET("/upcoming", h.GetUpcomingEvents)
	}

	// Notification routes
	notifications := r.Group("/notifications", manage)
	{
		notifications.GET("", h.ListNotifications)
		notifications.POST("", h.SendNotification)
		notifications.GET("/:id", h.GetNotification)
	}

	// Org sync routes (WeCom sync management, gated by wecom:sync)
	sync := r.Group("/sync", rbacMiddleware.RequireDBPermission("wecom:sync"))
	{
		sync.GET("/records", h.ListSyncRecords)
		sync.GET("/records/:id", h.GetSyncRecord)
		sync.POST("/departments", h.SyncDepartments)
		sync.POST("/employees", h.SyncEmployees)
		sync.POST("/full", h.SyncFull)

		sync.GET("/pending", h.ListPendingChanges)
		sync.GET("/pending/:id", h.GetPendingChange)
		sync.POST("/pending/:id/approve", h.ApprovePendingChange)
		sync.POST("/pending/:id/reject", h.RejectPendingChange)
		sync.POST("/pending/approve-all-new", h.ApproveAllNew)
	}
}

// Approval handlers

func (h *Handler) InitiateApproval(c *gin.Context) {
	var req InitiateApprovalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.InitiatorID == 0 {
		response.BadRequest(c, "initiator_id is required")
		return
	}
	if req.Title == "" {
		response.BadRequest(c, "title is required")
		return
	}
	if req.BusinessID == 0 {
		response.BadRequest(c, "business_id is required")
		return
	}
	if req.BusinessType == "" {
		response.BadRequest(c, "business_type is required")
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
		response.BadRequest(c, "invalid id")
		return
	}

	record, err := h.approvalService.GetApproval(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if record == nil {
		response.NotFound(c, "approval not found")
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
		response.BadRequest(c, "invalid id")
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
		response.BadRequest(c, err.Error())
		return
	}

	if req.Title == "" {
		response.BadRequest(c, "title is required")
		return
	}
	if req.OrganizerID == 0 {
		response.BadRequest(c, "organizer_id is required")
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
		response.BadRequest(c, "invalid id")
		return
	}

	event, err := h.calendarService.GetEvent(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "event not found" {
			response.NotFound(c, err.Error())
			return
		}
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
		response.BadRequest(c, "invalid id")
		return
	}

	var req CreateCalendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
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
		response.BadRequest(c, "invalid id")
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
		response.BadRequest(c, "invalid id")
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
		response.BadRequest(c, "invalid event id")
		return
	}

	var req struct {
		EmployeeID int `json:"employee_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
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
		response.BadRequest(c, "invalid event id")
		return
	}

	employeeID, err := strconv.Atoi(c.Param("employeeID"))
	if err != nil {
		response.BadRequest(c, "invalid employee id")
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
		response.BadRequest(c, "employee_id is required")
		return
	}

	employeeID, err := strconv.Atoi(employeeIDStr)
	if err != nil {
		response.BadRequest(c, "invalid employee_id")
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
		response.BadRequest(c, err.Error())
		return
	}

	if req.Content == "" {
		response.BadRequest(c, "content is required")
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
		response.BadRequest(c, "invalid id")
		return
	}

	notification, err := h.notificationService.GetNotification(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if notification == nil {
		response.NotFound(c, "notification not found")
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
	record, err := h.orgSyncService.SyncDepartments(c.Request.Context(), triggeredBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
}

func (h *Handler) SyncEmployees(c *gin.Context) {
	triggeredBy := currentUserID(c)
	record, err := h.orgSyncService.SyncEmployees(c.Request.Context(), triggeredBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
}

func (h *Handler) SyncFull(c *gin.Context) {
	triggeredBy := currentUserID(c)
	record, err := h.orgSyncService.SyncFull(c.Request.Context(), triggeredBy)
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
		Page:       parseIntParam(c, "page", 1),
		PageSize:   parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	if syncRecordID := c.Query("sync_record_id"); syncRecordID != "" {
		if id, err := strconv.Atoi(syncRecordID); err == nil {
			filter.SyncRecordID = &id
		}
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
		response.BadRequest(c, "invalid id")
		return
	}

	change, err := h.orgSyncService.GetPendingChange(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if change == nil {
		response.NotFound(c, "pending change not found")
		return
	}

	response.OK(c, change)
}

func (h *Handler) ApprovePendingChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.orgSyncService.ApprovePendingChange(c.Request.Context(), id, currentUserID(c))
	if errors.Is(err, ErrSyncTargetDeleted) {
		response.Conflict(c, err.Error())
		return
	}
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"id": id, "status": "approved"})
}

func (h *Handler) RejectPendingChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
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
		response.BadRequest(c, err.Error())
		return
	}
	if req.SyncRecordID == 0 {
		response.BadRequest(c, "sync_record_id is required")
		return
	}

	applied, err := h.orgSyncService.ApproveAllNew(c.Request.Context(), req.SyncRecordID, currentUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"synced_record_id": req.SyncRecordID, "applied": applied})
}

func (h *Handler) GetSyncRecord(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	record, err := h.orgSyncService.GetSyncRecord(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	if record == nil {
		response.NotFound(c, "sync record not found")
		return
	}

	response.OK(c, record)
}

func (h *Handler) ListSyncRecords(c *gin.Context) {
	_, limit := pagination.Normalize(1, parseIntParam(c, "limit", 20))

	records, err := h.orgSyncService.ListSyncRecords(c.Request.Context(), limit)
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