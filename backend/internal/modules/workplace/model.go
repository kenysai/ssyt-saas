package workplace

import "time"

// Workplace is a physical place of work (an office) of one company. Employees pick one of their own
// company's workplaces; the name is the identity, the alias is what people actually call the place.
type Workplace struct {
	ID            int       `json:"id"`
	CompanyID     int       `json:"company_id"`
	CompanyName   string    `json:"company_name"`
	Name          string    `json:"name"`
	Alias         string    `json:"alias"`        // optional, "" when none
	Address       string    `json:"address"`      // optional, "" when none
	DisplayName   string    `json:"display_name"` // alias when there is one, otherwise the name
	SortOrder     int       `json:"sort_order"`
	IsActive      bool      `json:"is_active"`
	EmployeeCount int       `json:"employee_count"` // non-deleted employees
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// SaveWorkplaceRequest is the body for POST and PUT. On POST company_id is required and is_active defaults
// to true; on PUT is_active is required and company_id, when sent, must equal the current one.
type SaveWorkplaceRequest struct {
	CompanyID *int   `json:"company_id"`
	Name      string `json:"name"`
	Alias     string `json:"alias"`
	Address   string `json:"address"`
	SortOrder int    `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
}

// Filter narrows the list.
type Filter struct {
	CompanyID  *int
	ActiveOnly bool
	Query      string // matches the name or the alias, case-insensitively
}

const (
	maxNameLen    = 100
	maxAliasLen   = 100
	maxAddressLen = 255
)
