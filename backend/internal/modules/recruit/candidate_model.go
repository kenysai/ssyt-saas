package recruit

import (
	"encoding/json"
	"time"
)

// CandidateListItem is one row of the candidate list, the talent pool list and the recycle bin. It leaves out
// the heavy fields (resume text, experience) that only CandidateDetail carries.
type CandidateListItem struct {
	ID                int             `json:"id"`
	Name              string          `json:"name"`
	Phone             string          `json:"phone"`
	Email             *string         `json:"email"`
	CurrentStatus     Status          `json:"current_status"`
	BaseCity          string          `json:"base_city"`
	// DistrictCode is the dictionary province/city this candidate is based in; DistrictName is how a reader writes
	// it ("浙江 / 杭州" for a city, "香港" for a province) and DistrictNameEn the same name for an English screen
	// ("Zhejiang / Hangzhou", "Hong Kong"). The two channels are exclusive: a code means BaseCity is empty, a
	// text means there is no code.
	DistrictCode      *string         `json:"district_code"`
	DistrictName      *string         `json:"district_name,omitempty"`
	DistrictNameEn    string          `json:"district_name_en"`
	JobID             *int            `json:"job_id"`
	JobTitle          *string         `json:"job_title"`
	ProjectTeamID     *int            `json:"project_team_id"`
	ProjectTeamName   *string         `json:"project_team_name"`
	AIMatchScore      int             `json:"ai_match_score"`
	AIParsedInfo      json.RawMessage `json:"ai_parsed_info,omitempty"` // left out when ?light=true
	Age               *int            `json:"age"`
	ExpectedSalary    string          `json:"expected_salary"`
	YearsOfExperience *int            `json:"years_of_experience"`
	Source            string          `json:"source"`
	Education         json.RawMessage `json:"education"`
	AnalysisStatus    AnalysisStatus  `json:"analysis_status"`
	AIMandatoryCheck  json.RawMessage `json:"ai_mandatory_check"`
	InterviewCount    int             `json:"interview_count"`
	CreatedAt         time.Time       `json:"created_at"`
	DeletedAt         *time.Time      `json:"deleted_at"`
	// Rejection audit: set exactly when CurrentStatus is 淘汰.
	RejectionReason  *string    `json:"rejection_reason"`
	RejectionNote    *string    `json:"rejection_note"`
	RejectedAt       *time.Time `json:"rejected_at"`
	RejectedByUserID *string    `json:"rejected_by_user_id"`
	RejectedByName   *string    `json:"rejected_by_name"`
	CreatedByUserID  *string    `json:"created_by_user_id"`
	CreatedByName    *string    `json:"created_by_name"`
	// Talent pool: CandidateScope is "pool" exactly when ReservedAt is set.
	CandidateScope   Scope           `json:"candidate_scope"`
	ReserveReason    *string         `json:"reserve_reason"`
	ReserveDirection *string         `json:"reserve_direction"`
	ReserveTags      json.RawMessage `json:"reserve_tags"`
	ReserveNote      *string         `json:"reserve_note"`
	ReservedAt       *time.Time      `json:"reserved_at"`
	ReservedByUserID *string         `json:"reserved_by_user_id"`
	ReservedByName   *string         `json:"reserved_by_name"`
	// HasActiveDuplicate is true on the recycle bin list when a live candidate holds the same phone number
	// (restoring would fail); false everywhere else.
	HasActiveDuplicate bool `json:"has_active_duplicate"`

	// Resume intake: when the current analysis was queued (the screen counts "stuck for N min" from it), the
	// RECRUIT_* code of the last failed analysis, the name the resume file was uploaded as, whether there is a file.
	AnalysisStartedAt *time.Time `json:"analysis_started_at"`
	AnalysisError     *string    `json:"analysis_error"`
	ResumeFileName    *string    `json:"resume_file_name"`
	HasResumeFile     bool       `json:"has_resume_file"`

	// The best graded written exam (nil when none is graded yet); an exam that is only sent or submitted does not count.
	ExamScore          *int    `json:"exam_score"`
	ExamRecommendation *string `json:"exam_recommendation"`
}

// StabilityQA is one question of the phone stability assessment and what the candidate answered.
type StabilityQA struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// CandidateDetail is the full record: the list fields plus the heavy ones and what the detail drawer shows
// about the vacancy.
type CandidateDetail struct {
	CandidateListItem
	ResumeText          string          `json:"resume_text"`
	WorkExperience      json.RawMessage `json:"work_experience"`
	ProjectExperience   json.RawMessage `json:"project_experience"`
	SkillAssessment     json.RawMessage `json:"skill_assessment"`
	InterviewQuestions  json.RawMessage `json:"interview_question_bank"`
	StabilityAssessment string          `json:"stability_assessment"`
	StabilityQA         json.RawMessage `json:"stability_qa"`
	// ProjectTeamStabilityTemplate is the question template of the vacancy's team ([] when none).
	ProjectTeamStabilityTemplate []string  `json:"project_team_stability_template"`
	JobSalaryMin                 *int      `json:"job_salary_min"`
	JobSalaryMax                 *int      `json:"job_salary_max"`
	JobDescription               *string   `json:"job_description"`
	UpdatedAt                    time.Time `json:"updated_at"`
}

