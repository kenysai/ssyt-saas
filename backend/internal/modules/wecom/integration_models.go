package wecom

import (
	"encoding/json"
	"time"
)

// ApprovalType represents different approval types. Values match the
// `approval_instances.business_type` column and the frontend contract.
type ApprovalType string

const (
	ApprovalTypeOffer       ApprovalType = "offer"
	ApprovalTypeResignation ApprovalType = "resignation"
	ApprovalTypeTransfer    ApprovalType = "transfer"
	ApprovalTypeLeave       ApprovalType = "leave"
	ApprovalTypeExpense     ApprovalType = "expense"
)

// ApprovalStatus represents approval status. Values match the
// `approval_instances.approval_status` column (WeCom calls cancellation "cancelled").
type ApprovalStatus string

const (
	ApprovalStatusPending   ApprovalStatus = "pending"
	ApprovalStatusApproved  ApprovalStatus = "approved"
	ApprovalStatusRejected  ApprovalStatus = "rejected"
	ApprovalStatusCancelled ApprovalStatus = "cancelled"
)

// ApprovalRecord mirrors the real `approval_instances` table shape (see
// migrations/000006_wecom.up.sql). WeCom's approval instance ID (sp_no) is
// stored in `wecom_instance_id`; form data lives in `raw_payload`.
type ApprovalRecord struct {
	ID                 int            `json:"id"`
	BusinessType       ApprovalType   `json:"business_type"`
	BusinessID         int            `json:"business_id"`
	WecomInstanceID    *string        `json:"wecom_instance_id,omitempty"`
	ApprovalStatus     ApprovalStatus `json:"approval_status"`
	Title              string         `json:"title"`
	InitiatorID        *int           `json:"initiator_id,omitempty"`
	ApproverUserids    []string       `json:"approver_userids,omitempty"`
	RawPayload         *string        `json:"raw_payload,omitempty"` // JSON object, for display
	StartedAt          time.Time      `json:"started_at"`
	CompletedAt        *time.Time     `json:"completed_at,omitempty"`
	CallbackReceivedAt *time.Time     `json:"callback_received_at,omitempty"`
}

