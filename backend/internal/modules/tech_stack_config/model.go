package tech_stack_config

import (
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

type TechStackConfig struct {
	ID        int        `json:"id"`
	Name      string     `json:"name"`
	SortOrder int        `json:"sort_order"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

type CreateRequest struct {
	Name      string `json:"name" binding:"required,max=100"`
	SortOrder int    `json:"sort_order"`
}

type UpdateRequest struct {
	Name      string `json:"name" binding:"max=100"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

type ListResponse struct {
	Items []*TechStackConfig `json:"items"`
	Total int                `json:"total"`
}

type ReorderItem struct {
	ID        int `json:"id" binding:"required"`
	SortOrder int `json:"sort_order"`
}

type ReorderRequest struct {
	Items []ReorderItem `json:"items" binding:"required"`
}

// ImportRow is one row in a tech stack config import request
type ImportRow struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

// ImportRequest is the payload for bulk tech stack config import
type ImportRequest struct {
	Rows      []ImportRow `json:"rows" binding:"required"`
	Overwrite bool        `json:"overwrite"`
}

// ImportResultRow is the result for a single row
type ImportResultRow struct {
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
	Total   int               `json:"total"`
	Created int               `json:"created"`
	Updated int               `json:"updated"`
	Skipped int               `json:"skipped"`
	Errors  int               `json:"errors"`
	Rows    []ImportResultRow `json:"rows"`
}
