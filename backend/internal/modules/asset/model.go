package asset

import "time"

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
	AssetStatusInStock     AssetStatus = "in_stock"
	AssetStatusAssigned    AssetStatus = "assigned"
	AssetStatusUnderRepair AssetStatus = "under_repair"
	AssetStatusRetired     AssetStatus = "retired"
)

type EventType string

const (
	EventTypeInbound     EventType = "inbound"
	EventTypeAssign      EventType = "assign"
	EventTypeUnassign    EventType = "unassign"
	EventTypeRepairStart EventType = "repair_start"
	EventTypeRepairEnd   EventType = "repair_end"
	EventTypeOutbound    EventType = "outbound"
)

type Asset struct {
	ID             int         `json:"id"`
	Name           string      `json:"name"`
	SerialNumber   *string     `json:"serial_number"`
	AssetType      AssetType   `json:"asset_type"`
	Brand          *string     `json:"brand"`
	Model          *string     `json:"model"`
	PurchaseDate   *string     `json:"purchase_date"`
	PurchasePrice  *float64    `json:"purchase_price"`
	WarrantyExpiry *string     `json:"warranty_expiry"`
	Status         AssetStatus `json:"status"`
	AssignedTo     *int        `json:"assigned_to"`
	AssigneeName   *string     `json:"assignee_name"`
	Notes          *string     `json:"notes"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

type LifecycleEvent struct {
	ID           int       `json:"id"`
	AssetID      int       `json:"asset_id"`
	EventType    EventType `json:"event_type"`
	EmployeeID   *int      `json:"employee_id"`
	EmployeeName *string   `json:"employee_name"`
	OccurredAt   time.Time `json:"occurred_at"`
	Note         *string   `json:"note"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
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
	InStock      int            `json:"in_stock"`
	Assigned     int            `json:"assigned"`
	UnderRepair  int            `json:"under_repair"`
	Retired      int            `json:"retired"`
	ByType       []TypeCount    `json:"by_type"`
	ByEmployee   []EmployeeAssets `json:"by_employee"`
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

type CreateAssetRequest struct {
	Name           string    `json:"name" binding:"required"`
	SerialNumber   string    `json:"serial_number"`
	AssetType      AssetType `json:"asset_type" binding:"required"`
	Brand          string    `json:"brand"`
	Model          string    `json:"model"`
	PurchaseDate   string    `json:"purchase_date"`
	PurchasePrice  *float64  `json:"purchase_price"`
	WarrantyExpiry string    `json:"warranty_expiry"`
	Notes          string    `json:"notes"`
	InboundNote    string    `json:"inbound_note"`
}

type UpdateAssetRequest struct {
	Name           string    `json:"name"`
	SerialNumber   string    `json:"serial_number"`
	AssetType      AssetType `json:"asset_type"`
	Brand          string    `json:"brand"`
	Model          string    `json:"model"`
	PurchaseDate   string    `json:"purchase_date"`
	PurchasePrice  *float64  `json:"purchase_price"`
	WarrantyExpiry string    `json:"warranty_expiry"`
	Notes          string    `json:"notes"`
}

type AssignRequest struct {
	EmployeeID int    `json:"employee_id" binding:"required"`
	Note       string `json:"note"`
}

type ActionRequest struct {
	Note string `json:"note"`
}

type AssetFilter struct {
	Keyword   string
	AssetType string
	Status    string
	Page      int
	PageSize  int
}

type AssetListResponse struct {
	Items    []*Asset `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"page_size"`
}
