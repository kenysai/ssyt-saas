package allocation

import (
	"time"
)

// AssignmentStatus represents the status of a project assignment
type AssignmentStatus string

const (
	AssignmentStatusActive   AssignmentStatus = "active"
	AssignmentStatusLeft      AssignmentStatus = "left"
	AssignmentStatusPlanned   AssignmentStatus = "planned"
	AssignmentStatusSuspended AssignmentStatus = "suspended"
)

// ProjectAssignment represents an employee assigned to a project
type ProjectAssignment struct {
	ID                 int              `json:"id"`
	EmployeeID         int              `json:"employee_id"`
	ProjectID          int              `json:"project_id"`
	Role               *string          `json:"role,omitempty"`
	Status             AssignmentStatus `json:"status"`
	JoinDate           time.Time        `json:"join_date"`
	LeaveDate          *time.Time       `json:"leave_date,omitempty"`
	PlannedLeave       *time.Time       `json:"planned_leave,omitempty"`
	AllocationPct      int              `json:"allocation_pct"`                  // 0-100
	ProjectLevel       *string          `json:"project_level,omitempty"`         // 员工在该项目的等级
	ExternalEmployeeNo    *string                         `json:"external_employee_no,omitempty"`  // 客户侧外包工号
	BusinessDomain        *string                         `json:"business_domain,omitempty"`       // 业务域/子模块/方向
	ClientContact         *string                         `json:"client_contact,omitempty"`        // 客户对接人/主管
	MentorName            *string                         `json:"mentor_name,omitempty"`           // 客户侧导师
	Notes                 *string                         `json:"notes,omitempty"`
	TrackingNoteCount     int                             `json:"tracking_note_count"`             // 可编辑追踪记录数
	LatestTrackingNote    *string                         `json:"latest_tracking_note,omitempty"`  // 最新一条追踪记录内容
	PinnedTrackingNote    bool                            `json:"pinned_tracking_note"`            // 是否有置顶待核对事项
	ProjectCertifications []*EmployeeProjectCertification `json:"project_certifications,omitempty"`
	ClientCertifications  []*EmployeeClientCertification  `json:"client_certifications,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
	DeletedAt          *time.Time       `json:"deleted_at,omitempty"`

	// Related data
	Employee *EmployeeInfo `json:"employee,omitempty"`
	Project  *ProjectInfo  `json:"project,omitempty"`
}

// AllocationAdjustment represents a correction to historical allocation
type AllocationAdjustment struct {
	ID            int        `json:"id"`
	AssignmentID  int        `json:"assignment_id"`
	EmployeeID    int        `json:"employee_id"`
	ProjectID     int        `json:"project_id"`
	Month         time.Time  `json:"month"` // First day of the month
	OriginalPct   int        `json:"original_pct"`
	AdjustedPct   int        `json:"adjusted_pct"`
	Reason        string     `json:"reason"`
	ApprovedBy    *int       `json:"approved_by,omitempty"`
	ApprovedAt    *time.Time `json:"approved_at,omitempty"`
	CreatedBy     string     `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`

	// Related data
	Employee *EmployeeInfo `json:"employee,omitempty"`
	Project  *ProjectInfo  `json:"project,omitempty"`
}

// AllocationSnapshot stores monthly allocation state for an employee
type AllocationSnapshot struct {
	ID           int        `json:"id"`
	EmployeeID   int        `json:"employee_id"`
	Month        time.Time  `json:"month"` // First day of the month
	TotalPct     int        `json:"total_pct"`
	IsValid      bool       `json:"is_valid"`
	Projects     []ProjectAllocation `json:"projects"`
	ComputedAt   time.Time  `json:"computed_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// ProjectAllocation represents allocation for a single project in a snapshot
type ProjectAllocation struct {
	AssignmentID int `json:"assignment_id"`
	ProjectID    int `json:"project_id"`
	Percentage   int `json:"percentage"`
}

// MonthlyAllocation represents computed allocation for a specific month
type MonthlyAllocation struct {
	EmployeeID   int                       `json:"employee_id"`
	EmployeeName string                    `json:"employee_name"`
	Month        time.Time                 `json:"month"`
	TotalPct     int                       `json:"total_pct"`
	IsValid      bool                      `json:"is_valid"`
	Projects     []ProjectAllocationDetail `json:"projects"`
	// DepartmentID and DepartmentName are where the month is reported against: the main department on its last day,
	// not today's. 0 when the month is not covered by a recorded department.
	DepartmentID   int    `json:"department_id,omitempty"`
	DepartmentName string `json:"department_name,omitempty"`
	// TodayState is where the person stands today (over, idle or under), on a range that includes today: the state the
	// dashboard counts, so its ?state= link lists exactly the rows it counted. Empty for anyone it did not count — a
	// person who is not employed today, or someone at exactly 100%.
	TodayState AllocationState `json:"today_state,omitempty"`
	// Period queries only: months whose total != 100, and how many months were aggregated.
	AbnormalMonths []AbnormalMonth `json:"abnormal_months,omitempty"`
	Months         int             `json:"months,omitempty"`
}

// AbnormalMonth is a month in which an employee's total allocation is not 100.
type AbnormalMonth struct {
	Month    string `json:"month"` // YYYY-MM
	TotalPct int    `json:"total_pct"`
}

// IssueMonth is an abnormal month inside a period anomaly.
type IssueMonth struct {
	Month     string `json:"month"` // YYYY-MM
	TotalPct  int    `json:"total_pct"`
	IssueType string `json:"issue_type"`
}

// ProjectAllocationDetail adds project details to allocation
type ProjectAllocationDetail struct {
	ProjectID   int    `json:"project_id"`
	ProjectName string `json:"project_name"`
	ProjectCode string `json:"project_code,omitempty"`
	Percentage  int    `json:"percentage"`
	Role        string `json:"role,omitempty"`
}

// EmployeeInfo for related data
type EmployeeInfo struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	EmployeeNo string `json:"employee_no"`
	// HireDate and ResignDate bound the months the employee is counted in: [HireDate, ResignDate), a NULL end being
	// "never". Only ListEmployeesForMonths fills them.
	HireDate   *time.Time `json:"-"`
	ResignDate *time.Time `json:"-"`
	// BaseLevel is the employee's level, which the internal settlement prices the month at. Only ListEmployedInMonth
	// fills it: the pages do not show it here.
	BaseLevel string `json:"base_level,omitempty"`
}

