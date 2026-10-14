// Package basecity maintains the list of cities offered as suggestions for an employee's Base地.
// employees.base_city is free text and is NOT linked to this list: renaming, deactivating or deleting
// an entry never changes any employee.
package basecity

import (
	"strings"
	"time"
	"unicode"
)

// BaseCity is one maintained suggestion.
type BaseCity struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	SortOrder     int       `json:"sort_order"`
	IsActive      bool      `json:"is_active"`
	EmployeeCount int       `json:"employee_count"` // non-deleted employees whose base_city is this city (case/space-insensitive)
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CreateRequest is the body of POST. sort_order nil = append at the end, is_active nil = true.
type CreateRequest struct {
	Name      string `json:"name"`
	SortOrder *int   `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
}

// UpdateRequest is the body of PUT. is_active is required; sort_order nil = unchanged.
type UpdateRequest struct {
	Name      string `json:"name"`
	SortOrder *int   `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
}

// ReorderRequest lists every live city id in the new order.
type ReorderRequest struct {
	IDs []int `json:"ids"`
}

const maxNameLen = 50

// Key is how two city texts are compared for "same city": whitespace removed, case folded. The SQL in
// the migration's unique index and in the repositories must stay in step with it.
func Key(s string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(s, unicode.IsSpace), ""))
}
