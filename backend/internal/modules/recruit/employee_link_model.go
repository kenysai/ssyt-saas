package recruit

import "github.com/dgt-saas/backend/internal/modules/employee"

// LinkedEmployee is the employee a candidate was turned into (the identity of an employee outside the
// requester's employee data scope is not told: the employee field is then null).
type LinkedEmployee struct {
	ID         int    `json:"id"`
	EmployeeNo string `json:"employee_no"`
	Name       string `json:"name"`
	Status     string `json:"status"`
}

// EmployeeLinkInfo is GET /candidates/:id/employee-link. Linked: the candidate points at a live employee.
// Stale: it points at one that was deleted since (creating a record again is allowed). Eligible: a record
// may be created now (the duplicate check is not part of it); Reason is the RECRUIT_EMPLOYEE_* code when not.
type EmployeeLinkInfo struct {
	Linked   bool            `json:"linked"`
	Employee *LinkedEmployee `json:"employee"`
	Stale    bool            `json:"stale"`
	Eligible bool            `json:"eligible"`
	Reason   *string         `json:"reason"`
}

// EmployeeDraft is the form of the new employee as the candidate and the accepted offer suggest it. Every
// field is optional: a value that cannot be taken is left out and named in Dropped.
type EmployeeDraft struct {
	Name        string `json:"name"`
	Phone       string `json:"phone,omitempty"`
	Email       string `json:"email,omitempty"`
	Position    string `json:"position,omitempty"`
	CompanyID   *int   `json:"company_id,omitempty"`
	WorkplaceID *int   `json:"workplace_id,omitempty"`
	BaseCity    string `json:"base_city,omitempty"`
	HireDate    string `json:"hire_date,omitempty"` // YYYY-MM-DD
	ProjectID   *int   `json:"project_id,omitempty"`
}

// DraftSalary is the offer's monthly pay, only for someone who may write HR profiles.
type DraftSalary struct {
	Value         int     `json:"value"`
	Frequency     string  `json:"frequency"`
	EffectiveDate *string `json:"effective_date"`
}

// DroppedField is a value the draft wanted to carry over but could not.
type DroppedField struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// EmployeeDraftResponse is GET /candidates/:id/employee-draft. It is a suggestion; nothing is stored.
type EmployeeDraftResponse struct {
	Draft                EmployeeDraft    `json:"draft"`
	Salary               *DraftSalary     `json:"salary"`
	Dropped              []DroppedField   `json:"dropped"`
	Matches              []DuplicateMatch `json:"matches"`
	OfferID              int              `json:"offer_id"`
	CandidateStatus      Status           `json:"candidate_status"`
	DefaultMarkOnboarded bool             `json:"default_mark_onboarded"`
}

// CreateEmployeeInput is POST /candidates/:id/create-employee: the employee form and three switches.
type CreateEmployeeInput struct {
	employee.CreateEmployeeRequest
	ConfirmDuplicates bool `json:"confirm_duplicates"` // "not the same person" for the matches that ask for it
	MarkOnboarded     bool `json:"mark_onboarded"`     // also move a 待入职 candidate to 已入职
	WriteSalary       bool `json:"write_salary"`       // also write the offer's monthly pay into the HR profile
}

// CreateEmployeeResult is the 201 answer.
type CreateEmployeeResult struct {
	Employee        *employee.Employee `json:"employee"`
	CandidateStatus Status             `json:"candidate_status"`
	Linked          bool               `json:"linked"`
}

// LinkResult is the answer of linking a candidate to an existing employee.
type LinkResult struct {
	Employee        LinkedEmployee `json:"employee"`
	CandidateStatus Status         `json:"candidate_status"`
	Linked          bool           `json:"linked"`
}

// LinkEmployeeInput is POST /candidates/:id/link-employee.
type LinkEmployeeInput struct {
	EmployeeID    int  `json:"employee_id" binding:"required,min=1"`
	MarkOnboarded bool `json:"mark_onboarded"`
}

// EmployeeScope is the requester's employee data scope: Limited is a department scope, then only the
// employees of DeptIDs are theirs to see.
type EmployeeScope struct {
	Limited bool
	DeptIDs []int
}
