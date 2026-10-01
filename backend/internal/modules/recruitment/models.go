package recruitment

import (
	"io"
	"mime/multipart"
	"time"
)

// JobStatus represents the status of a job posting
type JobStatus string

const (
	JobStatusDraft     JobStatus = "draft"
	JobStatusOpen      JobStatus = "open"
	JobStatusClosed    JobStatus = "closed"
	JobStatusOnHold    JobStatus = "on_hold"
	JobStatusFilled    JobStatus = "filled"
)

// Job represents a job position opening
type Job struct {
	ID              int       `json:"id"`
	Title           string    `json:"title"`
	Code            *string   `json:"code,omitempty"`
	DepartmentID    *int      `json:"department_id,omitempty"`
	Location        *string   `json:"location,omitempty"`
	EmploymentType  string    `json:"employment_type"` // full_time, part_time, contract, internship
	Status          JobStatus `json:"status"`
	Headcount       int       `json:"headcount"`
	FilledCount     int       `json:"filled_count"`
	MinSalary       *float64  `json:"min_salary,omitempty"`
	MaxSalary       *float64  `json:"max_salary,omitempty"`
	Currency        *string   `json:"currency,omitempty"`
	MinExperience   *int      `json:"min_experience,omitempty"` // years
	MaxExperience   *int      `json:"max_experience,omitempty"`
	MinEducation    *string   `json:"min_education,omitempty"`
	Responsibilities *string  `json:"responsibilities,omitempty"`
	Requirements    *string   `json:"requirements,omitempty"`
	Benefits        *string   `json:"benefits,omitempty"`
	PostedAt        *time.Time `json:"posted_at,omitempty"`
	ClosedAt        *time.Time `json:"closed_at,omitempty"`
	CreatedBy       *int      `json:"created_by,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`

	// StabilityTemplate is a raw JSON array of question strings HR asks the
	// candidate over the phone to assess job-hopping risk, e.g.
	// ["您上一份工作为什么离职？", "..."]. Surfaced as a raw JSON string
	// (like other JSONB columns in this module) rather than pre-parsed.
	StabilityTemplate *string `json:"stability_template,omitempty"`

	// Related data
	Department *DepartmentInfo `json:"department,omitempty"`
}

// DepartmentInfo for related data
type DepartmentInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CandidateStatus represents the status of a candidate
// Aligned with Blueprint: RESUME_UPLOADED -> SCREENING -> HR_INTERVIEW -> INTERNAL_INTERVIEW -> PROJECT_INTERVIEW -> OFFER -> ONBOARDING_CONFIRMED -> HIRED
type CandidateStatus string

const (
	CandidateStatusResumeUploaded     CandidateStatus = "resume_uploaded"
	CandidateStatusScreening          CandidateStatus = "screening"
	CandidateStatusHRInterview        CandidateStatus = "hr_intview"
	CandidateStatusInternalInterview  CandidateStatus = "internal_intview"
	CandidateStatusProjectInterview   CandidateStatus = "project_intview"
	CandidateStatusOffer              CandidateStatus = "offer"
	CandidateStatusOnboardingConfirmed CandidateStatus = "onboarding_confirmed"
	CandidateStatusHired              CandidateStatus = "hired"
	CandidateStatusRejected           CandidateStatus = "rejected"
	CandidateStatusWithdrawn          CandidateStatus = "withdrawn"
)

