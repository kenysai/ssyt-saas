package recruitment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const feedbackTokenExpiry = 7 * 24 * time.Hour

var (
	ErrFeedbackLinkNotFound          = errors.New("interview feedback link not found")
	ErrFeedbackLinkExpired           = errors.New("interview feedback link expired")
	ErrFeedbackAlreadySubmitted      = errors.New("feedback has already been submitted for this link")
	ErrFeedbackInvalidRecommendation = errors.New("overall recommendation must be one of: 通过, 未通过, 待定")
)

var validFeedbackRecommendations = map[string]struct{}{
	"通过": {}, "未通过": {}, "待定": {},
}

// InterviewFeedbackView is the sanitized payload shown to an interviewer on
// the public feedback form - candidate/job/round context, no internal IDs
// or unrelated candidate data.
type InterviewFeedbackView struct {
	CandidateName         string     `json:"candidate_name"`
	JobTitle              *string    `json:"job_title,omitempty"`
	Round                 int        `json:"round"`
	ScheduledAt           *time.Time `json:"scheduled_at,omitempty"`
	CandidateCurrentTitle *string    `json:"candidate_current_title,omitempty"`
	CandidateExperience   *int       `json:"candidate_experience,omitempty"`
	AlreadySubmitted      bool       `json:"already_submitted"`
	SubmittedAt           *time.Time `json:"submitted_at,omitempty"`
}

// InterviewFeedbackSubmitRequest mirrors rims-bodao's FeedbackSubmitIn -
// star ratings plus free-text technical feedback, formatted into a single
// readable string on submit.
type InterviewFeedbackSubmitRequest struct {
	TechnicalRating       *int   `json:"technical_rating,omitempty"`
	CommunicationRating   *int   `json:"communication_rating,omitempty"`
	LearningRating        *int   `json:"learning_rating,omitempty"`
	OverallRecommendation string `json:"overall_recommendation,omitempty"`
	TechnicalFeedback     string `json:"technical_feedback"`
}

// GenerateInterviewFeedbackToken creates (or idempotently reuses) a public
// feedback token for one interviewer, valid for 7 days. Reuses the existing
// token if it's unexpired and unsubmitted, matching rims-bodao's
// generate_feedback_token idempotency.
func (s *Service) GenerateInterviewFeedbackToken(ctx context.Context, interviewerID int) (string, time.Time, error) {
	interviewer, err := s.repo.GetInterviewerByID(ctx, interviewerID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to get interviewer: %w", err)
	}
	if interviewer == nil {
		return "", time.Time{}, errors.New("interviewer not found")
	}

	now := time.Now()
	reusable := interviewer.FeedbackToken != nil &&
		interviewer.FeedbackTokenExpiry != nil && interviewer.FeedbackTokenExpiry.After(now) &&
		interviewer.FeedbackSubmittedAt == nil
	if reusable {
		return *interviewer.FeedbackToken, *interviewer.FeedbackTokenExpiry, nil
	}

	token, err := randomFeedbackToken()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to generate token: %w", err)
	}
	expiry := now.Add(feedbackTokenExpiry)

	if err := s.repo.SetInterviewerFeedbackToken(ctx, interviewerID, token, expiry); err != nil {
		return "", time.Time{}, fmt.Errorf("failed to save feedback token: %w", err)
	}

	return token, expiry, nil
}

// GetInterviewFeedbackView returns the sanitized candidate/interview context
// shown on the public feedback form.
func (s *Service) GetInterviewFeedbackView(ctx context.Context, token string) (*InterviewFeedbackView, error) {
	interviewer, err := s.repo.GetInterviewerByFeedbackToken(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get interviewer by token: %w", err)
	}
	if interviewer == nil {
		return nil, ErrFeedbackLinkNotFound
	}
	if interviewer.FeedbackTokenExpiry == nil || interviewer.FeedbackTokenExpiry.Before(time.Now()) {
		return nil, ErrFeedbackLinkExpired
	}

	interview, err := s.repo.GetInterviewByID(ctx, interviewer.InterviewID)
	if err != nil {
		return nil, fmt.Errorf("failed to get interview: %w", err)
	}
	if interview == nil {
		return nil, ErrFeedbackLinkNotFound
	}

	app, err := s.repo.GetApplicationByID(ctx, interview.ApplicationID)
	if err != nil {
		return nil, fmt.Errorf("failed to get application: %w", err)
	}
	if app == nil {
		return nil, ErrFeedbackLinkNotFound
	}
	candidate, err := s.repo.GetCandidateByID(ctx, app.CandidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, ErrFeedbackLinkNotFound
	}

	var jobTitle *string
	if job, _ := s.repo.GetJobByID(ctx, app.JobID); job != nil {
		jobTitle = &job.Title
	}

	return &InterviewFeedbackView{
		CandidateName:         candidate.Name,
		JobTitle:              jobTitle,
		Round:                 interview.Round,
		ScheduledAt:           interview.ScheduledAt,
		CandidateCurrentTitle: candidate.CurrentTitle,
		CandidateExperience:   candidate.Experience,
		AlreadySubmitted:      interviewer.FeedbackSubmittedAt != nil,
		SubmittedAt:           interviewer.FeedbackSubmittedAt,
	}, nil
}

