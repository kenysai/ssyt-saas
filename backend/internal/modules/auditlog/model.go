// Package auditlog is the read-only viewer of the audit trail (table audit_events, written by pkg/audit).
// There is deliberately no API that changes or deletes an event.
package auditlog

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var (
	// ErrInvalidParam: a query parameter that is not what it should be (REQUEST_PARAM_INVALID {param}).
	ErrInvalidParam = apperrors.ParamInvalid
	ErrRangeOrder   = apperrors.Def(http.StatusBadRequest, "AUDIT_RANGE_ORDER", "开始时间不能晚于结束时间")
	ErrRangeTooLong = apperrors.Def(http.StatusBadRequest, "AUDIT_RANGE_TOO_LONG", "时间范围不能超过 92 天").With("max", 92)
	ErrNotFound     = apperrors.Def(http.StatusNotFound, "AUDIT_EVENT_NOT_FOUND", "审计记录不存在")
)

const (
	DefaultPageSize = 50
	MaxPageSize     = 500
	DefaultRange    = 7 * 24 * time.Hour
	MaxRange        = 92 * 24 * time.Hour
	// MaxExportRows caps one CSV export.
	MaxExportRows = 50000
	exportPage    = 1000
)

// Row is one event as the list and the export show it.
type Row struct {
	ID          int64     `json:"id"`
	OccurredAt  time.Time `json:"occurred_at"`
	Category    string    `json:"category"`
	Action      string    `json:"action"`
	Outcome     string    `json:"outcome"`
	UserID      *string   `json:"user_id"`
	UserName    *string   `json:"user_name"`
	IP          *string   `json:"ip"`
	Method      string    `json:"method"`
	Route       string    `json:"route"`
	Path        string    `json:"path"`
	Query       string    `json:"query"`
	Resource    string    `json:"resource"`
	ResourceID  *string   `json:"resource_id"`
	Status      int       `json:"status"`
	DurationMS  int       `json:"duration_ms"`
	RepeatCount int       `json:"repeat_count"`
	Summary     *string   `json:"summary"`
	RequestID   *string   `json:"request_id"`
}

// Event is a full row (the detail view).
type Event struct {
	Row
	EmployeeID *int            `json:"employee_id"`
	Roles      []string        `json:"roles"`
	DataScope  *string         `json:"data_scope"`
	UserAgent  *string         `json:"user_agent"`
	Details    json.RawMessage `json:"details"`
}

// ListResult is a page; there is no total (counting the whole table is expensive).
type ListResult struct {
	Items      []Row  `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

// RawFilter holds the query parameters as the client sent them.
type RawFilter struct {
	From, To, User, Category, Action, Resource, Outcome, IP, Q, Cursor, PageSize string
}

// Filter is a validated RawFilter.
type Filter struct {
	From, To time.Time
	User     string
	Category string
	Action   string
	Resource string
	Outcome  string
	IP       string
	Q        string
	After    *cursor
	PageSize int
}

// Status is what GET /audit/status answers.
type Status struct {
	Enabled       bool           `json:"enabled"`
	LogReads      bool           `json:"log_reads"`
	RetentionDays int            `json:"retention_days"`
	QueueDepth    int            `json:"queue_depth"`
	Counters      audit.Counters `json:"counters"`
	OldestEventAt *time.Time     `json:"oldest_event_at"`
}
