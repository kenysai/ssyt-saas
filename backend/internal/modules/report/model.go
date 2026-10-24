package report

// Metric names accepted by monthly-trend.
const (
	MetricActiveEmployees  = "active_employees"
	MetricActiveProjects   = "active_projects"
	MetricNewCandidates    = "new_candidates"
	MetricHiredCount       = "hired_count"
	MetricAllocationIssues = "allocation_issues"
	MaxPageSize            = 100
	defaultPageSize        = 20
)

// Paged is the paged response body shared by the list reports.
type Paged[T any] struct {
	Items      []T `json:"items"`
	Total      int `json:"total"`
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalPages int `json:"total_pages"`
}

// ProjectRef is one project line of an employee allocation row.
type ProjectRef struct {
	ProjectID   int    `json:"project_id"`
	ProjectName string `json:"project_name"`
	Allocation  int    `json:"allocation"`
}

// AbnormalMonthItem is a month whose total is not 100.
type AbnormalMonthItem struct {
	Month           string `json:"month"`
	TotalAllocation int    `json:"total_allocation"`
}

type EmployeeAllocationReport struct {
	EmployeeID      int                 `json:"employee_id"`
	EmployeeName    string              `json:"employee_name"`
	EmployeeNo      string              `json:"employee_no"`
	DepartmentName  *string             `json:"department_name"`
	TotalAllocation int                 `json:"total_allocation"`
	ProjectCount    int                 `json:"project_count"`
	Projects        []ProjectRef        `json:"projects"`
	IsValid         bool                `json:"is_valid"`
	Month           string              `json:"month"`
	PeriodStart     string              `json:"period_start"`
	PeriodEnd       string              `json:"period_end"`
	Months          int                 `json:"months"`
	AbnormalMonths  []AbnormalMonthItem `json:"abnormal_months"`
}

// EmployeeAllocationFilter: Month / StartMonth+EndMonth select the period.
type EmployeeAllocationFilter struct {
	Month        string
	StartMonth   string
	EndMonth     string
	DepartmentID int // 0 = all
	EmployeeID   int // 0 = all
	Page         int
	PageSize     int
}

type ProjectSummaryReport struct {
	ProjectID       int      `json:"project_id"`
	ProjectName     string   `json:"project_name"`
	ProjectCode     *string  `json:"project_code"`
	ClientName      *string  `json:"client_name"`
	Status          string   `json:"status"`
	Phase           *string  `json:"phase"`
	OwnerName       *string  `json:"owner_name"`
	StartDate       *string  `json:"start_date"`
	EndDate         *string  `json:"end_date"`
	ContractAmount  *float64 `json:"contract_amount"`
	EmployeeCount   int      `json:"employee_count"`
	TotalAllocation int      `json:"total_allocation"`
}

type ProjectSummaryFilter struct {
	Status   string
	ClientID int
	OwnerID  int
	Page     int
	PageSize int
}

type DepartmentSummaryReport struct {
	DepartmentID       int     `json:"department_id"`
	DepartmentName     string  `json:"department_name"`
	Depth              int     `json:"depth"`
	EmployeeCount      int     `json:"employee_count"`
	ActiveProjectCount int     `json:"active_project_count"`
	TotalAllocation    int     `json:"total_allocation"`
	AvgAllocation      float64 `json:"avg_allocation"`
}

type MonthlyTrendPoint struct {
	Month string  `json:"month"`
	Value float64 `json:"value"`
}

type MonthlyTrendReport struct {
	Metric  string              `json:"metric"`
	Data    []MonthlyTrendPoint `json:"data"`
	Total   float64             `json:"total"`
	Average float64             `json:"average"`
	Trend   string              `json:"trend"`
}

type DashboardStats struct {
	TotalEmployees   int `json:"total_employees"`
	ActiveEmployees  int `json:"active_employees"`
	TotalProjects    int `json:"total_projects"`
	ActiveProjects   int `json:"active_projects"`
	TotalClients     int `json:"total_clients"`
	OpenPositions    int `json:"open_positions"`
	PendingApprovals int `json:"pending_approvals"`
	AllocationIssues int `json:"allocation_issues"` // active employees whose total allocation is not 100%: the three below added up
	AllocationOver   int `json:"allocation_over"`   // more than 100%
	AllocationIdle   int `json:"allocation_idle"`   // nothing at all
	AllocationUnder  int `json:"allocation_under"`  // something, but under 100%
}

// DashboardAttention is what is about to go wrong and has not yet; company-wide figures only.
type DashboardAttention struct {
	ProjectsEndingSoon  int `json:"projects_ending_30d"`   // running projects whose estimated end date is within the next 30 days
	AssetsBorrowOverdue int `json:"assets_borrow_overdue"` // assets out on a loan that is past its due date
}

type AllocationSummaryItem struct {
	Name          string  `json:"name"`
	EmployeeCount int     `json:"employee_count"`
	AvgAllocation float64 `json:"avg_allocation"`
}

type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

type DashboardResponse struct {
	// Scoped: the request is limited to some departments. Only what belongs to people can be limited to them, so
	// the figures of projects, clients, assets and recruitment are left out (zero or empty), not shown company-wide.
	Scoped                    bool                    `json:"scoped"`
	Stats                     DashboardStats          `json:"stats"`
	Attention                 DashboardAttention      `json:"attention"`
	AllocationSummary         []AllocationSummaryItem `json:"allocation_summary"`
	ProjectStatusDistribution []StatusCount           `json:"project_status_distribution"`
	RecruitmentPipeline       []StatusCount           `json:"recruitment_pipeline"`
}

// deptRow is the raw department-summary row before ordering.
type deptRow struct {
	ID       int
	ParentID *int
	Report   DepartmentSummaryReport
}

// EmployeeMeta is the extra employee data the allocation report needs.
type EmployeeMeta struct {
	EmployeeNo     string
	DepartmentID   *int
	DepartmentName *string
}
