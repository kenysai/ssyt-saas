package company

import (
	"bytes"
	"encoding/json"
	"time"
)

// Company is a legal entity that employees belong to. Employee numbers are
// generated per company from prefix + zero-padded sequence.
type Company struct {
	ID               int       `json:"id"`
	Name             string    `json:"name"`
	EmployeeNoPrefix string    `json:"employee_no_prefix"`
	EmployeeNoWidth  int       `json:"employee_no_width"`
	EmployeeNoNext   int       `json:"employee_no_next"`
	IsWeComSynced    bool      `json:"is_wecom_synced"`
	// IsOwn marks our own company: the one whose people the dashboard counts as ours (at most one).
	IsOwn         bool      `json:"is_own"`
	EmployeeCount int       `json:"employee_count"` // people employed today; the delete guard counts every record
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	// The company as the issuer of recruitment offers. DisplayName is what the letter calls the company (the legal
	// Name when none was set); IsActive says whether offers may still be issued in its name; IsDefault marks the
	// company the offer form starts from (at most one); Version is the optimistic lock of the edit form.
	DisplayName string `json:"display_name"`
	HRPhone     string `json:"hr_phone"`
	IsActive    bool   `json:"is_active"`
	IsDefault   bool   `json:"is_default"`
	Version     int    `json:"version"`
	OfferCount  int    `json:"offer_count"`
	// The sentences of the offer letter that are this company's own (empty = left out of the letter).
	OfferPayrollBank      string `json:"offer_payroll_bank"`
	OfferInternshipClause string `json:"offer_internship_clause"`
	OfferValidDays        *int   `json:"offer_valid_days"`
	OfferDocuments        string `json:"offer_documents"`
}

// hideOfferDetails blanks what the offer letter says (and the edit version and offer count), keeping the shape.
func (c *Company) hideOfferDetails() {
	c.HRPhone, c.OfferPayrollBank, c.OfferInternshipClause, c.OfferDocuments = "", "", "", ""
	c.OfferValidDays, c.Version, c.OfferCount = nil, 0, 0
}

// SaveCompanyRequest is the body for POST and PUT.
type SaveCompanyRequest struct {
	Name             string `json:"name"`
	EmployeeNoPrefix string `json:"employee_no_prefix"`
	EmployeeNoWidth  int    `json:"employee_no_width"`
	EmployeeNoNext   int    `json:"employee_no_next"`
	IsWeComSynced    bool   `json:"is_wecom_synced"`
	IsOwn            bool   `json:"is_own"`
	// Optional: a field that is not sent keeps its stored value (a new company: display_name is the name, the rest
	// empty). Version, when sent, must be the one the client read: 409 when the company changed since.
	DisplayName           *string `json:"display_name"`
	HRPhone               *string `json:"hr_phone"`
	Version               *int    `json:"version"`
	OfferPayrollBank      *string `json:"offer_payroll_bank"`
	OfferInternshipClause *string `json:"offer_internship_clause"`
	OfferValidDays        OptInt  `json:"offer_valid_days"` // null clears it
	OfferDocuments        *string `json:"offer_documents"`
}

// OptInt is an optional integer that tells "not sent" from null: Set is true when the key was present, Value is
// nil for null.
type OptInt struct {
	Set   bool
	Value *int
}

// UnmarshalJSON records that the key was present.
func (o *OptInt) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Value = nil
		return nil
	}
	var v int
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}