// ValidCandidateStatusTransitions defines allowed status transitions
var ValidCandidateStatusTransitions = map[CandidateStatus][]CandidateStatus{
	CandidateStatusResumeUploaded:     {CandidateStatusScreening, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusScreening:          {CandidateStatusHRInterview, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusHRInterview:        {CandidateStatusInternalInterview, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusInternalInterview:  {CandidateStatusProjectInterview, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusProjectInterview:   {CandidateStatusOffer, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusOffer:              {CandidateStatusOnboardingConfirmed, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusOnboardingConfirmed: {CandidateStatusHired, CandidateStatusRejected, CandidateStatusWithdrawn},
	CandidateStatusHired:              {}, // Terminal state
	CandidateStatusRejected:           {}, // Terminal state
	CandidateStatusWithdrawn:          {}, // Terminal state
}

// Candidate represents a job candidate
type Candidate struct {
	ID            int            `json:"id"`
	Name          string         `json:"name"`
	Email         *string        `json:"email,omitempty"`
	Phone         string         `json:"phone"`
	Source        string         `json:"source"` // referral, website, recruiter, linkedin, other
	SourceDetail  *string        `json:"source_detail,omitempty"`
	Status        CandidateStatus `json:"status"`
	CurrentCompany *string       `json:"current_company,omitempty"`
	CurrentTitle  *string        `json:"current_title,omitempty"`
	Experience    *int           `json:"experience,omitempty"` // years
	Education     *string        `json:"education,omitempty"`
	Location      *string        `json:"location,omitempty"`
	ExpectedSalary *float64      `json:"expected_salary,omitempty"`
	Currency      *string        `json:"currency,omitempty"`
	AvailableDate *string        `json:"available_date,omitempty"`
	ResumeURL     *string        `json:"resume_url,omitempty"`
	LinkedInURL   *string        `json:"linkedin_url,omitempty"`
	Notes         *string        `json:"notes,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     *time.Time     `json:"deleted_at,omitempty"`

	// AI resume analysis (populated by Service.AnalyzeCandidateResume). All
	// JSONB columns are surfaced as raw JSON strings, mirroring the existing
	// project.Project.LevelLabels convention rather than pre-parsing server-side.
	AIParsedInfo      *string `json:"ai_parsed_info,omitempty"`
	AIMatchScore      *int    `json:"ai_match_score,omitempty"`
	WorkExperience    *string `json:"work_experience,omitempty"`
	ProjectExperience *string `json:"project_experience,omitempty"`
	AIEducation       *string `json:"ai_education,omitempty"`
	SkillAssessment   *string `json:"skill_assessment,omitempty"`
	AIMandatoryCheck  *string `json:"ai_mandatory_check,omitempty"`
	AnalysisStatus    string  `json:"analysis_status"` // none, analyzing, done, failed

	// StabilityQA is the HR-filled phone assessment record, a raw JSON array
	// of {"question":"...","answer":"..."} objects. The question set comes
	// from the candidate's applied job's StabilityTemplate.
	StabilityQA *string `json:"stability_qa,omitempty"`

	// Stability risk judgment (populated by Service.AssessCandidateStability
	// from StabilityQA via TypeSafe). StabilityRiskScore is the position on
	// stabilityRiskLevels (0-indexed, can fall between levels).
	StabilityRiskScore      *float64   `json:"stability_risk_score,omitempty"`
	StabilityRiskConfidence *float64   `json:"stability_risk_confidence,omitempty"`
	StabilityRiskLabel      *string    `json:"stability_risk_label,omitempty"`
	StabilityRiskAssessedAt *time.Time `json:"stability_risk_assessed_at,omitempty"`

	// Related data
	Applications []*Application `json:"applications,omitempty"`
}

// Application represents a candidate's application to a job
type Application struct {
	ID          int            `json:"id"`
	CandidateID int            `json:"candidate_id"`
	JobID       int            `json:"job_id"`
	Status      CandidateStatus `json:"status"`
	AppliedAt   time.Time      `json:"applied_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   *time.Time     `json:"deleted_at,omitempty"`

	// Related data
	Candidate *Candidate `json:"candidate,omitempty"`
	Job       *Job       `json:"job,omitempty"`
}

// InterviewStatus represents the status of an interview
type InterviewStatus string

const (
	InterviewStatusScheduled   InterviewStatus = "scheduled"
	InterviewStatusCompleted   InterviewStatus = "completed"
	InterviewStatusCancelled   InterviewStatus = "cancelled"
	InterviewStatusNoShow      InterviewStatus = "no_show"
)

// InterviewType represents the type of interview
// Aligned with Blueprint: HR, INTERNAL, PROJECT_1, PROJECT_2, PROJECT_3
type InterviewType string

const (
	InterviewTypeHR        InterviewType = "hr"
	InterviewTypeInternal  InterviewType = "internal"
	InterviewTypeProject1  InterviewType = "project_1"
	InterviewTypeProject2  InterviewType = "project_2"
	InterviewTypeProject3  InterviewType = "project_3"
)

// Interview represents an interview session
type Interview struct {
	ID             int             `json:"id"`
	ApplicationID  int             `json:"application_id"`
	Type           InterviewType   `json:"type"`
	Round          int             `json:"round"`
	Status         InterviewStatus `json:"status"`
	ScheduledAt    *time.Time      `json:"scheduled_at,omitempty"`
	Duration       *int            `json:"duration,omitempty"` // minutes
	Location       *string         `json:"location,omitempty"` // physical location or meeting URL
	Notes          *string         `json:"notes,omitempty"`
	Feedback       *string         `json:"feedback,omitempty"`
	Rating         *int            `json:"rating,omitempty"` // 1-5
	Recommendation *string         `json:"recommendation,omitempty"` // strong_yes, yes, neutral, no, strong_no
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	DeletedAt      *time.Time      `json:"deleted_at,omitempty"`

	// Related data
	Interviewers []*Interviewer `json:"interviewers,omitempty"`
}

// Interviewer represents an interviewer in an interview
type Interviewer struct {
	ID           int       `json:"id"`
	InterviewID  int       `json:"interview_id"`
	EmployeeID   int       `json:"employee_id"`
	IsPrimary    bool      `json:"is_primary"`
	Feedback     *string   `json:"feedback,omitempty"`
	Rating       *int      `json:"rating,omitempty"`
	CreatedAt    time.Time `json:"created_at"`

	// Public feedback link (self-service, no login required)
	FeedbackToken        *string    `json:"-"` // never exposed over the authenticated API; only surfaced via the generate-token response
	FeedbackTokenExpiry   *time.Time `json:"feedback_token_expiry,omitempty"`
	FeedbackSubmittedAt   *time.Time `json:"feedback_submitted_at,omitempty"`
}

// OfferStatus represents the status of an offer
// Aligned with Blueprint: DRAFT -> PENDING_APPROVAL -> APPROVED -> SENT -> ACCEPTED -> ONBOARDING_CONFIRMED
type OfferStatus string

const (
	OfferStatusDraft              OfferStatus = "draft"
	OfferStatusPendingApproval    OfferStatus = "pending_approval"
	OfferStatusApproved           OfferStatus = "approved"
	OfferStatusApprovalRejected   OfferStatus = "approval_rejected"
	OfferStatusSent               OfferStatus = "sent"
	OfferStatusAccepted           OfferStatus = "accepted"
	OfferStatusDeclined           OfferStatus = "declined"
	OfferStatusExpired            OfferStatus = "expired"
	OfferStatusWithdrawn          OfferStatus = "withdrawn"
)

// ValidOfferStatusTransitions defines allowed status transitions
var ValidOfferStatusTransitions = map[OfferStatus][]OfferStatus{
	OfferStatusDraft:            {OfferStatusPendingApproval},
	OfferStatusPendingApproval:  {OfferStatusApproved, OfferStatusApprovalRejected},
	OfferStatusApproved:         {OfferStatusSent, OfferStatusWithdrawn},
	OfferStatusApprovalRejected: {OfferStatusDraft, OfferStatusWithdrawn}, // Can resubmit
	OfferStatusSent:             {OfferStatusAccepted, OfferStatusDeclined, OfferStatusExpired},
	OfferStatusAccepted:         {}, // Terminal - proceed to onboarding
	OfferStatusDeclined:         {}, // Terminal
	OfferStatusExpired:          {}, // Terminal
	OfferStatusWithdrawn:        {}, // Terminal
}

// Offer represents a job offer
type Offer struct {
	ID              int         `json:"id"`
	ApplicationID   int         `json:"application_id"`
	Status          OfferStatus `json:"status"`
	PositionTitle   string      `json:"position_title"`
	DepartmentID    *int        `json:"department_id,omitempty"`
	Salary          float64     `json:"salary"`
	Currency        string      `json:"currency"`
	SalaryFrequency string      `json:"salary_frequency"` // monthly, annual
	Bonus           *float64    `json:"bonus,omitempty"`
	StartDate       *time.Time  `json:"start_date,omitempty"`
	ProbationMonths *int        `json:"probation_months,omitempty"`
	WorkLocation    *string     `json:"work_location,omitempty"`
	Benefits        *string     `json:"benefits,omitempty"`
	Notes           *string     `json:"notes,omitempty"`
	SentAt          *time.Time  `json:"sent_at,omitempty"`
	ExpiresAt       *time.Time  `json:"expires_at,omitempty"`
	RespondedAt     *time.Time  `json:"responded_at,omitempty"`
	CreatedBy       *int        `json:"created_by,omitempty"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	DeletedAt       *time.Time  `json:"deleted_at,omitempty"`

	// Candidate self-service accept/decline via public token link
	OfferToken          *string    `json:"-"` // never exposed over the authenticated API; only surfaced via the generate-link response
	OfferTokenExpiry     *time.Time `json:"offer_token_expiry,omitempty"`
	PhoneVerifyAttempts  int        `json:"-"`
	CandidateDecidedAt   *time.Time `json:"candidate_decided_at,omitempty"`
	CandidateIP          *string    `json:"-"`
	SignatureData        *string    `json:"signature_data,omitempty"`
	CandidateNote        *string    `json:"candidate_note,omitempty"`
	DeclineReason        *string    `json:"decline_reason,omitempty"`

	// Related data
	Application *Application `json:"application,omitempty"`
}

// Request/Response types

type CreateJobRequest struct {
	Title           string  `json:"title"`
	Code            string  `json:"code,omitempty"`
	DepartmentID    int     `json:"department_id,omitempty"`
	Location        string  `json:"location,omitempty"`
	EmploymentType  string  `json:"employment_type"`
	Headcount       int     `json:"headcount,omitempty"`
	MinSalary       float64 `json:"min_salary,omitempty"`
	MaxSalary       float64 `json:"max_salary,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	MinExperience   int     `json:"min_experience,omitempty"`
	MaxExperience   int     `json:"max_experience,omitempty"`
	MinEducation    string  `json:"min_education,omitempty"`
	Responsibilities string `json:"responsibilities,omitempty"`
	Requirements    string  `json:"requirements,omitempty"`
	Benefits        string  `json:"benefits,omitempty"`
}

type UpdateJobRequest struct {
	Title           string  `json:"title,omitempty"`
	Code            string  `json:"code,omitempty"`
	DepartmentID    int     `json:"department_id,omitempty"`
	Location        string  `json:"location,omitempty"`
	Headcount       int     `json:"headcount,omitempty"`
	MinSalary       float64 `json:"min_salary,omitempty"`
	MaxSalary       float64 `json:"max_salary,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	MinExperience   int     `json:"min_experience,omitempty"`
	MaxExperience   int     `json:"max_experience,omitempty"`
	MinEducation    string  `json:"min_education,omitempty"`
	Responsibilities string `json:"responsibilities,omitempty"`
	Requirements    string  `json:"requirements,omitempty"`
	Benefits        string  `json:"benefits,omitempty"`
}

type JobFilter struct {
	Title        string   `json:"title,omitempty"`
	DepartmentID *int     `json:"department_id,omitempty"`
	Status       JobStatus `json:"status,omitempty"`
	Page         int      `json:"page,omitempty"`
	PageSize     int      `json:"page_size,omitempty"`
}

type CreateCandidateRequest struct {
	Name           string  `json:"name"`
	Email          string  `json:"email,omitempty"`
	Phone          string  `json:"phone"`
	Source         string  `json:"source"`
	SourceDetail   string  `json:"source_detail,omitempty"`
	CurrentCompany string  `json:"current_company,omitempty"`
	CurrentTitle   string  `json:"current_title,omitempty"`
	Experience     int     `json:"experience,omitempty"`
	Education      string  `json:"education,omitempty"`
	Location       string  `json:"location,omitempty"`
	ExpectedSalary float64 `json:"expected_salary,omitempty"`
	Currency       string  `json:"currency,omitempty"`
	AvailableDate  string  `json:"available_date,omitempty"`
	ResumeURL      string  `json:"resume_url,omitempty"`
	LinkedInURL    string  `json:"linkedin_url,omitempty"`
	Notes          string  `json:"notes,omitempty"`
}

type UpdateCandidateRequest struct {
	Name           string  `json:"name,omitempty"`
	Email          string  `json:"email,omitempty"`
	Phone          string  `json:"phone,omitempty"`
	SourceDetail   string  `json:"source_detail,omitempty"`
	CurrentCompany string  `json:"current_company,omitempty"`
	CurrentTitle   string  `json:"current_title,omitempty"`
	Experience     int     `json:"experience,omitempty"`
	Education      string  `json:"education,omitempty"`
	Location       string  `json:"location,omitempty"`
	ExpectedSalary float64 `json:"expected_salary,omitempty"`
	Currency       string  `json:"currency,omitempty"`
	AvailableDate  string  `json:"available_date,omitempty"`
	ResumeURL      string  `json:"resume_url,omitempty"`
	LinkedInURL    string  `json:"linkedin_url,omitempty"`
	Notes          string  `json:"notes,omitempty"`
}

type CandidateFilter struct {
	Name     string          `json:"name,omitempty"`
	Status   CandidateStatus `json:"status,omitempty"`
	Source   string          `json:"source,omitempty"`
	JobID    *int            `json:"job_id,omitempty"`
	Page     int             `json:"page,omitempty"`
	PageSize int             `json:"page_size,omitempty"`
}

type CreateApplicationRequest struct {
	CandidateID int `json:"candidate_id"`
	JobID       int `json:"job_id"`
}

type CreateInterviewRequest struct {
	ApplicationID int      `json:"application_id"`
	Type          string   `json:"type"`
	Round         int      `json:"round"`
	ScheduledAt   string   `json:"scheduled_at,omitempty"`
	Duration      int      `json:"duration,omitempty"`
	Location      string   `json:"location,omitempty"`
	InterviewerIDs []int   `json:"interviewer_ids,omitempty"`
}

type UpdateInterviewRequest struct {
	ScheduledAt   string `json:"scheduled_at,omitempty"`
	Duration      int    `json:"duration,omitempty"`
	Location      string `json:"location,omitempty"`
	Notes         string `json:"notes,omitempty"`
	Feedback      string `json:"feedback,omitempty"`
	Rating        int    `json:"rating,omitempty"`
	Recommendation string `json:"recommendation,omitempty"`
}

type CreateOfferRequest struct {
	ApplicationID   int     `json:"application_id"`
	PositionTitle   string  `json:"position_title"`
	DepartmentID    int     `json:"department_id,omitempty"`
	Salary          float64 `json:"salary"`
	Currency        string  `json:"currency"`
	SalaryFrequency string  `json:"salary_frequency"`
	Bonus           float64 `json:"bonus,omitempty"`
	StartDate       string  `json:"start_date,omitempty"`
	ProbationMonths int     `json:"probation_months,omitempty"`
	WorkLocation    string  `json:"work_location,omitempty"`
	Benefits        string  `json:"benefits,omitempty"`
	Notes           string  `json:"notes,omitempty"`
	ExpiresAt       string  `json:"expires_at,omitempty"`
}

type UpdateOfferRequest struct {
	PositionTitle   string  `json:"position_title,omitempty"`
	Salary          float64 `json:"salary,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	SalaryFrequency string  `json:"salary_frequency,omitempty"`
	Bonus           float64 `json:"bonus,omitempty"`
	StartDate       string  `json:"start_date,omitempty"`
	ProbationMonths int     `json:"probation_months,omitempty"`
	WorkLocation    string  `json:"work_location,omitempty"`
	Benefits        string  `json:"benefits,omitempty"`
	Notes           string  `json:"notes,omitempty"`
	ExpiresAt       string  `json:"expires_at,omitempty"`
}

type JobListResponse struct {
	Items    []*Job `json:"items"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

type CandidateListResponse struct {
	Items    []*Candidate `json:"items"`
	Total    int          `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
}

type ApplicationListResponse struct {
	Items    []*Application `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

type InterviewListResponse struct {
	Items    []*Interview `json:"items"`
	Total    int          `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
}

type OfferListResponse struct {
	Items    []*Offer `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"page_size"`
}

// CandidateTrackLog represents an append-only history record for candidate
// As required by Blueprint: Candidate track is append-only
type CandidateTrackLog struct {
	ID          int             `json:"id"`
	CandidateID int             `json:"candidate_id"`
	Action      string          `json:"action"` // create, update, stage_change, interview_scheduled, offer_sent, hired, rejected, withdrawn
	FromStage   *CandidateStatus `json:"from_stage,omitempty"`
	ToStage     *CandidateStatus `json:"to_stage,omitempty"`
	Note        *string         `json:"note,omitempty"`
	OperatorID  *int            `json:"operator_id,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// CandidateAttachment represents a file attached to a candidate
type CandidateAttachment struct {
	ID          int        `json:"id"`
	CandidateID int        `json:"candidate_id"`
	Name        string     `json:"name"`
	FileType    *string    `json:"file_type,omitempty"` // resume, portfolio, certificate, other
	FileURL     *string    `json:"file_url,omitempty"`
	FileSize    *int       `json:"file_size,omitempty"`
	StorageKey  *string    `json:"-"` // internal/infra/storage key; not exposed over API, used to open/delete the underlying file
	UploadedBy  *int       `json:"uploaded_by,omitempty"`
	UploadedAt  time.Time  `json:"uploaded_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// OnboardingRecord represents the onboarding process for a hired candidate
type OnboardingRecord struct {
	ID           int         `json:"id"`
	CandidateID  int         `json:"candidate_id"`
	OfferID      int         `json:"offer_id"`
	Status       string      `json:"status"` // pending, confirmed, completed, cancelled
	ConfirmedBy  *int        `json:"confirmed_by,omitempty"`
	ConfirmedAt  *time.Time  `json:"confirmed_at,omitempty"`
	OnboardDate  *time.Time  `json:"onboard_date,omitempty"`
	EmployeeID   *int        `json:"employee_id,omitempty"` // Created employee after onboarding
	Notes        *string     `json:"notes,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

// OfferEmailLog represents an email sent for an offer
type OfferEmailLog struct {
	ID           int         `json:"id"`
	OfferID      int         `json:"offer_id"`
	SentTo       string      `json:"sent_to"`
	Subject      string      `json:"subject"`
	BodySnapshot *string     `json:"body_snapshot,omitempty"`
	SentBy       *int        `json:"sent_by,omitempty"`
	SentAt       time.Time   `json:"sent_at"`
	SendStatus   string      `json:"send_status"` // pending, sent, failed
	ErrorMessage *string     `json:"error_message,omitempty"`
}

// Request/Response types for track log
type CandidateTrackLogListResponse struct {
	Items    []*CandidateTrackLog `json:"items"`
	Total    int                  `json:"total"`
}

type CreateTrackLogRequest struct {
	Action     string `json:"action"`
	FromStage  string `json:"from_stage,omitempty"`
	ToStage    string `json:"to_stage,omitempty"`
	Note       string `json:"note,omitempty"`
	OperatorID int    `json:"operator_id,omitempty"`
}

// Helper functions for status validation

// IsValidTransition checks if a candidate status transition is valid
func IsValidCandidateTransition(from, to CandidateStatus) bool {
	allowed, exists := ValidCandidateStatusTransitions[from]
	if !exists {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// IsValidOfferTransition checks if an offer status transition is valid
func IsValidOfferTransition(from, to OfferStatus) bool {
	allowed, exists := ValidOfferStatusTransitions[from]
	if !exists {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// UploadAttachmentRequest for file uploads
type UploadAttachmentRequest struct {
	Name     string                `json:"name"`
	FileType string                `json:"file_type"`
	File     multipart.File        `json:"-"`
	Header   *multipart.FileHeader `json:"-"`
}

// Helper to read file content (for future use with S3/OSS)
func (r *UploadAttachmentRequest) ReadContent() ([]byte, error) {
	if r.File == nil {
		return nil, io.EOF
	}
	return io.ReadAll(r.File)
}
