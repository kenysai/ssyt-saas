package employee

import (
	"time"

	"github.com/dgt-saas/backend/internal/modules/employment"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// EmployeeStatus represents employee status
type EmployeeStatus string

const (
	StatusActive   EmployeeStatus = "active"
	StatusInactive EmployeeStatus = "inactive"
	StatusResigned EmployeeStatus = "resigned"
	StatusPending  EmployeeStatus = "pending"
)

// BaseLevel represents employee base level (company-wide)
type BaseLevel string

const (
	LevelIntern BaseLevel = "intern" // 实习
	LevelJunior BaseLevel = "junior" // 初级
	LevelMid    BaseLevel = "mid"    // 中级
	LevelSenior BaseLevel = "senior" // 高级
	LevelStaff  BaseLevel = "staff"  // 资深
	LevelExpert BaseLevel = "expert" // 专家
)

// Employee represents an employee entity
type Employee struct {
	ID               int            `json:"id"`
	Name             string         `json:"name"`
	EmployeeNo       string         `json:"employee_no"`
	WeComUserID      *string        `json:"wecom_userid,omitempty"`
	Email            *string        `json:"email,omitempty"`
	Phone            *string        `json:"phone,omitempty"`
	Telephone        *string        `json:"telephone,omitempty"` // 座机
	Avatar           *string        `json:"avatar,omitempty"`
	ThumbAvatar      *string        `json:"thumb_avatar,omitempty"` // 头像缩略图
	QRCode           *string        `json:"qrcode,omitempty"`       // 员工个人二维码
	Gender           *string        `json:"gender,omitempty"`
	EnglishName      *string        `json:"english_name,omitempty"` // 英文名
	Alias            *string        `json:"alias,omitempty"`        // 别名
	Position         *string        `json:"position,omitempty"`
	ExternalPosition *string        `json:"external_position,omitempty"`  // 对外职务
	MainDepartmentID *int           `json:"main_department_id,omitempty"` // 主部门ID
	HideMobile       bool           `json:"hide_mobile"`                  // 是否隐藏手机号
	BaseLevel        BaseLevel      `json:"base_level"`                   // 员工公司等级
	TechStack        []string       `json:"tech_stack"`                   // 技术栈
	Status           EmployeeStatus `json:"status"`
	CompanyID        *int           `json:"company_id,omitempty"`
	Company          *CompanyInfo   `json:"company,omitempty"`
	WorkplaceID      *int           `json:"workplace_id,omitempty"`
	Workplace        *WorkplaceInfo `json:"workplace,omitempty"`
	BaseCity         *string        `json:"base_city,omitempty"`     // Base地: the "other" channel, free text, suggestions come from base_cities
	DistrictCode     *string        `json:"district_code"`           // Base地: the dictionary province/city code; exclusive with BaseCity
	DistrictName     *string        `json:"district_name,omitempty"` // wrote as read: "浙江 / 杭州" (city), "香港" (province); nil = no code
	WeComStatus      *int           `json:"wecom_status,omitempty"`  // 企业微信状态: 1=已激活, 2=已禁用, 4=未激活, 5=退出企业
	HireDate         *time.Time     `json:"hire_date,omitempty"`
	ResignDate       *time.Time     `json:"resign_date,omitempty"`
	BirthDate        *time.Time     `json:"birth_date,omitempty"`
	IdentityNumber   *string        `json:"-"` // Encrypted, never expose
	Address          *string        `json:"address,omitempty"`
	EmergencyContact *string        `json:"emergency_contact,omitempty"`
	EmergencyPhone   *string        `json:"emergency_phone,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        *time.Time     `json:"deleted_at,omitempty"`

	// IsProjectResource keeps internal staff (admin/HR/finance, management) out of project input reports.
	IsProjectResource bool `json:"is_project_resource"`

	// Relations
	Departments []*EmployeeDepartment `json:"departments"`
	// Projects are the project assignments held today; filled by the list endpoint only.
	Projects []*ProjectInfo `json:"projects,omitempty"`

	// Computed fields
	DisplayTitle *string `json:"display_title,omitempty"` // 组合显示：等级+岗位（如"高级产品经理")
}

// EmployeeDepartment represents employee-department relationship
type EmployeeDepartment struct {
	ID           int             `json:"id"`
	EmployeeID   int             `json:"employee_id"`
	DepartmentID int             `json:"department_id"`
	IsPrimary    bool            `json:"is_primary"`
	Department   *DepartmentInfo `json:"department,omitempty"`
}

// CompanyInfo is lightweight company info
type CompanyInfo struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}

// WorkplaceInfo is lightweight workplace info; it is filled even for a workplace deleted after it was picked.
// ProjectInfo is one active project assignment of an employee, as shown in the list.
type ProjectInfo struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Code          string `json:"code,omitempty"`
	AssignmentID  int    `json:"assignment_id"`
	AllocationPct int    `json:"allocation_pct"`
	Role          string `json:"role,omitempty"`
	JoinDate      string `json:"join_date"` // YYYY-MM-DD
}

type WorkplaceInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// DepartmentInfo is lightweight department info
type DepartmentInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CreateEmployeeRequest is the request for creating an employee
type CreateEmployeeRequest struct {
	Name             string   `json:"name" binding:"required,max=255"`
	EmployeeNo       string   `json:"employee_no" binding:"max=50"` // optional: generated from the company rule when empty
	WeComUserID      string   `json:"wecom_userid" binding:"max=100"`
	Email            string   `json:"email" binding:"max=255"`
	Phone            string   `json:"phone" binding:"max=50"`
	Telephone        string   `json:"telephone" binding:"max=50"` // 座机
	Avatar           string   `json:"avatar" binding:"max=500"`
	ThumbAvatar      string   `json:"thumb_avatar" binding:"max=500"` // 头像缩略图
	QRCode           string   `json:"qrcode" binding:"max=500"`       // 员工个人二维码
	Gender           string   `json:"gender"`
	EnglishName      string   `json:"english_name" binding:"max=100"` // 英文名
	Alias            string   `json:"alias" binding:"max=100"`        // 别名
	Position         string   `json:"position" binding:"max=255"`
	ExternalPosition string   `json:"external_position" binding:"max=255"` // 对外职务
	MainDepartmentID int      `json:"main_department_id"`                  // 主部门ID
	HideMobile       bool     `json:"hide_mobile"`                         // 是否隐藏手机号
	BaseLevel        string   `json:"base_level"`                          // 员工公司等级
	TechStack        []string `json:"tech_stack"`                          // 技术栈
	HireDate         string   `json:"hire_date"`                           // YYYY-MM-DD
	BirthDate        string   `json:"birth_date"`
	IdentityNumber   string   `json:"identity_number" binding:"max=50"`
	Address          string   `json:"address"`
	EmergencyContact string   `json:"emergency_contact" binding:"max=255"`
	EmergencyPhone   string   `json:"emergency_phone" binding:"max=50"`
	DepartmentIDs    []int    `json:"department_ids"`
	PrimaryDeptID    int      `json:"primary_dept_id"`
	CompanyID        *int     `json:"company_id"`   // defaults to the WeCom-synced company
	WorkplaceID      *int     `json:"workplace_id"` // must belong to the employee's company; nil or 0 = none
	// BaseCity is the hand-typed channel of Base地 (trimmed, at most 50 characters); DistrictCode the dictionary
	// one. At most one of them may carry a value (EMPLOYEE_CITY_CONFLICT), and a code must name a live district
	// (EMPLOYEE_DISTRICT_UNKNOWN).
	BaseCity     string  `json:"base_city"`
	DistrictCode *string `json:"district_code"`

	// IsProjectResource nil = 默认为 true
	IsProjectResource *bool `json:"is_project_resource"`

	// ProjectID optionally puts the new employee on a project at 100%, from the hire date
	// (today when there is none), in the same transaction as the employee row.
	ProjectID *int `json:"project_id"`
}

// UpdateEmployeeRequest is the request for updating an employee
type UpdateEmployeeRequest struct {
	Name             string   `json:"name" binding:"max=255"`
	Email            string   `json:"email" binding:"max=255"`
	Phone            string   `json:"phone" binding:"max=50"`
	Telephone        string   `json:"telephone" binding:"max=50"`
	Avatar           string   `json:"avatar" binding:"max=500"`
	ThumbAvatar      string   `json:"thumb_avatar" binding:"max=500"`
	QRCode           string   `json:"qrcode" binding:"max=500"`
	Gender           string   `json:"gender"`
	EnglishName      string   `json:"english_name" binding:"max=100"`
	Alias            string   `json:"alias" binding:"max=100"`
	Position         string   `json:"position" binding:"max=255"`
	ExternalPosition string   `json:"external_position" binding:"max=255"`
	MainDepartmentID int      `json:"main_department_id"`
	HideMobile       bool     `json:"hide_mobile"`
	BaseLevel        string   `json:"base_level"` // 员工公司等级
	TechStack        []string `json:"tech_stack"` // 技术栈
	HireDate         string   `json:"hire_date"`
	BirthDate        string   `json:"birth_date"`
	IdentityNumber   string   `json:"identity_number" binding:"max=50"`
	Address          string   `json:"address"`
	EmergencyContact string   `json:"emergency_contact" binding:"max=255"`
	EmergencyPhone   string   `json:"emergency_phone" binding:"max=50"`
	DepartmentIDs    *[]int   `json:"department_ids"`
	PrimaryDeptID    int      `json:"primary_dept_id"`
	// EffectiveDate is the day the new departments apply from (YYYY-MM-DD, "" = today). It is what makes a transfer
	// that happened last week reach the record: the month it landed in can then be recalculated and corrected.
	EffectiveDate string `json:"effective_date"`
	CompanyID     *int   `json:"company_id"` // nil = unchanged

	// IsProjectResource nil = 不变
	IsProjectResource *bool `json:"is_project_resource"`
	// WorkplaceID: nil = unchanged, 0 = clear, otherwise the new workplace (of the employee's company).
	WorkplaceID *int `json:"workplace_id"`
	// BaseCity: nil = unchanged, "" = clear, otherwise the new text (trimmed, at most 50 characters).
	BaseCity *string `json:"base_city"`
	// DistrictCode: nil = unchanged, "" = clear, otherwise the new dictionary code. Giving either channel clears
	// the other: a code and a text can never both be stored. Both carrying a value at once is
	// EMPLOYEE_CITY_CONFLICT.
	DistrictCode *string `json:"district_code"`
}

// EmployeeListResponse represents employee list response
type EmployeeListResponse struct {
	Items    []*Employee `json:"items"`
	Total    int         `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

// EmployeeFilter is used for filtering employees
type EmployeeFilter struct {
	Name          string `json:"name"`
	EmployeeNo    string `json:"employee_no"`
	DepartmentID  *int   `json:"department_id"`
	ProjectID     *int   `json:"project_id"`
	DepartmentIDs []int  `json:"department_ids"` // for data_scope filtering
	// DeptScoped marks a data_scope=department request: DepartmentIDs is then
	// always applied, so an empty list matches nothing instead of everything.
	DeptScoped     bool             `json:"-"`
	SelfEmployeeID *int             `json:"-"` // Non-nil when data_scope=own
	Status         string           `json:"status"`
	Employment     employment.State `json:"employment"` // on the payroll today, already left, ... (empty = everyone)
	Gender         string           `json:"gender"`
	Position       string           `json:"position"`   // same position as this text, ignoring case and spaces
	BaseLevel      string           `json:"base_level"` // the employee's level, exactly
	WeComUserID    string           `json:"wecom_userid"`
	CompanyID      *int             `json:"company_id"`
	WorkplaceID    *int             `json:"workplace_id"`  // -1 = employees without a workplace
	BaseCity       string           `json:"base_city"`     // same city as this text, ignoring case and spaces
	DistrictCode   string           `json:"district_code"` // the dictionary code, exactly (a province code also answers for its cities)
	NoBaseCity     bool             `json:"no_base_city"`  // true = employees with neither a district code nor a Base地 text (DistrictCode/BaseCity are then ignored)
	Sort           string           `json:"sort"`          // a field of the list's sort whitelist; empty = the default order
	Order          string           `json:"order"`         // asc or desc (empty = asc)
	Page           int              `json:"page"`
	PageSize       int              `json:"page_size"`
}

// ImportEmployeeRow is one row in an import request
type ImportEmployeeRow struct {
	Name          string   `json:"name"`
	EmployeeNo    string   `json:"employee_no"`
	WeComUserID   string   `json:"wecom_userid"` // 企业微信账号
	Gender        string   `json:"gender"`
	Email         string   `json:"email"`
	Phone         string   `json:"phone"`
	Telephone     string   `json:"telephone"`    // 座机
	EnglishName   string   `json:"english_name"` // 英文名
	Alias         string   `json:"alias"`        // 别名
	Position      string   `json:"position"`
	BaseLevel     string   `json:"base_level"`
	TechStack     []string `json:"tech_stack"` // 技术栈
	HireDate      string   `json:"hire_date"`
	DepartmentIDs []int    `json:"department_ids"`
	PrimaryDeptID int      `json:"primary_dept_id"`
	BaseCity      string   `json:"base_city"` // Base地; empty = none (new) / unchanged (overwrite)
	Workplace     string   `json:"workplace"` // workplace name within the row's company (case/space-insensitive); empty = none / unchanged
	Role          string   `json:"role"`      // 角色: a row with one only merges the tech stack it maps to into the employee of that name
}

// ImportScope carries the caller's data scope for bulk import.
type ImportScope struct {
	DataScope     string
	DepartmentIDs []int
}

// ImportRequest is the payload for bulk import
type ImportRequest struct {
	Rows      []ImportEmployeeRow `json:"rows" binding:"required"`
	Overwrite bool                `json:"overwrite"` // true = overwrite duplicates
}

// ImportResultRow is the result for a single row
type ImportResultRow struct {
	EmployeeNo   string         `json:"employee_no"`
	Name         string         `json:"name"`
	Action       string         `json:"action"` // "created" | "updated" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

// fail marks the row as failed with err (see apperrors.RowError).
func (r *ImportResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

// ImportResult is the full import response
type ImportResult struct {
	Total      int               `json:"total"`
	Created    int               `json:"created"`
	Updated    int               `json:"updated"`
	Skipped    int               `json:"skipped"`
	Errors     int               `json:"errors"`
	Rows       []ImportResultRow `json:"rows"`
	Duplicates []string          `json:"duplicates,omitempty"` // employee_nos that already exist (when overwrite=false)
}

// AssignDepartmentRequest is for assigning employee to department
type AssignDepartmentRequest struct {
	DepartmentID int  `json:"department_id" binding:"required"`
	IsPrimary    bool `json:"is_primary"`
	// EffectiveDate is the day the posting starts (YYYY-MM-DD); "" is today. It is what records a move decided
	// after the fact, so the month it belongs to can be corrected.
	EffectiveDate string `json:"effective_date"`
}

// RemoveDepartmentRequest is for removing employee from department
type RemoveDepartmentRequest struct {
	DepartmentID int `json:"department_id" binding:"required"`
}

// ResignRequest is for employee resignation
type ResignRequest struct {
	ResignDate string `json:"resign_date" binding:"required"` // YYYY-MM-DD
	Reason     string `json:"reason"`
	// ReturnAssets also returns the assets the employee holds to stock. The assignments always end.
	ReturnAssets bool `json:"return_assets"`
}

// ResignResponse is the resigned employee with what the resignation ended and returned.
type ResignResponse struct {
	*Employee
	EndedAssignments int `json:"ended_assignments"`
	ReturnedAssets   int `json:"returned_assets"`
}

// AuditLog represents employee audit log
type AuditLog struct {
	ID         int       `json:"id"`
	EmployeeID int       `json:"employee_id"`
	Action     string    `json:"action"`
	FieldName  string    `json:"field_name,omitempty"`
	OldValue   string    `json:"old_value,omitempty"`
	NewValue   string    `json:"new_value,omitempty"`
	ChangedBy  string    `json:"changed_by"`
	ChangedAt  time.Time `json:"changed_at"`
	Remark     string    `json:"remark,omitempty"`
}

// AuditLogListResponse represents audit log list response
type AuditLogListResponse struct {
	Items []*AuditLog `json:"items"`
	Total int         `json:"total"`
}

// EmployeeOption is the little an employee picker needs: who, and which departments (for filtering).
// Pages that only let someone choose a person (a project's owner, an interviewer, who an asset is
// assigned to) use this instead of the full list, so they need no right to read employee records.
type EmployeeOption struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	EmployeeNo     string `json:"employee_no"`
	Status         string `json:"status"`
	Position       string `json:"position"`        // the job title, to tell two people of the same name apart
	DepartmentIDs  []int  `json:"department_ids"`  // primary first
	DepartmentName string `json:"department_name"` // the primary department's name
	// The Base地 as the list carries it, so a picker can show it: the dictionary code and its display name, or
	// nil for the people whose Base地 is a hand-typed text.
	DistrictCode *string `json:"district_code"`
	DistrictName *string `json:"district_name,omitempty"`
}

// BaseCitySuggestion is one option of the Base地 field: the maintained active cities first (Listed, in the
// list's order, Count may be 0), then other texts employees already use (Count desc).
type BaseCitySuggestion struct {
	Value  string `json:"value"`
	Count  int    `json:"count"`
	Listed bool   `json:"listed"`
}
