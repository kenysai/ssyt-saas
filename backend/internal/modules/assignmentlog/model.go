package assignmentlog

import (
	"encoding/json"
	"time"
)

// Item is one log row as the API returns it. before/after hold only the values that changed (see the migration
// 000050 and the design notes); the client renders them in the user's language, so no sentence is stored.
type Item struct {
	ID                   int64           `json:"id"`
	OccurredAt           time.Time       `json:"occurred_at"`
	Action               Action          `json:"action"`
	EmployeeID           int             `json:"employee_id"`
	EmployeeName         string          `json:"employee_name"`
	EmployeeNo           *string         `json:"employee_no"`
	ProjectID            *int            `json:"project_id"`
	ProjectName          *string         `json:"project_name"`
	ToProjectID          *int            `json:"to_project_id"`
	ToProjectName        *string         `json:"to_project_name"`
	AssignmentID         *int            `json:"assignment_id"`
	RelatedAssignmentIDs []int           `json:"related_assignment_ids"`
	BatchID              *string         `json:"batch_id"`
	EffectiveDate        *string         `json:"effective_date"`
	Before               json.RawMessage `json:"before"`
	After                json.RawMessage `json:"after"`
	Remark               *string         `json:"remark"`
	OperatorID           *string         `json:"operator_id"`
	// OperatorName is nil when the operator is unknown (rows rebuilt from older data).
	OperatorName *string `json:"operator_name"`
	Source       string  `json:"source"` // live | backfill
}

// ListResponse is a page of log rows.
type ListResponse struct {
	Items    []Item `json:"items"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

// ListParams are the raw query-string values of GET /allocations/changes; the service validates them.
type ListParams struct {
	Project, Employee, Operator, Remark string
	ProjectID, EmployeeID               string
	Action                              string // comma separated
	StartDate, EndDate                  string // YYYY-MM-DD, Beijing days
	HasRemark                           string
	Source                              string
	Sort, Order                         string
	Page, PageSize                      int
}

// Filter is ListParams after validation.
type Filter struct {
	Project, Employee, Operator, Remark string
	ProjectID, EmployeeID               *int
	Actions                             []Action
	// From is the first instant, To the first instant after the range (half open).
	From, To  *time.Time
	HasRemark bool
	Source    string
	Sort      string // occurred_at | effective_date
	Desc      bool
	Page      int
	PageSize  int
}

// AddRemarkRequest attaches a free-text remark to a person, optionally to one of their projects or assignments.
type AddRemarkRequest struct {
	EmployeeID   int    `json:"employee_id"`
	ProjectID    int    `json:"project_id,omitempty"`
	AssignmentID int    `json:"assignment_id,omitempty"`
	Remark       string `json:"remark"`
}
