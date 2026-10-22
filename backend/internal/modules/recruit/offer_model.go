package recruit

import (
	"encoding/json"
	"time"
)

// Offer is one offer of a candidate, as HR sees it. The link token and its hash never leave the database.
type Offer struct {
	ID          int         `json:"id"`
	CandidateID int         `json:"candidate_id"`
	Status      OfferStatus `json:"status"`

	CompanyID   int    `json:"company_id"`
	CompanyName string `json:"company_name"` // the display name at the last save (frozen when sent)
	// CompanySnapshot is what the company looked like when the offer was sent (null for a draft): the letter is
	// printed from it, so a later edit of the company does not change an offer already sent.
	CompanySnapshot json.RawMessage `json:"company_snapshot"`
	WorkplaceID     *int            `json:"workplace_id"`
	WorkplaceName   *string         `json:"workplace_name"`

	Position            string  `json:"position"`
	Base                string  `json:"base"`
	ContractYears       int     `json:"contract_years"`
	OnboardTime         string  `json:"onboard_time"`
	WorkHours           string  `json:"work_hours"`
	SalaryText          string  `json:"salary_text"`
	SalaryValue         *int    `json:"salary_value"` // yuan per month
	SalaryStructure     string  `json:"salary_structure"`
	ProbationMonths     int     `json:"probation_months"`
	ProbationSalaryRate int     `json:"probation_salary_rate"`
	SocialInsuranceNote string  `json:"social_insurance_note"`
	Benefits            string  `json:"benefits"`
	OnboardDate         *string `json:"onboard_date"` // YYYY-MM-DD
	WorkLocation        string  `json:"work_location"`
	Notes               *string `json:"notes"` // internal, never shown to the candidate

	RejectionReason    *string    `json:"rejection_reason"`
	RejectionNote      *string    `json:"rejection_note"`
	CandidateNote      *string    `json:"candidate_note"`
	CandidateDecidedAt *time.Time `json:"candidate_decided_at"` // set when the candidate decided through the link
	HasSignature       bool       `json:"has_signature"`
	SignatureData      *string    `json:"signature_data"`
	LinkExpiresAt      *time.Time `json:"link_expires_at"`
	LinkLocked         bool       `json:"link_locked"` // too many wrong phone digits: HR must generate a new link

	CreatedByUserID string    `json:"created_by_user_id"`
	CreatedByName   *string   `json:"created_by_name"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// OfferInput is the body of POST (create) and PUT (partial update) of an offer. A field that is not sent keeps
// its value (on create: the default below); null clears a text, date or amount, and puts a number with a
// default back to it.
//
// Defaults on create: contract_years 3, probation_months 3, probation_salary_rate 80 and every text empty: no
// company's address, hours, salary structure, social insurance or benefits are written for HR.
type OfferInput struct {
	CompanyID           Opt[int]    `json:"company_id"` // required on create
	WorkplaceID         Opt[int]    `json:"workplace_id"`
	Position            Opt[string] `json:"position"`
	Base                Opt[string] `json:"base"`
	ContractYears       Opt[int]    `json:"contract_years"`
	OnboardTime         Opt[string] `json:"onboard_time"`
	WorkHours           Opt[string] `json:"work_hours"`
	SalaryText          Opt[string] `json:"salary_text"`
	SalaryValue         Opt[int]    `json:"salary_value"`
	SalaryStructure     Opt[string] `json:"salary_structure"`
	ProbationMonths     Opt[int]    `json:"probation_months"`
	ProbationSalaryRate Opt[int]    `json:"probation_salary_rate"`
	SocialInsuranceNote Opt[string] `json:"social_insurance_note"`
	Benefits            Opt[string] `json:"benefits"`
	OnboardDate         Opt[string] `json:"onboard_date"`
	WorkLocation        Opt[string] `json:"work_location"`
	Notes               Opt[string] `json:"notes"`
}

// RejectOfferRequest is the body of POST /offers/:oid/reject.
type RejectOfferRequest struct {
	Reason         string `json:"reason"`
	Note           string `json:"note"`
	MoveToRejected bool   `json:"move_to_rejected"`
}

// OfferLink is the answer of POST /offers/:oid/generate-link: the path of the public page (the frontend puts its
// own origin in front) and when it stops working. The token is shown this once; only its hash is stored.
type OfferLink struct {
	Link      string    `json:"link"`
	ExpiresAt time.Time `json:"expires_at"`
}

// companySnapshot is the issuing company as of the moment an offer is sent (offers.company_snapshot).
type companySnapshot struct {
	CompanyID        int    `json:"company_id"`
	LegalName        string `json:"legal_name"`
	DisplayName      string `json:"display_name"`
	HRPhone          string `json:"hr_phone"`
	PayrollBank      string `json:"payroll_bank"`
	InternshipClause string `json:"internship_clause"`
	ValidDays        *int   `json:"valid_days"`
	Documents        string `json:"documents"`
}
