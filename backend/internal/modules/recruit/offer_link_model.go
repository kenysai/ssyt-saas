package recruit

import "time"

// What the public offer link answers with. The candidate sees the letter and what they did with it; never the
// HR notes, the other offers, the link itself or anything about other candidates.

// OfferLinkMeta is shown before the phone digits are asked for: the masked number as a hint, and who is writing.
type OfferLinkMeta struct {
	MaskedPhone    string `json:"masked_phone"` // 138****5678; "" when the candidate has no usable number
	CompanyName    string `json:"company_name"`
	CompanyHRPhone string `json:"company_hr_phone"`
}

// OfferLinkVerified is the answer of a successful phone check.
type OfferLinkVerified struct {
	OK            bool        `json:"ok"`
	CandidateName string      `json:"candidate_name"`
	Position      string      `json:"position"`
	Readonly      bool        `json:"readonly"` // already accepted or declined: shown for reading only
	Status        OfferStatus `json:"status"`
}

// OfferLetter is the content of the letter. The company's words are the ones frozen when the offer was sent.
type OfferLetter struct {
	CompanyName             string `json:"company_name"`
	CompanyHRPhone          string `json:"company_hr_phone"`
	CompanyPayrollBank      string `json:"company_payroll_bank"`
	CompanyInternshipClause string `json:"company_internship_clause"`
	CompanyValidDays        *int   `json:"company_valid_days"`
	CompanyDocuments        string `json:"company_documents"`

	CandidateName       string  `json:"candidate_name"`
	Position            string  `json:"position"`
	ContractYears       int     `json:"contract_years"`
	ProbationMonths     int     `json:"probation_months"`
	ProbationSalaryRate int     `json:"probation_salary_rate"`
	SalaryValue         *int    `json:"salary_value"`
	SalaryText          string  `json:"salary_text"`
	SalaryStructure     string  `json:"salary_structure"`
	SocialInsuranceNote string  `json:"social_insurance_note"`
	Benefits            string  `json:"benefits"`
	OnboardDate         *string `json:"onboard_date"`
	OnboardTime         string  `json:"onboard_time"`
	WorkLocation        string  `json:"work_location"`
	WorkHours           string  `json:"work_hours"`
	OfferDate           string  `json:"offer_date"` // the day the offer was written, in Beijing time: 2026年10月21日

	Status             OfferStatus `json:"status"`
	CandidateDecidedAt *time.Time  `json:"candidate_decided_at"`
	SignatureData      *string     `json:"signature_data"` // only of an accepted offer
}

// OfferLinkDecision says which offer and candidate a decision made through the link was about (for the audit
// trail: no names).
type OfferLinkDecision struct {
	OfferID     int
	CandidateID int
}
