package workplace

import "time"

// Workplace is a physical place of work (an office) of one company. Employees pick one of their own
// company's workplaces. The name is unique within the company (ignoring case and whitespace); lists show the
// 我司 workplaces first, then everything by name in pinyin order (sort_key).
type Workplace struct {
	ID            int       `json:"id"`
	CompanyID     int       `json:"company_id"`
	CompanyName   string    `json:"company_name"`
	Name          string    `json:"name"`
	Type          string    `json:"type"`    // TypeOwn (我司), TypeISV or TypeOnsite (驻场)
	Address       string    `json:"address"` // optional, "" when none
	IsActive      bool      `json:"is_active"`
	EmployeeCount int       `json:"employee_count"` // non-deleted employees
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	// What an offer takes over when HR picks this workplace (with the address); "" when nothing was written.
	OfferSalaryStructure     string `json:"offer_salary_structure"`
	OfferSocialInsuranceNote string `json:"offer_social_insurance_note"`
}

// Workplace types: stored values, shown as 我司, ISV and 驻场 (a place at a client's site).
const (
	TypeOwn = "own"
	TypeISV = "isv"
	TypeOnsite = "onsite"
)

// SaveWorkplaceRequest is the body for POST and PUT. name is always required. On POST company_id is required,
// type defaults to TypeOwn, address to "" and is_active to true. On PUT is_active is required, an omitted (or
// null) type or address keeps the current value, and company_id, when sent, must equal the current one.
type SaveWorkplaceRequest struct {
	CompanyID *int    `json:"company_id"`
	Name      string  `json:"name"`
	Type      *string `json:"type"`
	Address   *string `json:"address"`
	IsActive  *bool   `json:"is_active"`

	// An omitted (or null) one keeps the current value on PUT and is "" on POST.
	OfferSalaryStructure     *string `json:"offer_salary_structure"`
	OfferSocialInsuranceNote *string `json:"offer_social_insurance_note"`
}

// Filter narrows the list.
type Filter struct {
	CompanyID *int
	Active    *bool  // nil = active and inactive
	Query     string // part of the name, ignoring case and whitespace like the uniqueness of names (text_key)
}

const (
	maxNameLen    = 100
	maxAddressLen = 255

	maxOfferSalaryStructureLen     = 500
	maxOfferSocialInsuranceNoteLen = 1000
)
