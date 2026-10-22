package recruit

import "time"

// Interview is one interview of a candidate. The feedback token itself is never part of it: only whether one
// exists, when it expires and when the interviewer answered.
type Interview struct {
	ID                  int             `json:"id"`
	CandidateID         int             `json:"candidate_id"`
	RoundNumber         int             `json:"round_number"`
	AppointmentTime     time.Time       `json:"appointment_time"`
	InterviewerName     string          `json:"interviewer_name"`
	InterviewerUserID   *string         `json:"interviewer_user_id"`
	InterviewerUserName *string         `json:"interviewer_user_name"`
	Result              InterviewResult `json:"result"`
	TechnicalFeedback   string          `json:"technical_feedback"`
	MeetingLink         *string         `json:"meeting_link"`
	MeetingPlatform     *string         `json:"meeting_platform"`
	// JobID, JobTitle and ProjectTeamName are the vacancy the candidate was on when the interview was scheduled
	// (a snapshot: moving the candidate to another job later does not change it).
	JobID               *int       `json:"job_id"`
	JobTitle            *string    `json:"job_title"`
	ProjectTeamName     *string    `json:"project_team_name"`
	RecordedByUserID    string     `json:"recorded_by_user_id"`
	RecordedByName      *string    `json:"recorded_by_name"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	HasFeedbackToken    bool       `json:"has_feedback_token"`
	FeedbackTokenExpiry *time.Time `json:"feedback_token_expiry"`
	FeedbackSubmittedAt *time.Time `json:"feedback_submitted_at"`
}

// CalendarItem is one interview on the calendar, with what the calendar shows about the candidate.
type CalendarItem struct {
	ID                     int             `json:"id"`
	CandidateID            int             `json:"candidate_id"`
	CandidateName          string          `json:"candidate_name"`
	CandidatePhone         string          `json:"candidate_phone"`
	CandidateCurrentStatus Status          `json:"candidate_current_status"`
	CandidateAIScore       int             `json:"candidate_ai_score"`
	JobTitle               *string         `json:"job_title"`
	ProjectTeamName        *string         `json:"project_team_name"`
	RoundNumber            int             `json:"round_number"`
	AppointmentTime        time.Time       `json:"appointment_time"`
	InterviewerName        string          `json:"interviewer_name"`
	Result                 InterviewResult `json:"result"`
	TechnicalFeedback      string          `json:"technical_feedback"`
	MeetingLink            *string         `json:"meeting_link"`
	MeetingPlatform        *string         `json:"meeting_platform"`
}

// CreateInterviewRequest schedules an interview (result 待面试, the default) or records one that has happened.
// AppointmentTime is RFC 3339 with a zone. AdvanceTo only matters for a result other than 待面试 (default
// next_round). rims' override_gate / override_reason are not read.
type CreateInterviewRequest struct {
	RoundNumber       *int    `json:"round_number"`
	AppointmentTime   string  `json:"appointment_time"`
	InterviewerName   string  `json:"interviewer_name"`
	InterviewerUserID *string `json:"interviewer_user_id"`
	Result            string  `json:"result"`
	TechnicalFeedback string  `json:"technical_feedback"`
	MeetingLink       *string `json:"meeting_link"`
	MeetingPlatform   *string `json:"meeting_platform"`
	AdvanceTo         string  `json:"advance_to"`
}

// UpdateInterviewRequest changes the fields that were sent. AdvanceTo has no default here: without it, changing
// one concrete result into another moves nobody.
type UpdateInterviewRequest struct {
	RoundNumber       Opt[int]    `json:"round_number"`
	AppointmentTime   Opt[string] `json:"appointment_time"`
	InterviewerName   Opt[string] `json:"interviewer_name"`
	InterviewerUserID Opt[string] `json:"interviewer_user_id"`
	Result            Opt[string] `json:"result"`
	TechnicalFeedback Opt[string] `json:"technical_feedback"`
	MeetingLink       Opt[string] `json:"meeting_link"`
	MeetingPlatform   Opt[string] `json:"meeting_platform"`
	AdvanceTo         Opt[string] `json:"advance_to"`
}

// FeedbackTokenRequest asks for a feedback link; Rotate replaces a link that is still valid with a new one
// (the old one stops working).
type FeedbackTokenRequest struct {
	Rotate bool `json:"rotate"`
}

// FeedbackToken is the answer to a feedback link request. Link is relative to the site's address.
type FeedbackToken struct {
	Token  string    `json:"token"`
	Link   string    `json:"link"`
	Expiry time.Time `json:"expiry"`
}

// InterviewerOption is a user who can be named as the interviewer's own account.
type InterviewerOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ParseLinkRequest is a pasted invitation.
type ParseLinkRequest struct {
	Text string `json:"text"`
}
