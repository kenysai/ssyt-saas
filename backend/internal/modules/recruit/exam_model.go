package recruit

import (
	"encoding/json"
	"time"
)

// The written exam (rims' AI 笔试大师): HR has a paper made for one candidate from the resume and the vacancy, sends
// the candidate a link, the candidate answers without an account, the paper is graded and HR sees the result. The
// table is written_exams (migrations 000044 and 000180).

// ExamStatus is the stored state of an exam. "In progress" and "expired" are derived (ExamView.DisplayState).
type ExamStatus string

const (
	ExamDraft     ExamStatus = "draft"
	ExamSent      ExamStatus = "sent"
	ExamSubmitted ExamStatus = "submitted"
	ExamGraded    ExamStatus = "graded"
)

// Question types.
const (
	QSingle   = "single_choice"
	QMultiple = "multiple_choice"
	QShort    = "short_answer"
	QCode     = "code"
)

// The four things a question examines (rims' wording). A question whose dimension is none of these is filed under
// the first, as rims did.
const (
	DimCore   = "岗位核心技能"
	DimResume = "简历真实性核验"
	DimSolve  = "解决问题能力"
	DimBasics = "基础知识"
)

const (
	examTotal   = 100 // a paper is always worth 100 points
	examVersion = 1   // the shape of the questions column
)

var examDimensions = []string{DimCore, DimResume, DimSolve, DimBasics}

// Difficulty levels.
var examDifficulties = []string{"初级", "中级", "高级"}

// The recommendations (the CHECK of written_exams.ai_recommendation).
const (
	RecHire    = "推荐进面"
	RecCaution = "谨慎"
	RecReject  = "不建议"
)

// ExamQuestion is one question of a paper (the questions column holds an ExamPaper).
type ExamQuestion struct {
	ID        int      `json:"id"`
	Type      string   `json:"type"`
	Dimension string   `json:"dimension"`
	Question  string   `json:"question"`
	Options   []string `json:"options,omitempty"`
	// Answer is the reference answer of a choice question: a letter ("A") or, for several, a list of letters.
	Answer        any      `json:"answer,omitempty"`
	ScoringPoints []string `json:"scoring_points,omitempty"`
	Language      string   `json:"language,omitempty"`
	Score         int      `json:"score"`
}

// IsChoice says whether the question is graded by code.
func (q ExamQuestion) IsChoice() bool { return q.Type == QSingle || q.Type == QMultiple }

// ExamPaper is the content of written_exams.questions.
type ExamPaper struct {
	Version         int            `json:"version"`
	DurationMinutes int            `json:"duration_minutes"`
	TotalScore      int            `json:"total_score"`
	Questions       []ExamQuestion `json:"questions"`
}

// find returns the question with the id.
func (p ExamPaper) find(id int) (ExamQuestion, bool) {
	for _, q := range p.Questions {
		if q.ID == id {
			return q, true
		}
	}
	return ExamQuestion{}, false
}

