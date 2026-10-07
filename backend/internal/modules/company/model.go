package company

import "time"

// Company is a legal entity that employees belong to. Employee numbers are
// generated per company from prefix + zero-padded sequence.
type Company struct {
	ID               int       `json:"id"`
	Name             string    `json:"name"`
	EmployeeNoPrefix string    `json:"employee_no_prefix"`
	EmployeeNoWidth  int       `json:"employee_no_width"`
	EmployeeNoNext   int       `json:"employee_no_next"`
	IsWeComSynced    bool      `json:"is_wecom_synced"`
	EmployeeCount    int       `json:"employee_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// SaveCompanyRequest is the body for POST and PUT.
type SaveCompanyRequest struct {
	Name             string `json:"name"`
	EmployeeNoPrefix string `json:"employee_no_prefix"`
	EmployeeNoWidth  int    `json:"employee_no_width"`
	EmployeeNoNext   int    `json:"employee_no_next"`
	IsWeComSynced    bool   `json:"is_wecom_synced"`
}
