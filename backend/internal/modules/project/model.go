package project

import (
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// Client represents a client entity
type Client struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	ShortName     *string    `json:"short_name,omitempty"`
	Industry      *string    `json:"industry,omitempty"`
	ContactPerson *string    `json:"contact_person,omitempty"`
	ContactEmail  *string    `json:"contact_email,omitempty"`
	ContactPhone  *string    `json:"contact_phone,omitempty"`
	Address       *string    `json:"address,omitempty"`
	Notes         *string    `json:"notes,omitempty"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty"`
}

// ProjectStatus represents project status
type ProjectStatus string

const (
	ProjectStatusPending   ProjectStatus = "pending"
	ProjectStatusActive    ProjectStatus = "active"
	ProjectStatusCompleted ProjectStatus = "completed"
	ProjectStatusCancelled ProjectStatus = "cancelled"
	ProjectStatusOnHold    ProjectStatus = "on_hold"
)

// Project represents a project entity
type Project struct {
	ID               int           `json:"id"`
	ClientID         int           `json:"client_id"`
	Name             string        `json:"name"`
	Code             *string       `json:"code,omitempty"`
	Description      *string       `json:"description,omitempty"`
	Status           ProjectStatus `json:"status"`
	Phase            *string       `json:"phase,omitempty"`
	OwnerID          *int          `json:"owner_id,omitempty"`
	ProjectManagerID *int          `json:"project_manager_id,omitempty"`
	BUID             *int          `json:"bu_id,omitempty"`
	StartDate        *time.Time    `json:"start_date,omitempty"`
	EndDate          *time.Time    `json:"end_date,omitempty"`
	EstimatedEndDate *time.Time    `json:"estimated_end_date,omitempty"`
	ContractAmount   *float64      `json:"contract_amount,omitempty"`
	BillingType      *string       `json:"billing_type,omitempty"`
	BillingFrequency *string       `json:"billing_frequency,omitempty"`
	Notes            *string       `json:"notes,omitempty"`
	// Level system fields
	LevelSystemName  *string  `json:"level_system_name,omitempty"`  // 等级体系名称，如"W系列"
	LevelValues      []string `json:"level_values,omitempty"`       // 项目等级值列表
	LevelLabels      *string  `json:"level_labels,omitempty"`       // 等级中文别名 JSON
	CertLevels       []string `json:"cert_levels,omitempty"`        // 认证等级列表
	ClientOwnerName  *string  `json:"client_owner_name,omitempty"`  // 客户方负责人姓名
	ClientOwnerPhone *string  `json:"client_owner_phone,omitempty"` // 客户方负责人电话
	// InvoicePartyID is the saved customer entity this project is invoiced to (see invoice_parties).
	InvoicePartyID *int       `json:"invoice_party_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`

	// MemberCount is the number of people currently on the project; filled by the list query only.
	MemberCount int `json:"member_count"`

	// Relations
	Client         *Client           `json:"client,omitempty"`
	Owner          *EmployeeInfo     `json:"owner,omitempty"`
	ProjectManager *EmployeeInfo     `json:"project_manager,omitempty"`
	BU             *BUInfo           `json:"bu,omitempty"`
	InvoiceParty   *InvoicePartyInfo `json:"invoice_party,omitempty"`
}

// BUInfo is the top-level department (Business Unit) the project belongs to through its owner.
type BUInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// InvoicePartyInfo is the entity a project's invoices are made out to, as the project form picks it. The row itself
// lives in invoice_parties, which the toolbox also reads: this is a copy for display only.
type InvoicePartyInfo struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`   // one line per line, the tax code usually among them
	Note     string `json:"note"`      // tells entries apart, e.g. "Vietnam entity"
	UseCount int    `json:"use_count"` // invoices issued to it so far
}

// InvoicePartyInput is an entity typed into the project form: it is added to the saved customers (or the existing
// entry with the same name and address is reused) and attached to the project.
type InvoicePartyInput struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Note    string `json:"note"`
}

// EmployeeInfo is lightweight employee info
type EmployeeInfo struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	EmployeeNo string `json:"employee_no"`
}

// ProjectStatusLog represents project status change history
type ProjectStatusLog struct {
	ID        int       `json:"id"`
	ProjectID int       `json:"project_id"`
	OldStatus *string   `json:"old_status,omitempty"`
	NewStatus string    `json:"new_status"`
	Reason    *string   `json:"reason,omitempty"`
	ChangedBy string    `json:"changed_by"`
	ChangedAt time.Time `json:"changed_at"`
}

// ProjectAttachment represents a project attachment
type ProjectAttachment struct {
	ID          int        `json:"id"`
	ProjectID   int        `json:"project_id"`
	Name        string     `json:"name"`
	FileType    *string    `json:"file_type,omitempty"`
	FilePath    *string    `json:"file_path,omitempty"`
	FileSize    *int       `json:"file_size,omitempty"`
	Description *string    `json:"description,omitempty"`
	UploadedBy  *string    `json:"uploaded_by,omitempty"`
	UploadedAt  time.Time  `json:"uploaded_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// Request/Response types

