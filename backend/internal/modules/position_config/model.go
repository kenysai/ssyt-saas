package position_config

import (
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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
	Name      string `json:"name" binding:"required,max=100"`
	Category  string `json:"category" binding:"max=50"`
	SortOrder int    `json:"sort_order"`
}

// UpdatePositionConfigRequest is the request for updating a position config
type UpdatePositionConfigRequest struct {
	Name      string `json:"name" binding:"max=100"`
	Category  string `json:"category" binding:"max=50"`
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

// ImportPositionRow is one row in a position config import request
type ImportPositionRow struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	SortOrder int    `json:"sort_order"`
}

// ImportPositionRequest is the payload for bulk position config import
type ImportPositionRequest struct {
	Rows      []ImportPositionRow `json:"rows" binding:"required"`
	Overwrite bool                `json:"overwrite"`
}

// ImportPositionResultRow is the result for a single row
type ImportPositionResultRow struct {
	Name         string         `json:"name"`
	Action       string         `json:"action"` // "created" | "updated" | "skipped" | "error"
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorDetails map[string]any `json:"error_details,omitempty"`
}

// fail marks the row as failed with err (see apperrors.RowError).
func (r *ImportPositionResultRow) fail(err error) {
	r.Action = "error"
	r.ErrorCode, r.Error, r.ErrorDetails = apperrors.RowError(err)
}

// ImportPositionResult is the full import response
type ImportPositionResult struct {
	Total   int                        `json:"total"`
	Created int                        `json:"created"`
	Updated int                        `json:"updated"`
	Skipped int                        `json:"skipped"`
	Errors  int                        `json:"errors"`
	Rows    []ImportPositionResultRow `json:"rows"`
}