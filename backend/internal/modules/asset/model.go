package asset

import (
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

type AssetType string

const (
	AssetTypeLaptop     AssetType = "laptop"
	AssetTypeDesktop    AssetType = "desktop"
	AssetTypeMonitor    AssetType = "monitor"
	AssetTypePhone      AssetType = "phone"
	AssetTypeTablet     AssetType = "tablet"
	AssetTypePeripheral AssetType = "peripheral"
	AssetTypeServer     AssetType = "server"
	AssetTypeOther      AssetType = "other"
)

type AssetStatus string

const (
	AssetStatusInStock       AssetStatus = "in_stock"
	AssetStatusAssigned      AssetStatus = "assigned"
	AssetStatusUnderRepair   AssetStatus = "under_repair"
	AssetStatusPendingRetire AssetStatus = "pending_retire"
	AssetStatusRetired       AssetStatus = "retired"
)

// Ownership tells whose asset it is. Only company assets count in the reports.
type AssetOwnership string

const (
	OwnershipCompany  AssetOwnership = "company"
	OwnershipDidi     AssetOwnership = "didi"
	OwnershipClient   AssetOwnership = "client"
	OwnershipSupplier AssetOwnership = "supplier"
)

type EventType string

const (
	EventTypeInbound       EventType = "inbound"
	EventTypeAssign        EventType = "assign"
	EventTypeUnassign      EventType = "unassign"
	EventTypeRepairStart   EventType = "repair_start"
	EventTypeRepairEnd     EventType = "repair_end"
	EventTypeRetireRequest EventType = "retire_request"
	EventTypeOutbound      EventType = "outbound"
)

type AssetCategory struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Asset struct {
	ID              int            `json:"id"`
	AssetNo         *string        `json:"asset_no"`
	Name            string         `json:"name"`
	SerialNumber    *string        `json:"serial_number"`
	AssetType       AssetType      `json:"asset_type"`
	CategoryID      *int           `json:"category_id"`
	CategoryName    *string        `json:"category_name"`
	Brand           *string        `json:"brand"`
	Model           *string        `json:"model"`
	PurchaseDate    *string        `json:"purchase_date"`
	PurchasePrice   *float64       `json:"purchase_price"`
	WarrantyExpiry  *string        `json:"warranty_expiry"`
	Status          AssetStatus    `json:"status"`
	Ownership       AssetOwnership `json:"ownership"`
	AssignedTo      *int           `json:"assigned_to"`
	AssigneeName    *string        `json:"assignee_name"`
	HolderName      *string        `json:"holder_name"`
	Notes           *string        `json:"notes"`
	Unit            string         `json:"unit"`
	Quantity        int            `json:"quantity"`
	DepartmentID    *int           `json:"department_id"`
	DepartmentName  *string        `json:"department_name"`
	ManagerID       *int           `json:"manager_id"`
	ManagerName     *string        `json:"manager_name"`
	PurchaseChannel *string        `json:"purchase_channel"`
	Location        *string        `json:"location"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type LifecycleEvent struct {
	ID             int       `json:"id"`
	AssetID        int       `json:"asset_id"`
	EventType      EventType `json:"event_type"`
	EmployeeID     *int      `json:"employee_id"`
	EmployeeName   *string   `json:"employee_name"`
	OccurredAt     time.Time `json:"occurred_at"`
	Note           *string   `json:"note"`
	AssignType     *string   `json:"assign_type"`
	BorrowDueDate  *string   `json:"borrow_due_date"`
	OutboundReason *string   `json:"outbound_reason"`
	CreatedBy      *string   `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
}

type SnapshotAsset struct {
	ID           int         `json:"id"`
	Name         string      `json:"name"`
	SerialNumber *string     `json:"serial_number"`
	AssetType    AssetType   `json:"asset_type"`
	Brand        *string     `json:"brand"`
	Model        *string     `json:"model"`
	Status       AssetStatus `json:"status"`
	AssignedTo   *int        `json:"assigned_to"`
	AssigneeName *string     `json:"assignee_name"`
}

type AssetStats struct {
	InStock       int              `json:"in_stock"`
	Assigned      int              `json:"assigned"`
	UnderRepair   int              `json:"under_repair"`
	PendingRetire int              `json:"pending_retire"`
	Retired       int              `json:"retired"`
	ByType        []TypeCount      `json:"by_type"`
	ByEmployee    []EmployeeAssets `json:"by_employee"`
}

type TypeCount struct {
	AssetType AssetType `json:"asset_type"`
	Count     int       `json:"count"`
}

type EmployeeAssets struct {
	EmployeeID   int      `json:"employee_id"`
	EmployeeName string   `json:"employee_name"`
	Assets       []string `json:"assets"`
}

// Request DTOs

type CategoryRequest struct {
	Name string `json:"name" binding:"required,max=100"`
}

type CreateAssetRequest struct {
	AssetNo         string    `json:"asset_no" binding:"max=50"`
	Name            string    `json:"name" binding:"required,max=100"`
	SerialNumber    string    `json:"serial_number" binding:"max=100"`
	AssetType       AssetType `json:"asset_type" binding:"required"`
	CategoryID      *int      `json:"category_id"`
	Brand           string    `json:"brand" binding:"max=100"`
	Model           string    `json:"model" binding:"max=100"`
	PurchaseDate    string    `json:"purchase_date"`
	PurchasePrice   *float64  `json:"purchase_price"`
	WarrantyExpiry  string    `json:"warranty_expiry"`
	Notes           string    `json:"notes"`
	Unit            string    `json:"unit" binding:"max=20"`
	Quantity        int       `json:"quantity" binding:"max=9999"`
	DepartmentID    *int      `json:"department_id"`
	ManagerID       *int      `json:"manager_id"`
	PurchaseChannel string    `json:"purchase_channel" binding:"max=100"`
	Location        string    `json:"location" binding:"max=200"`
	Ownership       string    `json:"ownership"`
	HolderName      string    `json:"holder_name" binding:"max=100"`
	InboundNote     string    `json:"inbound_note"`
}

type UpdateAssetRequest struct {
	AssetNo         string    `json:"asset_no" binding:"max=50"`
	Name            string    `json:"name" binding:"max=100"`
	SerialNumber    string    `json:"serial_number" binding:"max=100"`
	AssetType       AssetType `json:"asset_type"`
	CategoryID      *int      `json:"category_id"`
	Brand           string    `json:"brand" binding:"max=100"`
	Model           string    `json:"model" binding:"max=100"`
	PurchaseDate    string    `json:"purchase_date"`
	PurchasePrice   *float64  `json:"purchase_price"`
	WarrantyExpiry  string    `json:"warranty_expiry"`
	Notes           string    `json:"notes"`
	Unit            string    `json:"unit" binding:"max=20"`
	DepartmentID    *int      `json:"department_id"`
	ManagerID       *int      `json:"manager_id"`
	PurchaseChannel string    `json:"purchase_channel" binding:"max=100"`
	Location        string    `json:"location" binding:"max=200"`
	Ownership       string    `json:"ownership"`
	HolderName      string    `json:"holder_name" binding:"max=100"`
}

type AssignRequest struct {
	EmployeeID    int    `json:"employee_id" binding:"required"`
	Note          string `json:"note"`
	AssignType    string `json:"assign_type"`     // "assign" or "borrow"
	BorrowDueDate string `json:"borrow_due_date"` // YYYY-MM-DD, for borrow
}

type ActionRequest struct {
	Note           string `json:"note"`
	OutboundReason string `json:"outbound_reason"` // for outbound only
}

type AssetFilter struct {
	Keyword       string
	AssetType     string
	Status        string
	Ownership     string
	DepartmentIDs []int // for data_scope filtering
	// DeptScoped marks a data_scope=department request: DepartmentIDs is then
	// always applied, so an empty list matches nothing instead of everything.
	DeptScoped bool
	Sort       string
	Order      string
	Page       int
	PageSize   int
}

type AssetListResponse struct {
	Items    []*Asset `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"page_size"`
}

// ImportCategoryRow is one row in an asset category import request
type ImportCategoryRow struct {
	Name string `json:"name"`
}

// ImportCategoryRequest is the payload for bulk asset category import
type ImportCategoryRequest struct {
	Rows      []ImportCategoryRow `json:"rows" binding:"required"`
	Overwrite bool                `json:"overwrite"`
}

// ImportCategoryResultRow is the result for a single row
type ImportCategoryResultRow struct {
	Name         string         `json:"name"`
	Action       string         `json:"action"` // "created" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

// fail marks the row as failed with err (see apperrors.RowError).
func (r *ImportCategoryResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

// ImportCategoryResult is the full import response
type ImportCategoryResult struct {
	Total   int                       `json:"total"`
	Created int                       `json:"created"`
	Skipped int                       `json:"skipped"`
	Errors  int                       `json:"errors"`
	Rows    []ImportCategoryResultRow `json:"rows"`
}

// ImportAssetRow is one row in a bulk asset import request.
//
// AssigneeNo / AssigneeName / HolderName describe who holds the asset: an employee from the employee table
// (assigned_to), or someone outside it (holder_name). Status defaults to in_stock for a new row and is kept
// for an existing one; a row that names a holder but no status is imported as assigned.
type ImportAssetRow struct {
	AssetNo         string    `json:"asset_no"`
	Name            string    `json:"name"`
	SerialNumber    string    `json:"serial_number"`
	AssetType       AssetType `json:"asset_type"`
	CategoryName    string    `json:"category_name"`
	Brand           string    `json:"brand"`
	Model           string    `json:"model"`
	PurchaseDate    string    `json:"purchase_date"`
	PurchasePrice   *float64  `json:"purchase_price"`
	WarrantyExpiry  string    `json:"warranty_expiry"`
	Unit            string    `json:"unit"`
	Quantity        int       `json:"quantity"`
	DepartmentName  string    `json:"department_name"`
	ManagerNo       string    `json:"manager_employee_no"`
	PurchaseChannel string    `json:"purchase_channel"`
	Location        string    `json:"location"`
	Notes           string    `json:"notes"`
	AssigneeNo      string    `json:"assignee_employee_no"`
	AssigneeName    string    `json:"assignee_name"`
	HolderName      string    `json:"holder_name"`
	Status          string    `json:"status"`
	Ownership       string    `json:"ownership"`
}

func (row *ImportAssetRow) checkLengths() error {
	return apperrors.FirstErr(
		apperrors.CheckLen("asset_no", row.AssetNo, 50),
		apperrors.CheckLen("name", row.Name, 100),
		apperrors.CheckLen("serial_number", row.SerialNumber, 100),
		apperrors.CheckLen("brand", row.Brand, 100),
		apperrors.CheckLen("model", row.Model, 100),
		apperrors.CheckLen("unit", row.Unit, 20),
		apperrors.CheckLen("purchase_channel", row.PurchaseChannel, 100),
		apperrors.CheckLen("location", row.Location, 200),
		apperrors.CheckLen("assignee_name", row.AssigneeName, 100),
		apperrors.CheckLen("holder_name", row.HolderName, 100),
	)
}

type ImportAssetRequest struct {
	Rows      []ImportAssetRow `json:"rows" binding:"required"`
	Overwrite bool             `json:"overwrite"`
}

type ImportAssetResultRow struct {
	AssetNo      string         `json:"asset_no"`
	Name         string         `json:"name"`
	SerialNumber string         `json:"serial_number"`
	Action       string         `json:"action"` // "created" | "updated" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

func (r *ImportAssetResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

type ImportAssetResult struct {
	Total   int                    `json:"total"`
	Created int                    `json:"created"`
	Updated int                    `json:"updated"`
	Skipped int                    `json:"skipped"`
	Errors  int                    `json:"errors"`
	Rows    []ImportAssetResultRow `json:"rows"`
}