type CreateClientRequest struct {
	Name          string `json:"name" binding:"required,max=255"`
	ShortName     string `json:"short_name" binding:"max=100"`
	Industry      string `json:"industry" binding:"max=100"`
	ContactPerson string `json:"contact_person" binding:"max=255"`
	ContactEmail  string `json:"contact_email" binding:"max=255"`
	ContactPhone  string `json:"contact_phone" binding:"max=50"`
	Address       string `json:"address"`
	Notes         string `json:"notes"`
}

type UpdateClientRequest struct {
	Name          string `json:"name" binding:"max=255"`
	ShortName     string `json:"short_name" binding:"max=100"`
	Industry      string `json:"industry" binding:"max=100"`
	ContactPerson string `json:"contact_person" binding:"max=255"`
	ContactEmail  string `json:"contact_email" binding:"max=255"`
	ContactPhone  string `json:"contact_phone" binding:"max=50"`
	Address       string `json:"address"`
	Notes         string `json:"notes"`
	Status        string `json:"status"`
}

type CreateProjectRequest struct {
	ClientID         int     `json:"client_id" binding:"required"`
	Name             string  `json:"name" binding:"required,max=255"`
	Code             string  `json:"code" binding:"max=50"`
	Description      string  `json:"description"`
	Phase            string  `json:"phase" binding:"max=50"`
	OwnerID          int     `json:"owner_id"`
	ProjectManagerID int     `json:"project_manager_id"`
	BUID             int     `json:"bu_id"`
	StartDate        string  `json:"start_date"`
	EndDate          string  `json:"end_date"`
	EstimatedEndDate string  `json:"estimated_end_date"`
	ContractAmount   float64 `json:"contract_amount"`
	BillingType      string  `json:"billing_type"`
	BillingFrequency string  `json:"billing_frequency"`
	Notes            string  `json:"notes"`
	ClientOwnerName  string  `json:"client_owner_name"`
	ClientOwnerPhone string  `json:"client_owner_phone"`
	// InvoicePartyID picks a saved customer entity for this project's invoices; InvoiceParty creates one on the spot
	// (it is added to the saved customers first, the way the toolbox does it). InvoiceParty wins when both are sent.
	InvoicePartyID *int               `json:"invoice_party_id"`
	InvoiceParty   *InvoicePartyInput `json:"invoice_party"`
}

type UpdateProjectRequest struct {
	Name        string `json:"name" binding:"max=255"`
	Code        string `json:"code" binding:"max=50"`
	Description string `json:"description"`
	Phase       string `json:"phase" binding:"max=50"`
	// OwnerID: omitted = unchanged, 0 = clear, >0 = set (must be an existing employee).
	OwnerID *int `json:"owner_id"`
	// ProjectManagerID: omitted = unchanged, 0 = clear, >0 = set (must be an existing employee).
	ProjectManagerID *int `json:"project_manager_id"`
	// BUID: omitted = unchanged, 0 = clear, >0 = set (must be an existing top-level department).
	BUID             *int    `json:"bu_id"`
	StartDate        string  `json:"start_date"`
	EndDate          string  `json:"end_date"`
	EstimatedEndDate string  `json:"estimated_end_date"`
	ContractAmount   float64 `json:"contract_amount"`
	BillingType      string  `json:"billing_type"`
	BillingFrequency string  `json:"billing_frequency"`
	Notes            string  `json:"notes"`
	// Client owner: omitted = unchanged, "" = clear.
	ClientOwnerName  *string `json:"client_owner_name"`
	ClientOwnerPhone *string `json:"client_owner_phone"`
	// Invoice party: omitted = unchanged, 0 = none, >0 = a saved entity that must exist. InvoiceParty creates one
	// on the spot and wins over InvoicePartyID.
	InvoicePartyID *int               `json:"invoice_party_id"`
	InvoiceParty   *InvoicePartyInput `json:"invoice_party"`
}

type ChangeProjectStatusRequest struct {
	Status string `json:"status" binding:"required"`
	Reason string `json:"reason"`
}

type CreateAttachmentRequest struct {
	Name        string `json:"name" binding:"required,max=255"`
	FileType    string `json:"file_type" binding:"max=50"`
	FilePath    string `json:"file_path" binding:"max=500"`
	FileSize    int    `json:"file_size"`
	Description string `json:"description"`
}

