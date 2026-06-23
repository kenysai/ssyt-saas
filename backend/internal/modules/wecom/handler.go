package wecom

import (
	"strconv"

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

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	// Approval routes
	approvals := r.Group("/approvals")
	{
		approvals.GET("", h.ListApprovals)
		approvals.POST("", h.InitiateApproval)
		approvals.GET("/:id", h.GetApproval)
		approvals.PUT("/:id/cancel", h.CancelApproval)
		approvals.POST("/callback", h.HandleApprovalCallback)
	}

	// Calendar routes
	calendar := r.Group("/calendar")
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
	notifications := r.Group("/notifications")
	{
		notifications.GET("", h.ListNotifications)
		notifications.POST("", h.SendNotification)
		notifications.GET("/:id", h.GetNotification)
	}

	// Org sync routes
	sync := r.Group("/sync")
	{
		sync.GET("/records", h.ListSyncRecords)
		sync.GET("/records/:id", h.GetSyncRecord)
		sync.POST("/departments", h.SyncDepartments)
		sync.POST("/employees", h.SyncEmployees)
		sync.POST("/full", h.SyncFull)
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
		ApprovalType: ApprovalType(c.Query("type")),
		Status:       ApprovalStatus(c.Query("status")),
		Page:         parseIntParam(c, "page", 1),
		PageSize:     parseIntParam(c, "page_size", 20),
	}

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

func (h *Handler) HandleApprovalCallback(c *gin.Context) {
	var req ApprovalCallbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	err := h.approvalService.HandleCallback(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, nil)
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

	notification, err := h.notificationService.SendNotification(c.Request.Context(), &req)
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
	page := parseIntParam(c, "page", 1)
	pageSize := parseIntParam(c, "page_size", 20)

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
	record, err := h.orgSyncService.SyncDepartments(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
}

func (h *Handler) SyncEmployees(c *gin.Context) {
	record, err := h.orgSyncService.SyncEmployees(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
}

func (h *Handler) SyncFull(c *gin.Context) {
	record, err := h.orgSyncService.SyncFull(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, record)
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
	limit := parseIntParam(c, "limit", 20)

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