package organization

import (
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Department represents a department entity
type Department struct {
	ID               int        `json:"id"`
	Name             string     `json:"name"`
	ParentID         *int       `json:"parent_id,omitempty"`
	LeaderID         *int       `json:"leader_id,omitempty"`
	WeComID          *int       `json:"wecom_id,omitempty"`           // 企业微信部门ID
	WeComParentID    *int       `json:"wecom_parent_id,omitempty"`    // 企业微信父部门ID
	OrderIndex       int        `json:"order_index"`                  // 排序
	DepartmentLeader *string    `json:"department_leader,omitempty"`  // 部门负责人UserID列表，逗号分隔
	HideDept         bool       `json:"hide_dept"`                    // 是否隐藏该部门
	// Kind is what the department is for: a BU carries projects, a delivery department does the work, a function
	// department serves the company. It used to be read off the tree (top level = BU).
	Kind      string     `json:"kind"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	DeletedAt        *time.Time `json:"deleted_at,omitempty"`

	// Relations
	Children    []*Department `json:"children,omitempty"`
	Leader      *EmployeeInfo `json:"leader,omitempty"` // For display

	// MemberCount is the people employed today in this department itself, without its sub-departments. Only the tree
	// fills it.
	MemberCount *int `json:"member_count,omitempty"`
	Parent      *Department   `json:"parent,omitempty"`
}

// EmployeeInfo is a lightweight employee info for references
type EmployeeInfo struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	EmployeeNo  string `json:"employee_no"`
	Position    string `json:"position,omitempty"`
}

// CreateDepartmentRequest is the request for creating a department
type CreateDepartmentRequest struct {
	Name             string  `json:"name" binding:"required,max=255"`
	ParentID         *int    `json:"parent_id"`
	LeaderID         *int    `json:"leader_id"`
	WeComID          int     `json:"wecom_id"`
	WeComParentID    int     `json:"wecom_parent_id"`
	OrderIndex       int     `json:"order_index"`
	DepartmentLeader *string `json:"department_leader"` // 部门负责人UserID列表
	HideDept         bool    `json:"hide_dept"`
	Kind             string  `json:"kind"` // omitted = bu at the top level, delivery below it
}

// UpdateDepartmentRequest is the request for updating a department
type UpdateDepartmentRequest struct {
	Name             string  `json:"name" binding:"max=255"`
	ParentID         *int    `json:"parent_id"`
	LeaderID         *int    `json:"leader_id"`
	OrderIndex       *int    `json:"order_index"`       // omitted = unchanged
	DepartmentLeader *string `json:"department_leader"` // omitted = unchanged
	HideDept         *bool   `json:"hide_dept"`         // omitted = unchanged
	Kind             *string `json:"kind"`              // omitted = unchanged
}

// DepartmentUsage is what still points at a department: it cannot simply be deleted while people are in it or a
// WeCom department stands for it.
type DepartmentUsage struct {
	Members  int `json:"member_count"`  // employee records in it, resigned ones included
	Mappings int `json:"mapping_count"` // WeCom departments that stand for it
	Children int `json:"child_count"`   // sub-departments
	Projects int `json:"project_count"` // projects attributed to it as their BU
}

// MoveDepartmentRequest puts a department under another parent (or at the top level) at a position among its new
// siblings. Its people and its sub-departments move with it.
type MoveDepartmentRequest struct {
	ParentID *int `json:"parent_id"` // omitted, null or 0 = the top level
	Index    *int `json:"index"`     // 0-based position among the new siblings; omitted = last
}

// DepartmentTreeResponse represents department tree structure
type DepartmentTreeResponse struct {
	Departments []*Department `json:"departments"`
}

// DepartmentListResponse represents flat department list
type DepartmentListResponse struct {
	Items      []*Department `json:"items"`
	Total      int           `json:"total"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
}

// DepartmentFilter is used for filtering departments
type DepartmentFilter struct {
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
	WeComID  int    `json:"wecom_id"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

// ReorderDepartmentRequest is the request for batch reorder departments
type ReorderDepartmentRequest struct {
	Items []ReorderItem `json:"items" binding:"required"`
}

// ReorderItem represents a single department reorder item
type ReorderItem struct {
	ID        int `json:"id" binding:"required"`
	SortOrder int `json:"sort_order"`
}

// ImportDepartmentRow is one row in a department import request.
// ParentPath is the full name path of ancestor departments joined by "/"
// (e.g. "公司/技术部"). Empty means the department is at the root level.
type ImportDepartmentRow struct {
	Name       string `json:"name"`
	ParentPath string `json:"parent_path"`
	OrderIndex int    `json:"order_index"`
	HideDept   bool   `json:"hide_dept"`
}

// ImportDepartmentRequest is the payload for bulk department import
type ImportDepartmentRequest struct {
	Rows      []ImportDepartmentRow `json:"rows" binding:"required"`
	Overwrite bool                  `json:"overwrite"`
}

// ImportDepartmentResultRow is the result for a single row
type ImportDepartmentResultRow struct {
	Name         string         `json:"name"`
	Path         string         `json:"path"`
	Action       string         `json:"action"` // "created" | "updated" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

// fail marks the row as failed with err (see apperrors.RowError).
func (r *ImportDepartmentResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

// ImportDepartmentResult is the full import response
type ImportDepartmentResult struct {
	Total   int                         `json:"total"`
	Created int                         `json:"created"`
	Updated int                         `json:"updated"`
	Skipped int                         `json:"skipped"`
	Errors  int                         `json:"errors"`
	Rows    []ImportDepartmentResultRow `json:"rows"`
}