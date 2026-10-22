package recruit

import (
	"encoding/json"
	"time"
)

// What the public feedback page gets to see about a candidate: deliberately less than the candidate record. No
// phone, e-mail, expected salary, age, risk warnings, mandatory checks, resume text and no id of anything.

// FeedbackView is the page of a feedback link that has not been answered yet.
type FeedbackView struct {
	CandidateName      string                `json:"candidate_name"`
	JobTitle           *string               `json:"job_title"`
	ProjectTeamName    *string               `json:"project_team_name"`
	RoundNumber        int                   `json:"round_number"`
	AppointmentTime    time.Time             `json:"appointment_time"`
	BaseCity           string                `json:"base_city"`
	YearsOfExperience  *int                  `json:"years_of_experience"`
	Education          json.RawMessage       `json:"education"`
	WorkExperience     json.RawMessage       `json:"work_experience"`
	ProjectExperience  json.RawMessage       `json:"project_experience"`
	AIEvaluation       *FeedbackAIEvaluation `json:"ai_evaluation"`
	InterviewQuestions []FeedbackQuestion    `json:"interview_questions"`
	AlreadySubmitted   bool                  `json:"already_submitted"`
	SubmittedAt        *time.Time            `json:"submitted_at"`
	Expired            bool                  `json:"expired"`
}

// FeedbackSubmittedView is all a link that was answered already shows: that it was, and when.
type FeedbackSubmittedView struct {
	AlreadySubmitted bool      `json:"already_submitted"`
	SubmittedAt      time.Time `json:"submitted_at"`
}

// FeedbackAIEvaluation is the conclusion part of the candidate's AI evaluation (the keys of ai_parsed_info the
// interviewer may see).
type FeedbackAIEvaluation struct {
	TotalScore           json.RawMessage `json:"total_score"`
	Dimensions           json.RawMessage `json:"dimensions"`
	CoreAdvantages       json.RawMessage `json:"core_advantages"`
	InterviewSuggestions json.RawMessage `json:"interview_suggestions"`
}

// FeedbackQuestion is one suggested interview question.
type FeedbackQuestion struct {
	Question string `json:"question"`
	Source   string `json:"source"`
}

// SubmitFeedbackRequest is what the interviewer sends. A rating is 1 to 5, or absent.
type SubmitFeedbackRequest struct {
	TechnicalRating       *int   `json:"technical_rating"`
	CommunicationRating   *int   `json:"communication_rating"`
	LearningRating        *int   `json:"learning_rating"`
	OverallRecommendation string `json:"overall_recommendation"`
	TechnicalFeedback     string `json:"technical_feedback"`
}

// feedbackTarget is the interview behind a feedback token and what the page shows of its candidate.
type feedbackTarget struct {
	InterviewID, CandidateID, Round int
	At                              time.Time
	InterviewerName                 string
	Expiry                          time.Time
	SubmittedAt                     *time.Time
	CandidateName, BaseCity         string
	Years                           *int
	Education, Work, Projects       json.RawMessage
	AIParsed, Questions             json.RawMessage
	JobTitle, TeamName              *string
}