// SubmitInterviewFeedback records the interviewer's feedback, formatting the
// structured star ratings + free text into the existing Interviewer.Feedback
// field, matching rims-bodao's _format_feedback_text approach.
func (s *Service) SubmitInterviewFeedback(ctx context.Context, token string, req *InterviewFeedbackSubmitRequest) error {
	interviewer, err := s.repo.GetInterviewerByFeedbackToken(ctx, token)
	if err != nil {
		return fmt.Errorf("failed to get interviewer by token: %w", err)
	}
	if interviewer == nil {
		return ErrFeedbackLinkNotFound
	}
	if interviewer.FeedbackTokenExpiry == nil || interviewer.FeedbackTokenExpiry.Before(time.Now()) {
		return ErrFeedbackLinkExpired
	}
	if interviewer.FeedbackSubmittedAt != nil {
		return ErrFeedbackAlreadySubmitted
	}
	if req.OverallRecommendation != "" {
		if _, ok := validFeedbackRecommendations[req.OverallRecommendation]; !ok {
			return ErrFeedbackInvalidRecommendation
		}
	}

	formatted := formatInterviewFeedback(req)
	if err := s.repo.SubmitInterviewerFeedback(ctx, interviewer.ID, formatted, req.TechnicalRating); err != nil {
		return fmt.Errorf("failed to submit feedback: %w", err)
	}

	interview, _ := s.repo.GetInterviewByID(ctx, interviewer.InterviewID)
	if interview != nil {
		if app, _ := s.repo.GetApplicationByID(ctx, interview.ApplicationID); app != nil {
			note := fmt.Sprintf("第 %d 轮 · 已通过反馈链接提交评价", interview.Round)
			if req.OverallRecommendation != "" {
				note += fmt.Sprintf("（建议：%s）", req.OverallRecommendation)
			}
			_ = s.repo.CreateTrackLog(ctx, &CandidateTrackLog{
				CandidateID: app.CandidateID,
				Action:      "interviewer_feedback_submitted",
				Note:        &note,
				CreatedAt:   time.Now(),
			})
		}
	}

	return nil
}

// formatInterviewFeedback renders structured star ratings + free text into a
// single readable string, matching rims-bodao's _format_feedback_text.
func formatInterviewFeedback(req *InterviewFeedbackSubmitRequest) string {
	stars := func(n int) string {
		s := ""
		for i := 0; i < 5; i++ {
			if i < n {
				s += "★"
			} else {
				s += "☆"
			}
		}
		return s
	}

	var lines []string
	var ratings []string
	if req.TechnicalRating != nil {
		ratings = append(ratings, fmt.Sprintf("技术 %s", stars(*req.TechnicalRating)))
	}
	if req.CommunicationRating != nil {
		ratings = append(ratings, fmt.Sprintf("沟通 %s", stars(*req.CommunicationRating)))
	}
	if req.LearningRating != nil {
		ratings = append(ratings, fmt.Sprintf("学习 %s", stars(*req.LearningRating)))
	}
	if len(ratings) > 0 {
		line := "【评分】"
		for i, r := range ratings {
			if i > 0 {
				line += " | "
			}
			line += r
		}
		lines = append(lines, line)
	}
	if req.OverallRecommendation != "" {
		lines = append(lines, fmt.Sprintf("【总体建议】%s", req.OverallRecommendation))
	}
	lines = append(lines, "【详细评语】", req.TechnicalFeedback)

	result := ""
	for i, l := range lines {
		if i > 0 {
			result += "\n"
		}
		result += l
	}
	return result
}

func randomFeedbackToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Repository methods for interviewer feedback links.

func (r *Repository) GetInterviewerByID(ctx context.Context, id int) (*Interviewer, error) {
	query := `
		SELECT id, interview_id, employee_id, is_primary, feedback, rating, created_at,
			feedback_token, feedback_token_expiry, feedback_submitted_at
		FROM interviewers WHERE id = $1
	`
	i := &Interviewer{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&i.ID, &i.InterviewID, &i.EmployeeID, &i.IsPrimary, &i.Feedback, &i.Rating, &i.CreatedAt,
		&i.FeedbackToken, &i.FeedbackTokenExpiry, &i.FeedbackSubmittedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get interviewer: %w", err)
	}
	return i, nil
}

func (r *Repository) GetInterviewerByFeedbackToken(ctx context.Context, token string) (*Interviewer, error) {
	query := `
		SELECT id, interview_id, employee_id, is_primary, feedback, rating, created_at,
			feedback_token, feedback_token_expiry, feedback_submitted_at
		FROM interviewers WHERE feedback_token = $1
	`
	i := &Interviewer{}
	err := r.pool.QueryRow(ctx, query, token).Scan(
		&i.ID, &i.InterviewID, &i.EmployeeID, &i.IsPrimary, &i.Feedback, &i.Rating, &i.CreatedAt,
		&i.FeedbackToken, &i.FeedbackTokenExpiry, &i.FeedbackSubmittedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get interviewer by token: %w", err)
	}
	return i, nil
}

func (r *Repository) SetInterviewerFeedbackToken(ctx context.Context, interviewerID int, token string, expiry time.Time) error {
	query := `
		UPDATE interviewers SET feedback_token = $2, feedback_token_expiry = $3, feedback_submitted_at = NULL
		WHERE id = $1
	`
	result, err := r.pool.Exec(ctx, query, interviewerID, token, expiry)
	if err != nil {
		return fmt.Errorf("failed to set feedback token: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("interviewer not found")
	}
	return nil
}

func (r *Repository) SubmitInterviewerFeedback(ctx context.Context, interviewerID int, feedback string, rating *int) error {
	query := `
		UPDATE interviewers SET feedback = $2, rating = $3, feedback_submitted_at = $4
		WHERE id = $1
	`
	result, err := r.pool.Exec(ctx, query, interviewerID, feedback, rating, time.Now())
	if err != nil {
		return fmt.Errorf("failed to submit interviewer feedback: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("interviewer not found")
	}
	return nil
}
