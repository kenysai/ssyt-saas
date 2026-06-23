package position_config

import (
	"time"
)

// PositionConfig represents a job position configuration
type PositionConfig struct {
	ID        int        `json:"id"`
	Name      string     `json:"name"`
	Category  string     `json:"category"`   // tech/management/operation/general
	SortOrder int        `json:"sort_order"` // 排序权重
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// CreatePositionConfigRequest is the request for creating a position config
type CreatePositionConfigRequest struct {
	Name      string `json:"name" binding:"required"`
	Category  string `json:"category"`
	SortOrder int    `json:"sort_order"`
}

// UpdatePositionConfigRequest is the request for updating a position config
type UpdatePositionConfigRequest struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

// PositionConfigListResponse represents position config list response
type PositionConfigListResponse struct {
	Items []*PositionConfig `json:"items"`
	Total int               `json:"total"`
}

// PositionConfigFilter represents filter for position config list
type PositionConfigFilter struct {
	Category string `json:"category"`
	IsActive *bool  `json:"is_active"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

// Category constants
const (
	CategoryTech       = "tech"
	CategoryManagement = "management"
	CategoryOperation  = "operation"
	CategoryGeneral    = "general"
)

// CategoryLabels maps category to Chinese label
var CategoryLabels = map[string]string{
	CategoryTech:       "技术",
	CategoryManagement: "管理",
	CategoryOperation:  "运营",
	CategoryGeneral:    "通用",
}

// ReorderPositionRequest is the request for batch reorder positions
type ReorderPositionRequest struct {
	Items []ReorderPositionItem `json:"items" binding:"required"`
}

// ReorderPositionItem represents a single position reorder item
type ReorderPositionItem struct {
	ID        int `json:"id" binding:"required"`
	SortOrder int `json:"sort_order"`
}