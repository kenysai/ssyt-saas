package workplace

import "time"

// Workplace is a physical place of work. An own or isv workplace belongs to a company; an onsite one is a place at
// a client's site and belongs to that client. Employees may pick any active workplace, whatever their own company.
// The name is unique across all workplaces (ignoring case and whitespace); lists show the 我司 workplaces first, then
// everything by name in pinyin order (sort_key).
type Workplace struct {
	ID              int       `json:"id"`
	CompanyID       *int      `json:"company_id"` // set for own and isv, null for onsite
	CompanyName     string    `json:"company_name"`
	ClientID        *int      `json:"client_id"` // set for onsite, null for own and isv
	ClientName      string    `json:"client_name"`
	ClientShortName string    `json:"client_short_name"`
	Name            string    `json:"name"`
	Type            string    `json:"type"`    // TypeOwn (我司), TypeISV or TypeOnsite (驻场)
	Address         string    `json:"address"` // optional, "" when none
	// DistrictCode is the dictionary province/city the workplace sits in (a province on its own is allowed: 北京,
	// 香港); DistrictName is how a reader writes it and DistrictNameEn the same name for an English screen. The
	// detailed address stays in Address.
	DistrictCode    *string   `json:"district_code"`
	DistrictName    *string   `json:"district_name,omitempty"`
	DistrictNameEn  string    `json:"district_name_en"`
	IsActive        bool      `json:"is_active"`
	EmployeeCount   int       `json:"employee_count"` // people employed today whose workplace it is
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	// What an offer takes over when HR picks this workplace (with the address); "" when nothing was written.
	OfferSalaryStructure     string `json:"offer_salary_structure"`
	OfferSocialInsuranceNote string `json:"offer_social_insurance_note"`
}

// Workplace types: stored values, shown as 我司, ISV and 驻场 (a place at a client's site).
const (
	TypeOwn    = "own"
	TypeISV    = "isv"
	TypeOnsite = "onsite"
)

// SaveWorkplaceRequest is the body for POST and PUT. name is always required. The owner follows the type: company_id
// for own and isv, client_id for onsite; the one the type does not use is ignored and cleared. On POST the type
// defaults to TypeOwn, address to "" and is_active to true. On PUT is_active is required and an omitted (or null)
// type, address or owner keeps the current value.
type SaveWorkplaceRequest struct {
	CompanyID *int    `json:"company_id"`
	ClientID  *int    `json:"client_id"`
	Name      string  `json:"name"`
	Type      *string `json:"type"`
	Address   *string `json:"address"`
	IsActive  *bool   `json:"is_active"`

	// DistrictCode is the dictionary province/city of the workplace: omitted to leave it alone (PUT) or no code
	// (POST), "" to clear it, otherwise the six-digit code of a live `districts` row. A stale one is refused.
	DistrictCode *string `json:"district_code"`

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
