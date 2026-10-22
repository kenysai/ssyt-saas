package recruit

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"
)

const (
	minFeedbackText = 10
	maxFeedbackText = 4000
)

// findFeedbackTarget finds the interview of a feedback link: no such link (a token of the wrong shape included)
// is ErrFeedbackLinkInvalid. Expiry is not looked at.
func (s *Service) findFeedbackTarget(ctx context.Context, token string) (*feedbackTarget, error) {
	if !feedbackTokenFormat.MatchString(token) {
		return nil, ErrFeedbackLinkInvalid
	}
	return s.repo.FindFeedbackTarget(ctx, token)
}

// openFeedbackTarget finds the interview of a feedback link and checks it can still be used: no such link (a token
// of the wrong shape included) is ErrFeedbackLinkInvalid, an expired one ErrFeedbackLinkExpired. A link that was
// answered is returned as it is: the caller decides.
func (s *Service) openFeedbackTarget(ctx context.Context, token string) (*feedbackTarget, error) {
	t, err := s.findFeedbackTarget(ctx, token)
	if err != nil {
		return nil, err
	}
	if t.Expiry.Before(time.Now()) {
		return nil, ErrFeedbackLinkExpired
	}
	return t, nil
}

// ViewFeedback is the page behind a feedback link: the candidate's background for the interviewer, or, for a link
// that was answered, only that it was. The public link has no user and so no recruitment scope: the token is the
// authorisation, which is why it says AllAccess (without it the owner guard finds no candidate at all).
func (s *Service) ViewFeedback(ctx context.Context, token string) (any, error) {
	ctx = datascope.AllAccess(ctx)
	t, err := s.findFeedbackTarget(ctx, token)
	if err != nil {
		return nil, err
	}
	// an answered link says so even after it expired: the interviewer did what was asked
	if t.SubmittedAt != nil {
		return &FeedbackSubmittedView{AlreadySubmitted: true, SubmittedAt: *t.SubmittedAt}, nil
	}
	if t.Expiry.Before(time.Now()) {
		return nil, ErrFeedbackLinkExpired
	}
	return &FeedbackView{
		CandidateName: t.CandidateName, JobTitle: t.JobTitle, ProjectTeamName: t.TeamName, RoundNumber: t.Round,
		AppointmentTime: t.At, BaseCity: t.BaseCity, YearsOfExperience: t.Years,
		Education: t.Education, WorkExperience: t.Work, ProjectExperience: t.Projects,
		AIEvaluation: aiEvaluation(t.AIParsed), InterviewQuestions: feedbackQuestions(t.Questions),
	}, nil
}

// aiEvaluation picks the conclusions out of the candidate's AI evaluation (top-level keys of ai_parsed_info);
// nil when there is none. Everything else in it (risk warnings, the parsed contact details, ...) stays inside.
func aiEvaluation(raw json.RawMessage) *FeedbackAIEvaluation {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	pick := func(key, empty string) (json.RawMessage, bool) {
		v, ok := m[key]
		if !ok || string(v) == "null" {
			return json.RawMessage(empty), false
		}
		return v, true
	}
	var found [4]bool
	ev := &FeedbackAIEvaluation{}
	ev.TotalScore, found[0] = pick("total_score", "null")
	ev.Dimensions, found[1] = pick("dimensions", "{}")
	ev.CoreAdvantages, found[2] = pick("core_advantages", "[]")
	ev.InterviewSuggestions, found[3] = pick("interview_suggestions", `""`)
	if !found[0] && !found[1] && !found[2] && !found[3] {
		return nil
	}
	return ev
}

// feedbackQuestions reads the suggested questions of the candidate (question and source only).
func feedbackQuestions(raw json.RawMessage) []FeedbackQuestion {
	out := []FeedbackQuestion{}
	var list []FeedbackQuestion
	if json.Unmarshal(raw, &list) != nil {
		return out
	}
	for _, q := range list {
		if strings.TrimSpace(q.Question) != "" {
			out = append(out, q)
		}
	}
	return out
}

// cleanFeedback validates what the interviewer sent.
func cleanFeedback(req *SubmitFeedbackRequest) (FeedbackInput, error) {
	in := FeedbackInput{
		TechnicalRating: req.TechnicalRating, CommunicationRating: req.CommunicationRating, LearningRating: req.LearningRating,
		OverallRecommendation: req.OverallRecommendation, TechnicalFeedback: strings.TrimSpace(req.TechnicalFeedback),
	}
	if r := in.TechnicalRating; r != nil && (*r < 1 || *r > 5) {
		return in, invalid("technical_rating", "技术能力评分需要在 1 到 5 之间")
	}
	if r := in.CommunicationRating; r != nil && (*r < 1 || *r > 5) {
		return in, invalid("communication_rating", "沟通能力评分需要在 1 到 5 之间")
	}
	if r := in.LearningRating; r != nil && (*r < 1 || *r > 5) {
		return in, invalid("learning_rating", "学习能力评分需要在 1 到 5 之间")
	}
	switch in.OverallRecommendation {
	case "", "通过", "未通过", "待定":
	default:
		return in, invalid("overall_recommendation", "总体建议取值不正确")
	}
	if err := noNUL("technical_feedback", in.TechnicalFeedback); err != nil {
		return in, err
	}
	n := utf8.RuneCountInString(in.TechnicalFeedback)
	if n < minFeedbackText {
		return in, ErrFeedbackTooShort
	}
	if n > maxFeedbackText {
		return in, tooLong("technical_feedback", maxFeedbackText, "详细评语不能超过 4000 个字符")
	}
	return in, nil
}

// SubmitFeedback stores the interviewer's feedback and records it in the candidate's timeline (no operator: it
// came through a public link). The checks run in this order: the link exists (404), is not expired (410), was not
// answered (409), then the input (400). The text replaces whatever the HR had written in the interview (rims
// does so); the interview result and the candidate's status are not touched. It returns the interview's id for
// the audit log.
func (s *Service) SubmitFeedback(ctx context.Context, token string, req *SubmitFeedbackRequest) (int, error) {
	ctx = datascope.AllAccess(ctx) // see ViewFeedback
	t, err := s.openFeedbackTarget(ctx, token)
	if err != nil {
		return 0, err
	}
	if t.SubmittedAt != nil {
		return 0, ErrFeedbackAlreadyDone
	}
	in, err := cleanFeedback(req)
	if err != nil {
		return 0, err
	}
	var stored *submittedFeedback
	err = s.repo.InTx(ctx, func(tx pgx.Tx) error {
		res, ok, err := s.repo.StoreFeedback(ctx, tx, token, feedbackText(in))
		if err != nil || !ok {
			return err
		}
		stored = res
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: res.CandidateID, Type: EventInterviewerFeedback,
			Content: feedbackSubmittedContent(res.Round, res.InterviewerName, in.OverallRecommendation),
		})
	})
	if err != nil {
		return 0, err
	}
	if stored == nil {
		// nothing was written: somebody answered first, or the link expired or was replaced a moment ago
		if _, err := s.openFeedbackTarget(ctx, token); err != nil {
			return 0, err
		}
		return 0, ErrFeedbackAlreadyDone
	}
	return stored.InterviewID, nil
}