type ClientListResponse struct {
	Items    []*Client `json:"items"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
}

type ProjectListResponse struct {
	Items    []*Project `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

// ImportClientRow is one row in a client import request
type ImportClientRow struct {
	Name          string `json:"name"`
	ShortName     string `json:"short_name"`
	Industry      string `json:"industry"`
	ContactPerson string `json:"contact_person"`
	ContactEmail  string `json:"contact_email"`
	ContactPhone  string `json:"contact_phone"`
	Address       string `json:"address"`
	Notes         string `json:"notes"`
}

// checkLengths refuses a value longer than its column (CreateClientRequest checks the same through its binding tags).
func (row *ImportClientRow) checkLengths() error {
	return apperrors.FirstErr(
		apperrors.CheckLen("name", row.Name, 255),
		apperrors.CheckLen("short_name", row.ShortName, 100),
		apperrors.CheckLen("industry", row.Industry, 100),
		apperrors.CheckLen("contact_person", row.ContactPerson, 255),
		apperrors.CheckLen("contact_email", row.ContactEmail, 255),
		apperrors.CheckLen("contact_phone", row.ContactPhone, 50),
	)
}

type ImportClientRequest struct {
	Rows      []ImportClientRow `json:"rows" binding:"required"`
	Overwrite bool              `json:"overwrite"`
}

type ImportClientResultRow struct {
	Name         string         `json:"name"`
	Action       string         `json:"action"` // "created" | "updated" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

// fail marks the row as failed with err (see apperrors.RowError).
func (r *ImportClientResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

type ImportClientResult struct {
	Total   int                     `json:"total"`
	Created int                     `json:"created"`
	Updated int                     `json:"updated"`
	Skipped int                     `json:"skipped"`
	Errors  int                     `json:"errors"`
	Rows    []ImportClientResultRow `json:"rows"`
}

// ImportProjectRow is one row in a project import request.
// ClientName is resolved to client_id (client must already exist).
// OwnerEmployeeNo is resolved to owner_id via employee_no (optional).
// Code is the unique key when provided; otherwise (ClientName, Name) is used.
type ImportProjectRow struct {
	ClientName               string  `json:"client_name"`
	Name                     string  `json:"name"`
	Code                     string  `json:"code"`
	Description              string  `json:"description"`
	Phase                    string  `json:"phase"`
	OwnerEmployeeNo          string  `json:"owner_employee_no"`
	ProjectManagerEmployeeNo string  `json:"project_manager_employee_no"`
	BUName                   string  `json:"bu_name"`
	ClientOwnerName          string  `json:"client_owner_name"`
	ClientOwnerPhone         string  `json:"client_owner_phone"`
	StartDate                string  `json:"start_date"`
	EndDate                  string  `json:"end_date"`
	EstimatedEndDate         string  `json:"estimated_end_date"`
	ContractAmount           float64 `json:"contract_amount"`
	BillingType              string  `json:"billing_type"`
	BillingFrequency         string  `json:"billing_frequency"`
	Notes                    string  `json:"notes"`
}

// checkLengths refuses a value longer than its column (CreateProjectRequest checks the same through its binding tags).
func (row *ImportProjectRow) checkLengths() error {
	return apperrors.FirstErr(
		apperrors.CheckLen("name", row.Name, 255),
		apperrors.CheckLen("code", row.Code, 50),
		apperrors.CheckLen("phase", row.Phase, 50),
	)
}

type ImportProjectRequest struct {
	Rows      []ImportProjectRow `json:"rows" binding:"required"`
	Overwrite bool               `json:"overwrite"`
}

type ImportProjectResultRow struct {
	Name         string         `json:"name"`
	Code         string         `json:"code"`
	Action       string         `json:"action"` // "created" | "updated" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

// fail marks the row as failed with err (see apperrors.RowError).
func (r *ImportProjectResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

type ImportProjectResult struct {
	Total   int                      `json:"total"`
	Created int                      `json:"created"`
	Updated int                      `json:"updated"`
	Skipped int                      `json:"skipped"`
	Errors  int                      `json:"errors"`
	Rows    []ImportProjectResultRow `json:"rows"`
}

type ClientFilter struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Sort     string `json:"sort"`
	Order    string `json:"order"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

type ProjectFilter struct {
	Name             string `json:"name"`
	Code             string `json:"code"`
	ClientID         *int   `json:"client_id"`
	Status           string `json:"status"`
	OwnerID          *int   `json:"owner_id"`
	ProjectManagerID *int   `json:"project_manager_id"`
	// MineFor narrows the list to the projects this employee runs or is staffed on: "my projects".
	MineFor *int `json:"mine_for,omitempty"`
	BUID             *int   `json:"bu_id"`
	Sort             string `json:"sort"`
	Order            string `json:"order"`
	Page             int    `json:"page"`
	PageSize         int    `json:"page_size"`
}

// ProjectOption is the little a project picker needs.
type ProjectOption struct {
	ID              int           `json:"id"`
	Name            string        `json:"name"`
	Code            *string       `json:"code"`
	Status          ProjectStatus `json:"status"`
	ClientID        int           `json:"client_id"`
	ClientName      string        `json:"client_name"`
	ClientShortName string        `json:"client_short_name,omitempty"`
}