// ExamView is what HR sees of an exam: everything, the reference answers included, and neither the token nor its
// hash. The token exists in the answer of "send" only.
type ExamView struct {
	ID              int             `json:"id"`
	CandidateID     int             `json:"candidate_id"`
	JobID           *int            `json:"job_id"`
	JobTitle        *string         `json:"job_title"`
	Status          ExamStatus      `json:"status"`
	DisplayState    string          `json:"display_state"`
	Difficulty      string          `json:"difficulty"`
	Questions       json.RawMessage `json:"questions"`
	Answers         json.RawMessage `json:"answers"`
	TimeLimitSecs   int             `json:"time_limit_seconds"`
	StartedAt       *time.Time      `json:"started_at"`
	DeadlineAt      *time.Time      `json:"deadline_at"`
	SubmittedAt     *time.Time      `json:"submitted_at"`
	SubmitKind      *string         `json:"submit_kind"`
	LateSeconds     int             `json:"late_seconds"`
	TimeUsedSecs    *int            `json:"time_used_seconds"`
	AutoSubmitted   bool            `json:"auto_submitted"`
	SwitchCount     int             `json:"switch_count"`
	PasteCount      int             `json:"paste_count"`
	FullscreenExits int             `json:"fullscreen_exits"`
	Integrity       json.RawMessage `json:"integrity"`
	Signals         json.RawMessage `json:"signals"`
	ObjectiveScore  *int            `json:"objective_score"`
	ObjectiveFull   *int            `json:"objective_full"`
	TotalScore      *int            `json:"total_score"`
	Recommendation  *string         `json:"ai_recommendation"`
	GradeResult     json.RawMessage `json:"grade_result"`
	Review          json.RawMessage `json:"review"`
	Grader          *string         `json:"grader"`
	HasLink         bool            `json:"has_link"`
	TokenExpiry     *time.Time      `json:"token_expiry"`
	SentAt          *time.Time      `json:"sent_at"`
	GradedAt        *time.Time      `json:"graded_at"`
	CreatedAt       time.Time       `json:"created_at"`
	CreatedByName   *string         `json:"created_by_name"`
}

// The derived states of an exam, as the interface words them (待发送 / 已发送 / 作答中 / 已过期 / 待判卷 / 已判卷).
const (
	DisplayDraft      = "draft"
	DisplaySent       = "sent"
	DisplayInProgress = "in_progress"
	DisplayExpired    = "expired"
	DisplaySubmitted  = "submitted"
	DisplayGraded     = "graded"
)

// examDisplayState derives what to show: "in progress" is a sent exam that was started, "expired" a sent exam
// that was never started whose link has run out.
func examDisplayState(status ExamStatus, startedAt, tokenExpiry *time.Time, now time.Time) string {
	switch status {
	case ExamDraft:
		return DisplayDraft
	case ExamSubmitted:
		return DisplaySubmitted
	case ExamGraded:
		return DisplayGraded
	}
	if startedAt != nil {
		return DisplayInProgress
	}
	if tokenExpiry != nil && tokenExpiry.Before(now) {
		return DisplayExpired
	}
	return DisplaySent
}

// GenerateExamRequest is what HR asks for. An absent field has rims' default (中级; 3 single choices, no multiple
// choice, 4 short answers, 1 code question; no limit set = the AI's suggestion).
type GenerateExamRequest struct {
	Difficulty       *string `json:"difficulty"`
	SingleChoice     *int    `json:"single_choice"`
	MultipleChoice   *int    `json:"multiple_choice"`
	ShortAnswer      *int    `json:"short_answer"`
	Code             *int    `json:"code"`
	TimeLimitMinutes *int    `json:"time_limit_minutes"`
}

// SendExamRequest is the body of the send call.
type SendExamRequest struct {
	Force bool `json:"force"`
}

// ExamLink is the answer of the send call: the only time the token is ever shown.
type ExamLink struct {
	Link   string    `json:"link"`
	Expiry time.Time `json:"expiry"`
}

// ReviewQuestion is HR's score for one question; a nil entry in the request takes the override away.
type ReviewQuestion struct {
	Got     *int   `json:"got"`
	Comment string `json:"comment"`
}

// ReviewExamRequest overrides scores. Questions is keyed by the question id; a null value revokes the override.
// Recommendation: absent = unchanged, "" = back to the system's suggestion, a value = HR's own.
type ReviewExamRequest struct {
	Questions      map[string]*ReviewQuestion `json:"questions"`
	Recommendation *string                    `json:"recommendation"`
}

// InterviewQuestionRequest adds a question to the candidate's interview reference list.
type InterviewQuestionRequest struct {
	Question string `json:"question"`
	Source   string `json:"source"`
}

// RemoveInterviewQuestionRequest names the question that is expected at the index.
type RemoveInterviewQuestionRequest struct {
	Question string `json:"question"`
}

// InterviewQuestions is the answer of the two interview-question calls: the candidate's whole list.
type InterviewQuestions struct {
	List json.RawMessage `json:"interview_question_bank"`
}