// CalendarEvent mirrors the real `calendar_events` table (see
// migrations/000006_wecom.up.sql). It is a purely local event store — the
// WeCom client has no calendar API, so there is no outbound calendar sync.
type CalendarEvent struct {
	ID              int                `json:"id"`
	WecomCalendarID *string            `json:"wecom_calendar_id,omitempty"`
	Title           string             `json:"title"`
	Description     *string            `json:"description,omitempty"`
	OrganizerID     int                `json:"organizer_id"` // Internal employee ID
	StartTime       time.Time          `json:"start_time"`
	EndTime         time.Time          `json:"end_time"`
	Location        *string            `json:"location,omitempty"`
	MeetingURL      *string            `json:"meeting_url,omitempty"`
	Status          string             `json:"status"` // scheduled, cancelled, completed
	ReminderMinutes int                `json:"reminder_minutes"`
	IsAllDay        bool               `json:"is_all_day"`
	Attendees       []CalendarAttendee `json:"attendees"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// CalendarAttendee represents an event attendee. The WeCom guest user ID is
// derived from the employee's `wecom_userid` when needed; it is not stored on
// the attendee row.
type CalendarAttendee struct {
	ID             int        `json:"id"`
	EventID        int        `json:"event_id"`
	EmployeeID     int        `json:"employee_id"`
	ResponseStatus string     `json:"response_status"` // pending, accepted, declined, tentative
	RespondedAt    *time.Time `json:"responded_at,omitempty"`
}

// Notification mirrors the real `notifications` table (see
// migrations/000006_wecom.up.sql).
type Notification struct {
	ID               int        `json:"id"`
	NotificationType string     `json:"notification_type"` // text, markdown, template_card
	ToUsers          []string   `json:"to_userids"`        // WeCom user IDs
	ToParties        []string   `json:"to_partyids"`       // department IDs
	ToTags           []string   `json:"to_tagids"`         // tag IDs
	Content          string     `json:"content"`
	Title            *string    `json:"title,omitempty"`
	TemplateID       *string    `json:"template_id,omitempty"`
	SendStatus       string     `json:"send_status"` // pending, sent, failed
	ErrorMessage     *string    `json:"error_message,omitempty"`
	SentAt           *time.Time `json:"sent_at,omitempty"`
	CreatedBy        *int       `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// OrgSyncRecord represents an organization sync run, backed by the real
// wecom_sync_records table. A "sync" only computes and stages proposed
// changes (see PendingChange) — it never writes departments/employees
// directly; SuccessCount/FailCount count staged-vs-errored WeCom records, not
// applied writes.
type OrgSyncRecord struct {
	ID           int        `json:"id"`
	SyncType     string     `json:"sync_type"` // department, employee, full
	Status       string     `json:"status"`    // running, completed, failed
	TotalCount   int        `json:"total_count"`
	SuccessCount int        `json:"success_count"`
	FailCount    int        `json:"fail_count"`
	ErrorMessage *string    `json:"error_message,omitempty"`
	DetailsJSON  *string    `json:"details_json,omitempty"`
	StartedAt    time.Time  `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	TriggeredBy  *string    `json:"triggered_by,omitempty"`
}

// PendingChangeType distinguishes a brand-new WeCom record from one that
// matched an existing local record but has conflicting field values.
type PendingChangeType string

const (
	PendingChangeCreate   PendingChangeType = "create"
	PendingChangeConflict PendingChangeType = "conflict"
	// PendingChangeRemove proposes removing a record that WeCom no longer lists: a
	// soft-deleted department, or an employee unlinked from WeCom (never deleted).
	PendingChangeRemove PendingChangeType = "remove"
)

// PendingChangeStatus tracks human review of a staged change.
type PendingChangeStatus string

const (
	PendingChangeStatusPending  PendingChangeStatus = "pending"
	PendingChangeStatusApproved PendingChangeStatus = "approved"
	PendingChangeStatusRejected PendingChangeStatus = "rejected"
	// PendingChangeStatusSuperseded marks a proposal that a newer sync run replaced
	// before anyone reviewed it. It is kept for history and hidden from the queue.
	PendingChangeStatusSuperseded PendingChangeStatus = "superseded"
)

// PendingChange is a single staged create/update proposal from a WeCom org
// sync run (or a live contact-change callback), awaiting human approval
// before it is written to departments/employees.
type PendingChange struct {
	ID            int                 `json:"id"`
	SyncRecordID  int                 `json:"sync_record_id"`
	EntityType    string              `json:"entity_type"` // department, employee
	WecomID       string              `json:"wecom_id"`
	LocalEntityID *int                `json:"local_entity_id,omitempty"`
	ChangeType    PendingChangeType   `json:"change_type"`
	ProposedData  string              `json:"proposed_data"` // JSON object
	CurrentData   *string             `json:"current_data,omitempty"`
	DiffFields    []string            `json:"diff_fields"`
	Status        PendingChangeStatus `json:"status"`
	ReviewedBy    *string             `json:"reviewed_by,omitempty"`
	ReviewedAt    *time.Time          `json:"reviewed_at,omitempty"`
	CreatedAt     time.Time           `json:"created_at"`
}

// ApproveAllNewResult is what a batch approval did: how many staged changes it applied, and the ones it could not
// (a create whose write conflicts, a record that changed since staging) — those stay pending, and the review page says
// so instead of reporting a clean success over a list that still holds them.
type ApproveAllNewResult struct {
	Applied int                 `json:"applied"`
	Skipped []ApproveAllNewSkip `json:"skipped"`
}

// ApproveAllNewSkip names a staged change the batch could not apply, with the reason as the service saw it.
type ApproveAllNewSkip struct {
	ID         int    `json:"id"`
	EntityType string `json:"entity_type"`
	WecomID    string `json:"wecom_id"`
	Name       string `json:"name,omitempty"`
	Reason     string `json:"reason"`
}

// MarshalJSON sends proposed_data and current_data as JSON objects. They are held as JSON text, which would
// otherwise reach the client as a quoted string, so the review page could not read the member's name from it.
func (c PendingChange) MarshalJSON() ([]byte, error) {
	type plain PendingChange
	var current json.RawMessage
	if c.CurrentData != nil {
		current = json.RawMessage(*c.CurrentData)
	}
	return json.Marshal(struct {
		plain
		ProposedData json.RawMessage `json:"proposed_data"`
		CurrentData  json.RawMessage `json:"current_data,omitempty"`
	}{plain(c), json.RawMessage(c.ProposedData), current})
}

// PendingChangeFilter filters the pending-change review queue.
type PendingChangeFilter struct {
	SyncRecordID *int
	Status       string // "", pending, approved, rejected
	EntityType   string // "", department, employee
	// AllowedEntityTypes limits the result to the types the caller may handle. nil means
	// no limit is applied by the service (callers always set it from the user's
	// permissions); an empty non-nil slice matches nothing.
	AllowedEntityTypes []string
	Sort               string
	Order              string
	Page               int
	PageSize           int
}

// PendingChangeListResponse is the paginated response for ListPendingChanges.
type PendingChangeListResponse struct {
	Items                []*PendingChange  `json:"items"`
	Total                int               `json:"total"`
	Page                 int               `json:"page"`
	PageSize             int               `json:"page_size"`
	DepartmentNames      map[string]string `json:"department_names,omitempty"`
	LocalDepartmentNames map[string]string `json:"local_department_names,omitempty"`
	LocalEmployeeNames   map[string]string `json:"local_employee_names,omitempty"`
	// WxDepartmentMap is WeCom department id -> the path of the local department it is mapped to. A WeCom department
	// missing from it has no local counterpart yet: approving will not put anyone in it.
	WxDepartmentMap map[string]string `json:"wx_department_map,omitempty"`
}

// Request/Response types

type InitiateApprovalRequest struct {
	BusinessType    ApprovalType           `json:"business_type"`
	BusinessID      int                    `json:"business_id"`
	Title           string                 `json:"title" binding:"max=255"`
	InitiatorID     int                    `json:"initiator_id"`
	TemplateID      string                 `json:"template_id,omitempty" binding:"max=100"`
	FormData        map[string]interface{} `json:"form_data,omitempty"`
	ApproverUserids []string               `json:"approver_userids,omitempty"`
}

type ApprovalCallbackRequest struct {
	SpNo      string `json:"sp_no"`
	SpStatus  int    `json:"sp_status"` // 1=pending, 2=approved, 3=rejected, 4=canceled
	SpOp      int    `json:"sp_op"`     // 1=approve, 2=reject, 3=redirect
	Approver  string `json:"approver"`
	SpTxt     string `json:"sp_txt"` // Approval comment
	Timestamp int64  `json:"timestamp"`
}

type CreateCalendarEventRequest struct {
	Title       string `json:"title" binding:"max=255"`
	Description string `json:"description,omitempty"`
	StartTime   string `json:"start_time"` // RFC3339
	EndTime     string `json:"end_time"`   // RFC3339
	Location    string `json:"location,omitempty" binding:"max=255"`
	OrganizerID int    `json:"organizer_id"`
	AttendeeIDs []int  `json:"attendee_ids,omitempty"`
}

type SendNotificationRequest struct {
	NotificationType string   `json:"notification_type"`    // text, markdown, template_card
	ToUserids        []string `json:"to_userids,omitempty"` // WeCom user IDs or employee IDs
	ToPartyids       []string `json:"to_partyids,omitempty"`
	ToTagids         []string `json:"to_tagids,omitempty"`
	Title            string   `json:"title,omitempty" binding:"max=255"`
	Content          string   `json:"content"`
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
	BusinessType ApprovalType   `json:"type,omitempty"`
	Status       ApprovalStatus `json:"status,omitempty"`
	InitiatorID  *int           `json:"initiator_id,omitempty"`
	Page         int            `json:"page,omitempty"`
	PageSize     int            `json:"page_size,omitempty"`
}

type CalendarEventFilter struct {
	OrganizerID *int   `json:"organizer_id,omitempty"`
	Status      string `json:"status,omitempty"`
	StartDate   string `json:"start_date,omitempty"`
	EndDate     string `json:"end_date,omitempty"`
	Page        int    `json:"page,omitempty"`
	PageSize    int    `json:"page_size,omitempty"`
}