// Page is a page of a list.
type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// CandidateFilter is the query of the candidate list (GET /api/candidates). Empty = no condition.
type CandidateFilter struct {
	Status        string   // a single status; ignored when StatusIn is given
	StatusIn      []Status // several statuses
	JobID         int
	JobTitle      string // contains, case-insensitive
	BaseCity      string
	DistrictCode  string // a dictionary code, exactly; a province code also answers for every city under it
	ProjectTeamID int
	Keyword       string   // name or phone contains; in the talent pool also the resume text
	CreatorIDs    []string // entered by one of these users (within what the request may see)
	Scope         string   // pipeline (default) | pool | all
	Direction     string
	Tag           string
	ReserveReason string
	Degree        string // highest degree, exact
	YearsMin      *int
	YearsMax      *int
	ExamRec       string // a recommendation of a graded written exam, or "none" (no graded exam)
	OfferStatus   string // has an offer in this status (an OfferStatus value)
	Sort          string // created_desc (default) | created_asc | score_high | score_low | exam_high | exam_low
	Light         bool
	Page          int
	PageSize      int
}

// TrashFilter is the query of the recycle bin list.
type TrashFilter struct {
	Keyword  string
	DupOnly  bool
	Sort     string
	Order    string
	Page     int
	PageSize int
}

// CreatorOption is one entry of the "owner HR" filter.
type CreatorOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CreateCandidateRequest is the body of POST /api/candidates.
type CreateCandidateRequest struct {
	Name                string  `json:"name"`
	Phone               string  `json:"phone"`
	Email               *string `json:"email"`
	BaseCity            string  `json:"base_city"`
	DistrictCode        *string `json:"district_code"` // the dictionary province/city, exclusive with BaseCity
	JobID               *int    `json:"job_id"`
	ResumeText          string  `json:"resume_text"`
	ExpectedSalary      string  `json:"expected_salary"`
	YearsOfExperience   *int    `json:"years_of_experience"`
	Age                 *int    `json:"age"`
	Source              string  `json:"source"`
	StabilityAssessment string  `json:"stability_assessment"`
}

// UpdateCandidateRequest is the body of PUT /api/candidates/:id: only the fields that are sent change, a
// field sent as null clears it (name cannot be cleared). The status is not a field here: it only changes
// through POST /:id/status. Unknown keys, current_status included, are ignored.
type UpdateCandidateRequest struct {
	Name                Opt[string]        `json:"name"`
	Phone               Opt[string]        `json:"phone"`
	Email               Opt[string]        `json:"email"`
	BaseCity            Opt[string]        `json:"base_city"`
	DistrictCode        Opt[string]        `json:"district_code"` // the dictionary code; giving either channel clears the other
	JobID               Opt[int]           `json:"job_id"`
	ExpectedSalary      Opt[string]        `json:"expected_salary"`
	YearsOfExperience   Opt[int]           `json:"years_of_experience"`
	Age                 Opt[int]           `json:"age"`
	Source              Opt[string]        `json:"source"`
	StabilityAssessment Opt[string]        `json:"stability_assessment"`
	StabilityQA         Opt[[]StabilityQA] `json:"stability_qa"`
}

// ChangeStatusRequest is the body of POST /api/candidates/:id/status.
type ChangeStatusRequest struct {
	Status Status `json:"status"`
	Reason string `json:"reason"`
	Note   string `json:"note"`
}

// ToPoolRequest is the body of POST /api/candidates/:id/to-pool.
type ToPoolRequest struct {
	Reason    string   `json:"reason"`
	Direction string   `json:"direction"`
	Tags      []string `json:"tags"`
	Note      string   `json:"note"`
}

// RecommendRequest is the body of POST /api/candidates/:id/recommend.
type RecommendRequest struct {
	JobID int    `json:"job_id"`
	Note  string `json:"note"`
}

// NoteRequest is the body of POST /api/candidates/:id/timeline.
type NoteRequest struct {
	Content string `json:"content"`
}

// IDsRequest is the body of the batch trash endpoints.
type IDsRequest struct {
	IDs []int `json:"ids"`
}

// TimelineItem is one event of a candidate's history.
type TimelineItem struct {
	ID             int       `json:"id"`
	CandidateID    int       `json:"candidate_id"`
	EventType      EventType `json:"event_type"`
	Content        *string   `json:"content"`
	FromValue      *string   `json:"from_value"`
	ToValue        *string   `json:"to_value"`
	OperatorUserID *string   `json:"operator_user_id"` // null = the system or a public link
	OperatorName   *string   `json:"operator_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// Failure is one item a batch could not process.
type Failure struct {
	ID     int     `json:"id"`
	Name   *string `json:"name"`
	Reason string  `json:"reason"`
}

// RestoreResult is the answer of POST /api/candidates/trash/restore.
type RestoreResult struct {
	OK             bool      `json:"ok"`
	RequestedCount int       `json:"requested_count"`
	Restored       int       `json:"restored"`
	Failed         int       `json:"failed"`
	Failures       []Failure `json:"failures"`
}

// PurgeResult is the answer of the permanent-delete endpoints.
type PurgeResult struct {
	OK             bool      `json:"ok"`
	RequestedCount int       `json:"requested_count"`
	DeletedCount   int       `json:"deleted_count"`
	FailedCount    int       `json:"failed_count"`
	Failures       []Failure `json:"failures"`
}

// Actor is who does something: the signed-in user.
type Actor struct {
	ID      string
	Name    string
	IsAdmin bool
}
