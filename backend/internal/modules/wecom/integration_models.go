package wecom

import (
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ApprovalType represents different approval types
type ApprovalType string

const (
	ApprovalTypeResignation  ApprovalType = "resignation"
	ApprovalTypeLeave        ApprovalType = "leave"
	ApprovalTypeOvertime     ApprovalType = "overtime"
	ApprovalTypeExpense      ApprovalType = "expense"
	ApprovalTypeRecruitment  ApprovalType = "recruitment"
)

// ApprovalStatus represents approval status
type ApprovalStatus string

const (
	ApprovalStatusPending  ApprovalStatus = "pending"
	ApprovalStatusApproved ApprovalStatus = "approved"
	ApprovalStatusRejected ApprovalStatus = "rejected"
	ApprovalStatusCanceled ApprovalStatus = "canceled"
)

// ApprovalRecord represents an approval record in our system
type ApprovalRecord struct {
	ID             int            `json:"id"`
	ApprovalType   ApprovalType   `json:"approval_type"`
	SpNo           string         `json:"sp_no"`         // WeCom approval number
	TemplateID     string         `json:"template_id"`
	InitiatorID    int            `json:"initiator_id"`  // Internal employee ID
	InitiatorWxID  string         `json:"initiator_wx_id"` // WeCom user ID
	Status         ApprovalStatus `json:"status"`
	BusinessID     *int           `json:"business_id,omitempty"` // Related business entity ID
	BusinessType   *string        `json:"business_type,omitempty"`
	Title          string         `json:"title"`
	FormData       string         `json:"form_data"` // JSON string of form data
	SubmittedAt    time.Time      `json:"submitted_at"`
	ApprovedAt     *time.Time     `json:"approved_at,omitempty"`
	CallbackData   *string        `json:"callback_data,omitempty"` // Raw callback data
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// CalendarEvent represents a calendar event
type CalendarEvent struct {
	ID           int        `json:"id"`
	Title        string     `json:"title"`
	Description  *string    `json:"description,omitempty"`
	StartTime    time.Time  `json:"start_time"`
	EndTime      time.Time  `json:"end_time"`
	Location     *string    `json:"location,omitempty"`
	OrganizerID  int        `json:"organizer_id"` // Internal employee ID
	OrganizerWxID string   `json:"organizer_wx_id"`
	CalendarID   string     `json:"calendar_id"` // WeCom calendar ID
	EventID      string     `json:"event_id"`    // WeCom event ID
	Status       string     `json:"status"`      // scheduled, completed, canceled
	Attendees    []CalendarAttendee `json:"attendees"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// CalendarAttendee represents an event attendee
type CalendarAttendee struct {
	ID          int    `json:"id"`
	EventID     int    `json:"event_id"`
	EmployeeID  int    `json:"employee_id"`
	EmployeeWxID string `json:"employee_wx_id"`
	Status      string `json:"status"` // invited, accepted, declined
}

// Notification represents a WeCom notification
type Notification struct {
	ID          int       `json:"id"`
	Type        string    `json:"type"` // message, card, announcement
	ToUsers     []string  `json:"to_users"` // WeCom user IDs
	ToParties  []int     `json:"to_parties"` // Department IDs
	Title       string    `json:"title"`
	Content     string    `json:"content"`
	URL         *string   `json:"url,omitempty"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
	Status      string    `json:"status"` // pending, sent, failed
	ErrorMsg    *string   `json:"error_msg,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// OrgSyncRecord represents an organization sync record
type OrgSyncRecord struct {
	ID         int       `json:"id"`
	SyncType   string    `json:"sync_type"` // department, employee, full
	Status     string    `json:"status"`    // running, completed, failed
	StartedAt  time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Details    *string   `json:"details,omitempty"` // JSON sync details
	ErrorMsg   *string   `json:"error_msg,omitempty"`
}

// Request/Response types

type InitiateApprovalRequest struct {
	ApprovalType ApprovalType `json:"approval_type"`
	InitiatorID  int          `json:"initiator_id"`
	BusinessID   int          `json:"business_id,omitempty"`
	BusinessType string       `json:"business_type,omitempty"`
	Title        string       `json:"title"`
	FormData     map[string]interface{} `json:"form_data"`
}

type ApprovalCallbackRequest struct {
	SpNo      string `json:"sp_no"`
	SpStatus  int    `json:"sp_status"` // 1=pending, 2=approved, 3=rejected, 4=canceled
	SpOp      int    `json:"sp_op"`     // 1=approve, 2=reject, 3=redirect
	Approver  string `json:"approver"`
	SpTxt     string `json:"sp_txt"`    // Approval comment
	Timestamp int64  `json:"timestamp"`
}

type CreateCalendarEventRequest struct {
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	StartTime   string    `json:"start_time"` // RFC3339
	EndTime     string    `json:"end_time"`   // RFC3339
	Location    string    `json:"location,omitempty"`
	OrganizerID int       `json:"organizer_id"`
	AttendeeIDs []int     `json:"attendee_ids,omitempty"`
}

type SendNotificationRequest struct {
	Type       string   `json:"type"`
	ToUsers    []string `json:"to_users,omitempty"` // WeCom user IDs or employee IDs
	ToParties  []int    `json:"to_parties,omitempty"`
	Title      string   `json:"title"`
	Content    string   `json:"content"`
	URL        string   `json:"url,omitempty"`
}

type SyncOrgRequest struct {
	SyncType string `json:"sync_type"` // department, employee, full
}

type ApprovalListResponse struct {
	Items    []*ApprovalRecord `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

type CalendarEventListResponse struct {
	Items    []*CalendarEvent `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

type ApprovalFilter struct {
	ApprovalType ApprovalType `json:"approval_type,omitempty"`
	Status       ApprovalStatus `json:"status,omitempty"`
	InitiatorID  *int         `json:"initiator_id,omitempty"`
	Page         int          `json:"page,omitempty"`
	PageSize     int          `json:"page_size,omitempty"`
}

type CalendarEventFilter struct {
	OrganizerID *int    `json:"organizer_id,omitempty"`
	Status      string  `json:"status,omitempty"`
	StartDate   string  `json:"start_date,omitempty"`
	EndDate     string  `json:"end_date,omitempty"`
	Page        int     `json:"page,omitempty"`
	PageSize    int     `json:"page_size,omitempty"`
}

// ApprovalIntegration handles WeCom approval integration
type ApprovalIntegration struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewApprovalIntegration(client *client.Client, pool *pgxpool.Pool) *ApprovalIntegration {
	return &ApprovalIntegration{client: client, pool: pool}
}

// CalendarIntegration handles WeCom calendar integration
type CalendarIntegration struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewCalendarIntegration(client *client.Client, pool *pgxpool.Pool) *CalendarIntegration {
	return &CalendarIntegration{client: client, pool: pool}
}