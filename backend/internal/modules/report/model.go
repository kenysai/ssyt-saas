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
	ClientShortName *string  `json:"client_short_name"`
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
	// The company we are: OwnCompanyID is the company wearing the is_own marker (0 when none does),
	// OwnCompanyName what it calls itself, and OwnCompanyEmployees the people of it employed today — so the
	// dashboard can say how much of the roster is ours.
	OwnCompanyID        int    `json:"own_company_id"`
	OwnCompanyName      string `json:"own_company_name"`
	OwnCompanyEmployees int    `json:"own_company_employees"`
}

// DashboardAttention is what is about to go wrong and has not yet; company-wide figures only.
type DashboardAttention struct {
	ProjectsEndingSoon  int `json:"projects_ending_30d"`   // running projects whose estimated end date is within the next 30 days
	AssetsBorrowOverdue int `json:"assets_borrow_overdue"` // assets out on a loan that is past its due date
	// the same projects as ProjectsEndingSoon, soonest first (at most EndingProjectsLimit); long partnerships end
	// rarely, so they are listed rather than charted
	EndingProjects []EndingProject `json:"ending_projects"`
	// running projects with no estimated end date: without it nothing above can warn about them
	ProjectsMissingEnd int `json:"projects_missing_end_date"`
}

// EndingProjectsLimit caps the list of projects ending soon on the dashboard.
const EndingProjectsLimit = 10

type EndingProject struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	EstimatedEndDate string `json:"estimated_end_date"` // YYYY-MM-DD
}

// LabelCount is one slice of a structure of the active staff. An empty Label means "not filled in".
type LabelCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// UnitStructureItem is the active headcount of one top-level department (business unit), split by what they do now.
// Name is empty for people with no department.
type UnitStructureItem struct {
	Name  string `json:"name"`
	Busy  int    `json:"busy"`  // project resources with an active assignment today
	Idle  int    `json:"idle"`  // project resources with none
	Other int    `json:"other"` // not project resources (support staff)
}

// ClientShareItem is the effort one client takes: the allocation of everyone working on its projects, in full-time
// equivalents (100% = 1).
type ClientShareItem struct {
	Name      string  `json:"name"`
	ShortName string  `json:"short_name"`
	FTE       float64 `json:"fte"`
}

type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

type DashboardResponse struct {
	// Scoped: the request is limited to some departments. Only what belongs to people can be limited to them, so
	// the figures of projects, clients, assets and recruitment are left out (zero or empty), not shown company-wide.
	Scoped              bool                `json:"scoped"`
	Stats               DashboardStats      `json:"stats"`
	Attention           DashboardAttention  `json:"attention"`
	PositionStructure   []LabelCount        `json:"position_structure"` // active staff by position, largest first
	LevelStructure      []LabelCount        `json:"level_structure"`    // active staff by company level, junior to expert
	UnitStructure       []UnitStructureItem `json:"unit_structure"`     // active staff by business unit, largest first
	ClientShare         []ClientShareItem   `json:"client_share"`       // effort by client, largest first
	RecruitmentPipeline []StatusCount       `json:"recruitment_pipeline"`
}

// deptRow is the raw department-summary row before ordering.
type deptRow struct {
	ID       int
	ParentID *int
	Report   DepartmentSummaryReport
}

// EmployeeMeta is the extra employee data the allocation report needs.
type EmployeeMeta struct {
	EmployeeNo string
	BaseLevel  *string
}

// BenchOverloadReport is one employee row in the Bench & Overload warning report.
type BenchOverloadReport struct {
	EmployeeID      int                 `json:"employee_id"`
	EmployeeName    string              `json:"employee_name"`
	EmployeeNo      string              `json:"employee_no"`
	BaseLevel       *string             `json:"base_level"`
	DepartmentName  *string             `json:"department_name"`
	TotalAllocation int                 `json:"total_allocation"`
	Category        string              `json:"category"` // idle (0%), under (1-99%), over (>100%)
	ProjectCount    int                 `json:"project_count"`
	Projects        []ProjectRef        `json:"projects"`
	Month           string              `json:"month"`
	PeriodStart     string              `json:"period_start"`
	PeriodEnd       string              `json:"period_end"`
	Months          int                 `json:"months"`
	AbnormalMonths  []AbnormalMonthItem `json:"abnormal_months"`
}

