package recruit

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"go.uber.org/zap"
)

// errExamTruncated: the model's reply was cut off by the token limit. A paper or a grading that is half there is
// not stored: scores made from half of the questions would be invented.
var errExamTruncated = errors.New("the model's reply was cut off by the token limit")

// LLMExamGrader grades the short answers and the code questions with the generation model, as rims did: one call
// with the questions, the scoring points and the answers, one JSON reply. The choice questions are not sent (the
// code grades them) and nothing of the reply decides a total or a recommendation: the model's own total and
// recommendation are kept only for comparison.
type LLMExamGrader struct {
	Client aiClient
	Log    *zap.Logger
}

const (
	examMaxCommentRunes = 600
	examMaxOverallRunes = 2000
	examMaxListItems    = 8
	examMaxListRunes    = 300
)

// Grade asks the model. The reply must score every question that was sent; a reply that does not is a failed
// grading (ErrAIEmpty), never a grading with the gaps filled in.
func (g *LLMExamGrader) Grade(ctx context.Context, in ExamGradeInput, prog ExamGradeProgress) (*ExamGrading, error) {
	if !g.Client.Configured() {
		return nil, aiclient.ErrNotConfigured
	}
	cfg := in.Config.Grade
	if prog.Calling != nil {
		prog.Calling(modelName(cfg.Model, in.EnvModel))
	}
	user := buildExamGradeUserPrompt(in.Paper, in.Answers, in.JD, in.JobTitle, in.Objective)
	content, truncated, err := examComplete(ctx, g.Client, "exam_grade", callOpts(cfg.Model, cfg.Temperature, cfg.MaxTokens), cfg.Prompt, user, prog.Delta)
	if err != nil {
		return nil, err
	}
	if prog.Parsing != nil {
		prog.Parsing(utf8.RuneCountInString(content))
	}
	if truncated {
		return nil, errExamTruncated
	}
	data, _ := RepairJSON(content)
	grading, ok := parseExamGrading(data, in.Paper)
	if !ok {
		g.Log.Warn("exam grading reply does not cover the questions", zap.Int("reply_chars", utf8.RuneCountInString(content)))
		return nil, ErrAIEmpty
	}
	grading.Model = modelName(cfg.Model, in.EnvModel)
	return grading, nil
}

// examComplete makes one JSON-mode call, streaming when the caller wants the deltas. truncated says that the token
// limit cut the reply (or that the stream broke off), which a caller that needs a whole answer treats as a failure.
func examComplete(ctx context.Context, c aiClient, tag string, opts aiclient.CallOptions, system, user string, delta func(string, int)) (content string, truncated bool, err error) {
	if delta == nil {
		res, err := c.Complete(ctx, tag, opts, system, user)
		return res.Content, res.Truncated(), err
	}
	total := 0
	res, err := c.CompleteStream(ctx, tag, opts, system, user, func(chunk string) {
		total += utf8.RuneCountInString(chunk)
		delta(chunk, total)
	})
	if errors.Is(err, aiclient.ErrIncompleteStream) && res.Content != "" {
		return res.Content, true, nil
	}
	return res.Content, res.Truncated(), err
}

// parseExamGrading reads the model's reply. ok is false when a short-answer or code question of the paper has no
// score in it.
func parseExamGrading(data map[string]any, p ExamPaper) (*ExamGrading, bool) {
	g := &ExamGrading{Questions: map[int]ExamQuestionScore{}, Grader: graderLLM}
	byID := map[int]map[string]any{}
	if list, _ := data["per_question"].([]any); list != nil {
		for _, e := range list {
			if m, ok := e.(map[string]any); ok {
				if _, has := m["got"]; has {
					byID[anyInt(m["id"])] = m
				}
			}
		}
	}
	for _, q := range p.Questions {
		if q.IsChoice() {
			continue
		}
		m, ok := byID[q.ID]
		if !ok {
			return nil, false
		}
		g.Questions[q.ID] = ExamQuestionScore{
			Got:     min(max(anyInt(m["got"]), 0), q.Score),
			Comment: cut(anyString(m["comment"]), examMaxCommentRunes),
		}
	}
	g.Overall = cut(anyString(data["overall_comment"]), examMaxOverallRunes)
	g.Strengths = textList(data["strengths"], examMaxListItems, examMaxListRunes)
	g.Weaknesses = textList(data["weaknesses"], examMaxListItems, examMaxListRunes)
	g.Followups = textList(data["interview_followups"], examMaxListItems, examMaxListRunes)
	switch rec := strings.TrimSpace(anyString(data["recommendation"])); rec {
	case RecHire, RecCaution, RecReject:
		g.ModelRecommendation = rec
	}
	if v, has := data["total_score"]; has {
		t := anyInt(v)
		g.ModelTotal = &t
	}
	return g, true
}

// The graders' names (written_exams.grader).
const (
	graderLLM      = "llm"
	graderTypeSafe = "typesafe"
	graderManual   = "manual"
	graderCode     = "code"
)