// ProjectInfo for related data
type ProjectInfo struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code,omitempty"`
	ClientID   int    `json:"client_id,omitempty"`
	ClientName string `json:"client_name,omitempty"`
}

// Request/Response types

type CreateAssignmentRequest struct {
	EmployeeID         int     `json:"employee_id"`
	ProjectID          int     `json:"project_id"`
	Role               string  `json:"role,omitempty" binding:"max=100"`
	JoinDate           string  `json:"join_date"` // YYYY-MM-DD
	PlannedLeave       string  `json:"planned_leave,omitempty"`
	AllocationPct      int     `json:"allocation_pct"` // 0-100
	ProjectLevel       string  `json:"project_level,omitempty" binding:"max=20"`
	ExternalEmployeeNo string  `json:"external_employee_no,omitempty" binding:"max=64"`
	BusinessDomain     string  `json:"business_domain,omitempty" binding:"max=100"`
	ClientContact      string  `json:"client_contact,omitempty" binding:"max=100"`
	MentorName         string  `json:"mentor_name,omitempty" binding:"max=100"`
	Notes              string  `json:"notes,omitempty"`
	// Rebalance must cover exactly the overlapping (parallel) assignments when any exist.
	Rebalance []AssignmentShare `json:"rebalance,omitempty"`
}

// AssignmentShare is one assignment's share of an employee's 100%.
type AssignmentShare struct {
	AssignmentID  int `json:"assignment_id"`
	AllocationPct int `json:"allocation_pct"`
}

// RebalanceRequest redistributes an employee's 100% across current/scheduled assignments.
type RebalanceRequest struct {
	EmployeeID int               `json:"employee_id"`
	Shares     []AssignmentShare `json:"shares"`
}

type UpdateAssignmentRequest struct {
	Role               *string `json:"role,omitempty" binding:"omitempty,max=100"`
	AllocationPct      *int    `json:"allocation_pct,omitempty"`
	PlannedLeave       *string `json:"planned_leave,omitempty"`
	ProjectLevel       *string `json:"project_level,omitempty" binding:"omitempty,max=20"` // 项目等级
	ExternalEmployeeNo *string `json:"external_employee_no,omitempty" binding:"omitempty,max=64"`
	BusinessDomain     *string `json:"business_domain,omitempty" binding:"omitempty,max=100"`
	ClientContact      *string `json:"client_contact,omitempty" binding:"omitempty,max=100"`
	MentorName         *string `json:"mentor_name,omitempty" binding:"omitempty,max=100"`
	Notes              *string `json:"notes,omitempty"`
}