type BenchOverloadFilter struct {
	Month        string
	StartMonth   string
	EndMonth     string
	DepartmentID int
	Category     string // "", "idle", "under", "over"
	Page         int
	PageSize     int
}

// ClientManmonthItem is one project-period aggregation row in the Client & Project Man-Month Matrix report.
type ClientManmonthItem struct {
	ProjectID       int                `json:"project_id"`
	ProjectName     string             `json:"project_name"`
	ProjectCode     *string            `json:"project_code"`
	ClientID        *int               `json:"client_id"`
	ClientName      *string            `json:"client_name"`
	ClientShortName *string            `json:"client_short_name"`
	BillingType     string             `json:"billing_type"`
	Status          string             `json:"status"`
	EmployeeCount   int                `json:"employee_count"`
	TotalManMonths  float64            `json:"total_man_months"`
	MonthlyManMonth map[string]float64 `json:"monthly_man_months"`
}

type ClientManmonthFilter struct {
	Month      string
	StartMonth string
	EndMonth   string
	ClientID   int
	ProjectID  int
	Page       int
	PageSize   int
}

// HeadcountStructureItem is one department row in the Headcount & Turnover / Level Structure report.
type HeadcountStructureItem struct {
	DepartmentID    int     `json:"department_id"`
	DepartmentName  string  `json:"department_name"`
	Depth           int     `json:"depth"`
	ActiveHeadcount int     `json:"active_headcount"`
	NewHires        int     `json:"new_hires"`
	Resignations    int     `json:"resignations"`
	NetChange       int     `json:"net_change"`
	TurnoverRate    float64 `json:"turnover_rate"`
	InternCount     int     `json:"intern_count"`
	JuniorCount     int     `json:"junior_count"`
	MidCount        int     `json:"mid_count"`
	SeniorCount     int     `json:"senior_count"`
	StaffCount      int     `json:"staff_count"`
	ExpertCount     int     `json:"expert_count"`
}

type HeadcountStructureFilter struct {
	Month        string
	StartMonth   string
	EndMonth     string
	DepartmentID int
	Page         int
	PageSize     int
}

// UncertifiedMember is an assigned employee who lacks the project/client certification.
type UncertifiedMember struct {
	EmployeeID   int     `json:"employee_id"`
	EmployeeName string  `json:"employee_name"`
	EmployeeNo   string  `json:"employee_no"`
	ProjectLevel *string `json:"project_level"`
}

// CertificationCoverageItem is one project row in the Client/Project Certification Coverage report.
type CertificationCoverageItem struct {
	ProjectID          int                 `json:"project_id"`
	ProjectName        string              `json:"project_name"`
	ProjectCode        *string             `json:"project_code"`
	ClientID           *int                `json:"client_id"`
	ClientName         *string             `json:"client_name"`
	ClientShortName    *string             `json:"client_short_name"`
	Status             string              `json:"status"`
	RequiredCertLevels []string            `json:"required_cert_levels"`
	ActiveMemberCount  int                 `json:"active_member_count"` // members holding an assignment today
	CertifiedCount     int                 `json:"certified_count"`
	UncertifiedCount   int                 `json:"uncertified_count"`
	CoverageRate       float64             `json:"coverage_rate"`
	UncertifiedMembers []UncertifiedMember `json:"uncertified_members"`
}

type CertificationCoverageFilter struct {
	ClientID int
	Status   string
	Page     int
	PageSize int
}

// ProjectChurnItem is one project row in the Project Churn / Stability report.
type ProjectChurnItem struct {
	ProjectID       int     `json:"project_id"`
	ProjectName     string  `json:"project_name"`
	ProjectCode     *string `json:"project_code"`
	ClientID        *int    `json:"client_id"`
	ClientName      *string `json:"client_name"`
	ClientShortName *string `json:"client_short_name"`
	Status          string  `json:"status"`
	CurrentMembers  int     `json:"current_members"` // members holding an assignment today
	JoinedCount     int     `json:"joined_count"`
	LeftCount       int     `json:"left_count"`
	TransferredIn   int     `json:"transferred_in"`
	TransferredOut  int     `json:"transferred_out"`
	RebalancedCount int     `json:"rebalanced_count"`
	ChurnRate       float64 `json:"churn_rate"`
}

type ProjectChurnFilter struct {
	Month      string
	StartMonth string
	EndMonth   string
	ClientID   int
	Status     string
	Page       int
	PageSize   int
}
