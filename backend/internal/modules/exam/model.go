package exam

import "time"

// Status values for WrittenExam.Status.
const (
	StatusDraft     = "draft"
	StatusSent      = "sent"
	StatusSubmitted = "submitted"
	StatusGraded    = "graded"
	StatusExpired   = "expired"
	StatusVoid      = "void"
)

// Question types.
const (
	QuestionSingleChoice   = "single_choice"
	QuestionMultipleChoice = "multiple_choice"
	QuestionShortAnswer    = "short_answer"
	QuestionCode           = "code"
)

// Difficulty levels.
const (
	DifficultyJunior       = "junior"
	DifficultyIntermediate = "intermediate"
	DifficultySenior       = "senior"
)

// Recommendation values for WrittenExam.AIRecommendation.
const (
	RecommendationHire    = "推荐进面"
	RecommendationCaution = "谨慎"
	RecommendationReject  = "不建议"
)

// WrittenExam is an AI-generated, AI-graded technical written exam tied to a
// candidate application. All JSONB columns are surfaced as raw JSON strings
// (matching the recruitment module's convention for candidates.ai_parsed_info
// etc.) rather than being pre-parsed server-side.
type WrittenExam struct {
	ID          int  `json:"id"`
	CandidateID int  `json:"candidate_id"`
	JobID       *int `json:"job_id,omitempty"`

	Status     string `json:"status"`
	Difficulty string `json:"difficulty"`

	Questions *string `json:"questions,omitempty"` // hidden from candidate-facing responses; see PublicQuestions
	Answers   *string `json:"answers,omitempty"`

	AccessToken *string    `json:"-"`
	TokenExpiry *time.Time `json:"token_expiry,omitempty"`

	TimeLimitSeconds int        `json:"time_limit_seconds"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	TimeUsedSeconds  *int       `json:"time_used_seconds,omitempty"`
	AutoSubmitted    bool       `json:"auto_submitted"`

	SwitchCount     int     `json:"switch_count"`
	PasteCount      int     `json:"paste_count"`
	FullscreenExits int     `json:"fullscreen_exits"`
	Integrity       *string `json:"integrity,omitempty"`

	TotalScore       *int    `json:"total_score,omitempty"`
	AIRecommendation *string `json:"ai_recommendation,omitempty"`
	GradeResult      *string `json:"grade_result,omitempty"`

	SentAt      *time.Time `json:"sent_at,omitempty"`
	SubmittedAt *time.Time `json:"submitted_at,omitempty"`
	GradedAt    *time.Time `json:"graded_at,omitempty"`

	CreatedBy *int       `json:"created_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// GenerateExamRequest is the HR-facing exam-generation spec, mirroring
// rims-bodao's ExamGenerateIn.
type GenerateExamRequest struct {
	Difficulty       string `json:"difficulty"`
	SingleChoice     int    `json:"single_choice,omitempty"`
	MultipleChoice   int    `json:"multiple_choice,omitempty"`
	ShortAnswer      int    `json:"short_answer,omitempty"`
	Code             int    `json:"code,omitempty"`
	TimeLimitMinutes int    `json:"time_limit_minutes,omitempty"`
}

// Question is one exam question, used both for AI-response parsing and for
// building the candidate-facing (answer-stripped) view.
type Question struct {
	ID            int      `json:"id"`
	Type          string   `json:"type"`
	Dimension     string   `json:"dimension,omitempty"`
	Question      string   `json:"question"`
	Options       []string `json:"options,omitempty"`
	Answer        any      `json:"answer,omitempty"`         // string for single_choice, []string for multiple_choice; omitted from candidate view
	ScoringPoints string   `json:"scoring_points,omitempty"` // omitted from candidate view
	Language      string   `json:"language,omitempty"`
	Score         int      `json:"score"`
}

// QuestionSet is the parsed shape of WrittenExam.Questions.
type QuestionSet struct {
	DurationMinutes int        `json:"duration_minutes"`
	TotalScore      int        `json:"total_score"`
	Questions       []Question `json:"questions"`
}

// PublicQuestion strips answer/scoring_points from Question for the
// candidate-facing view, matching rims-bodao's _strip_answers.
type PublicQuestion struct {
	ID        int      `json:"id"`
	Type      string   `json:"type"`
	Dimension string   `json:"dimension,omitempty"`
	Question  string   `json:"question"`
	Options   []string `json:"options,omitempty"`
	Language  string   `json:"language,omitempty"`
	Score     int      `json:"score"`
}

type PublicQuestionSet struct {
	DurationMinutes int              `json:"duration_minutes"`
	TotalScore      int              `json:"total_score"`
	Questions       []PublicQuestion `json:"questions"`
}

// SubmitExamRequest is the candidate's answer submission, including
// client-reported anti-cheat signals (not server-verified - see migration
// plan memory on this known limitation, ported as-is from rims-bodao).
type SubmitExamRequest struct {
	Answers         map[string]any `json:"answers"`
	TimeUsedSeconds *int           `json:"time_used_seconds,omitempty"`
	AutoSubmitted   bool           `json:"auto_submitted,omitempty"`
	SwitchCount     int            `json:"switch_count,omitempty"`
	PasteCount      int            `json:"paste_count,omitempty"`
	FullscreenExits int            `json:"fullscreen_exits,omitempty"`
	Integrity       map[string]any `json:"integrity,omitempty"`
}

// GradeResult is the parsed shape of WrittenExam.GradeResult.
type GradeResult struct {
	TotalScore         int                       `json:"total_score"`
	DimensionScores    map[string]DimensionScore `json:"dimension_scores"`
	PerQuestion        []PerQuestionScore        `json:"per_question"`
	OverallComment     string                    `json:"overall_comment"`
	Strengths          []string                  `json:"strengths"`
	Weaknesses         []string                  `json:"weaknesses"`
	Recommendation     string                    `json:"recommendation"`
	InterviewFollowups []string                  `json:"interview_followups"`
}

type DimensionScore struct {
	Got  int `json:"got"`
	Full int `json:"full"`
}

type PerQuestionScore struct {
	ID      int    `json:"id"`
	Got     int    `json:"got"`
	Full    int    `json:"full"`
	Comment string `json:"comment"`
}

// PublicExamView is the sanitized payload shown to the candidate on the
// public exam-taking page.
type PublicExamView struct {
	CandidateName    string             `json:"candidate_name"`
	JobTitle         *string            `json:"job_title,omitempty"`
	Difficulty       string             `json:"difficulty"`
	Questions        *PublicQuestionSet `json:"questions,omitempty"`
	TimeLimitSeconds int                `json:"time_limit_seconds"`
	AlreadySubmitted bool               `json:"already_submitted"`
	SubmittedAt      *time.Time         `json:"submitted_at,omitempty"`
}