type LeaveProjectRequest struct {
	LeaveDate string `json:"leave_date"` // YYYY-MM-DD
	Reason    string `json:"reason,omitempty"`
}

type CreateAdjustmentRequest struct {
	AssignmentID int    `json:"assignment_id"`
	Month        string `json:"month"` // YYYY-MM-DD (will use first day)
	AdjustedPct  int    `json:"adjusted_pct"`
	Reason       string `json:"reason"`
}

type AssignmentFilter struct {
	EmployeeID *int             `json:"employee_id,omitempty"`
	ProjectID  *int             `json:"project_id,omitempty"`
	Status     AssignmentStatus `json:"status,omitempty"`
	Page       int              `json:"page,omitempty"`
	PageSize   int              `json:"page_size,omitempty"`
}

type AllocationFilter struct {
	Month      string `json:"month,omitempty"` // YYYY-MM
	EmployeeID *int   `json:"employee_id,omitempty"`
	ProjectID  *int   `json:"project_id,omitempty"`
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
}

type AssignmentListResponse struct {
	Items    []*ProjectAssignment `json:"items"`
	Total    int                  `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"page_size"`
}

type AllocationListResponse struct {
	Items    []*MonthlyAllocation `json:"items"`
	Total    int                  `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"page_size"`
}

type AdjustmentListResponse struct {
	Items    []*AllocationAdjustment `json:"items"`
	Total    int                     `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
}

// Validation result types

type AllocationValidationResult struct {
	Month          time.Time                `json:"month"`
	TotalEmployees int                      `json:"total_employees"`
	ValidCount     int                      `json:"valid_count"`
	InvalidCount   int                      `json:"invalid_count"`
	Issues         []AllocationIssue        `json:"issues"`
}

type AllocationIssue struct {
	EmployeeID   int    `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	TotalPct     int    `json:"total_pct"`
	IssueType    string `json:"issue_type"` // "over_allocated", "under_allocated"
	Message      string `json:"message"`
	// Period queries only: the abnormal months.
	Months []IssueMonth `json:"months,omitempty"`
}

// EmployeeProjectCertification represents an employee's certification in a project
type EmployeeProjectCertification struct {
	ID          int        `json:"id"`
	EmployeeID  int        `json:"employee_id"`
	ProjectID   int        `json:"project_id"`
	Level       string     `json:"level"`       // 认证等级，如 L1, L2, L3
	CertifiedAt time.Time  `json:"certified_at"` // 认证时间
	Notes       *string    `json:"notes,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`

	// Related data
	Employee *EmployeeInfo `json:"employee,omitempty"`
	Project  *ProjectInfo  `json:"project,omitempty"`
}

// EmployeeClientCertification represents an employee's certification for a client
type EmployeeClientCertification struct {
	ID          int        `json:"id"`
	EmployeeID  int        `json:"employee_id"`
	ClientID    int        `json:"client_id"`
	Level       string     `json:"level"`       // 认证等级，如 L1, L2, L3
	CertifiedAt time.Time  `json:"certified_at"` // 认证时间
	Notes       *string    `json:"notes,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`

	// Related data
	Employee *EmployeeInfo `json:"employee,omitempty"`
	Client   *ClientInfo   `json:"client,omitempty"`
}

// ClientInfo for related data
type ClientInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CreateCertificationRequest is the request for creating a certification record
type CreateCertificationRequest struct {
	EmployeeID  int    `json:"employee_id" binding:"required"`
	ProjectID   int    `json:"project_id" binding:"required"`
	Level       string `json:"level" binding:"required,max=20"`
	CertifiedAt string `json:"certified_at" binding:"required"` // YYYY-MM-DD
	Notes       string `json:"notes"`
}

// CreateClientCertificationRequest is the request for creating a client certification record
type CreateClientCertificationRequest struct {
	EmployeeID  int    `json:"employee_id" binding:"required"`
	ClientID    int    `json:"client_id" binding:"required"`
	Level       string `json:"level" binding:"required,max=20"`
	CertifiedAt string `json:"certified_at" binding:"required"` // YYYY-MM-DD
	Notes       string `json:"notes"`
}

// UpdateCertificationRequest is the request for updating a certification record
type UpdateCertificationRequest struct {
	Level       string `json:"level,omitempty" binding:"max=20"`
	CertifiedAt string `json:"certified_at,omitempty"` // YYYY-MM-DD
	Notes       string `json:"notes"`
}

// CertificationListResponse represents certification list response
type CertificationListResponse struct {
	Items    []*EmployeeProjectCertification `json:"items"`
	Total    int                             `json:"total"`
	Page     int                             `json:"page"`
	PageSize int                             `json:"page_size"`
}

// ClientCertificationListResponse represents client certification list response
type ClientCertificationListResponse struct {
	Items    []*EmployeeClientCertification `json:"items"`
	Total    int                            `json:"total"`
	Page     int                            `json:"page"`
	PageSize int                            `json:"page_size"`
}

// EmployeeAllCertifications represents all certifications for an employee (client + project)
type EmployeeAllCertifications struct {
	ClientCertifications      []*EmployeeClientCertification  `json:"client_certifications"`
	ProjectCertifications     []*EmployeeProjectCertification `json:"project_certifications"`
	ClientCertificationsByClient map[int][]*EmployeeClientCertification `json:"client_certifications_by_client,omitempty"` // 按客户分组
	ProjectCertificationsByProject map[int][]*EmployeeProjectCertification `json:"project_certifications_by_project,omitempty"` // 按项目分组
}

// WithdrawAssignmentRequest is the body for withdrawing an assignment that was a mistake.
type WithdrawAssignmentRequest struct {
	Reason string `json:"reason"`
}

// WithdrawResult tells the caller what is left to do after a withdrawal.
type WithdrawResult struct {
	EmployeeID int `json:"employee_id"`
	// RebalanceNeeded: the employee's other assignments that ran over the same days no longer total 100%.
	RebalanceNeeded bool `json:"rebalance_needed"`
}

// TransferRequest moves an assignment's share, or part of it, to another project from a date. The old project's
// last day is the day before EffectiveDate and the new one starts on it, so no day counts twice or is lost.
type TransferRequest struct {
	TargetProjectID int    `json:"target_project_id"`
	EffectiveDate   string `json:"effective_date"`           // YYYY-MM-DD
	AllocationPct   int    `json:"allocation_pct,omitempty"` // share moved; 0 or all of it moves the whole assignment
	Role            string `json:"role,omitempty" binding:"max=100"`           // on the new project; default: the old role
	PlannedLeave    string `json:"planned_leave,omitempty"`  // on the new project
	Notes           string `json:"notes,omitempty"`          // on the new project
}

// TransferResult: From is the old assignment, now ended; To is the new one; Remaining is what stays on the old
// project from the effective date when only part of the share moved.
type TransferResult struct {
	From      *ProjectAssignment `json:"from"`
	To        *ProjectAssignment `json:"to"`
	Remaining *ProjectAssignment `json:"remaining,omitempty"`
}

// AssignmentTrackingNote represents an editable follow-up / tracking record for an employee on a project.
type AssignmentTrackingNote struct {
	ID           int        `json:"id"`
	EmployeeID   int        `json:"employee_id"`
	ProjectID    *int       `json:"project_id,omitempty"`
	AssignmentID *int       `json:"assignment_id,omitempty"`
	Category     string     `json:"category"`   // general, cert, billing, transfer, onboarding
	EventDate    string     `json:"event_date"` // YYYY-MM-DD
	Content      string     `json:"content"`
	IsPinned     bool       `json:"is_pinned"`
	CreatedBy    string     `json:"created_by"`
	UpdatedBy    string     `json:"updated_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"`

	EmployeeName string  `json:"employee_name,omitempty"`
	EmployeeNo   string  `json:"employee_no,omitempty"`
	ProjectName  *string `json:"project_name,omitempty"`
}

type TrackingNoteFilter struct {
	EmployeeID   *int   `json:"employee_id,omitempty"`
	ProjectID    *int   `json:"project_id,omitempty"`
	AssignmentID *int   `json:"assignment_id,omitempty"`
	Category     string `json:"category,omitempty"`
}

type CreateTrackingNoteRequest struct {
	EmployeeID   int    `json:"employee_id"`
	ProjectID    *int   `json:"project_id,omitempty"`
	AssignmentID *int   `json:"assignment_id,omitempty"`
	Category     string `json:"category,omitempty" binding:"max=30"`
	EventDate    string `json:"event_date,omitempty"` // YYYY-MM-DD, defaults to today
	Content      string `json:"content"`
	IsPinned     bool   `json:"is_pinned,omitempty"`
}

type UpdateTrackingNoteRequest struct {
	Category  *string `json:"category,omitempty" binding:"omitempty,max=30"`
	EventDate *string `json:"event_date,omitempty"` // YYYY-MM-DD
	Content   *string `json:"content,omitempty"`
	IsPinned  *bool   `json:"is_pinned,omitempty"`
}
