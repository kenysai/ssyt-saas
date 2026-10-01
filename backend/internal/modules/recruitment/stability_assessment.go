package recruitment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

// StabilityQAItem is one question/answer pair in a candidate's stability
// (job-hopping risk) phone assessment.
type StabilityQAItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// SetJobStabilityTemplateRequest is the HR-facing request to configure a
// job's stability assessment question template.
type SetJobStabilityTemplateRequest struct {
	Questions []string `json:"questions"`
}

// SetCandidateStabilityQARequest is the HR-facing request to record phone
// assessment answers for a candidate, keyed against their applied job's template.
type SetCandidateStabilityQARequest struct {
	Answers []StabilityQAItem `json:"answers"`
}

// SetJobStabilityTemplate configures the phone-assessment question template
// for a job. Blank questions are dropped (mirrors rims-bodao's ProjectTeam
// update behavior of stripping blank/whitespace-only template entries).
func (s *Service) SetJobStabilityTemplate(ctx context.Context, jobID int, req *SetJobStabilityTemplateRequest) (*Job, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}
	if job == nil {
		return nil, errors.New("job not found")
	}

	questions := make([]string, 0, len(req.Questions))
	for _, q := range req.Questions {
		if q != "" {
			questions = append(questions, q)
		}
	}

	data, err := json.Marshal(questions)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal stability template: %w", err)
	}
	templateStr := string(data)

	if err := s.repo.UpdateJobStabilityTemplate(ctx, jobID, templateStr); err != nil {
		return nil, fmt.Errorf("failed to update job stability template: %w", err)
	}

	job.StabilityTemplate = &templateStr
	return job, nil
}

// SetCandidateStabilityQA records the HR's phone assessment answers for a
// candidate. It does not require the answers to cover every question in the
// job template - HR fills these in incrementally over one or more calls.
func (s *Service) SetCandidateStabilityQA(ctx context.Context, candidateID int, req *SetCandidateStabilityQARequest) (*Candidate, error) {
	candidate, err := s.repo.GetCandidateByID(ctx, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, errors.New("candidate not found")
	}

	data, err := json.Marshal(req.Answers)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal stability qa: %w", err)
	}
	qaStr := string(data)

	if err := s.repo.UpdateCandidateStabilityQA(ctx, candidateID, qaStr); err != nil {
		return nil, fmt.Errorf("failed to update candidate stability qa: %w", err)
	}

	candidate.StabilityQA = &qaStr
	return candidate, nil
}

// stabilityRiskLevels are the ordered (ascending risk) TypeSafe Score
// criteria used to judge a candidate's job-hopping risk from their
// stability_qa phone-assessment answers. Each level describes a concrete
// pattern of answers rather than an abstract label, per TypeSafe guidance
// that Score levels must stand on their own.
var stabilityRiskLevels = []string{
	"候选人对过往及当前任职表达出强烈的长期承诺，离职原因清晰合理（如公司战略调整、通勤过远等客观因素），对未来求职的规划聚焦长期发展，答案中几乎看不到跳槽风险迹象。",
	"候选人整体较为稳定，任职时长基本合理、离职原因可以理解，但个别回答略显模糊或对未来规划描述不够具体，跳槽风险较低。",
	"候选人回答中出现一定预警信号，例如频繁更换工作、离职原因含糊其辞或偏情绪化、对新岗位的期望与实际情况存在明显落差，跳槽风险中等偏高。",
	"候选人任职经历显示明显的短期化倾向（多次任职不足一年）、离职原因反复归咎于外部或他人、对长期规划回避或自相矛盾，跳槽风险高。",
}

// StabilityRiskAssessment is the result of Service.AssessCandidateStability.
type StabilityRiskAssessment struct {
	Score      float64   `json:"score"`
	Confidence float64   `json:"confidence"`
	Label      string    `json:"label"`
	AssessedAt time.Time `json:"assessed_at"`
}

// AssessCandidateStability runs a TypeSafe Score judgment over the
// candidate's recorded stability (job-hopping risk) phone-assessment Q&A and
// persists the result. It is a manual, on-demand action (mirrors
// AnalyzeCandidateResume) triggered after HR has filled in the Q&A via
// SetCandidateStabilityQA, not run automatically on save.
func (s *Service) AssessCandidateStability(ctx context.Context, candidateID int) (*StabilityRiskAssessment, error) {
	if s.ts == nil || !s.ts.Configured() {
		return nil, errors.New("typesafe client not configured")
	}

	candidate, err := s.repo.GetCandidateByID(ctx, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, errors.New("candidate not found")
	}
	if candidate.StabilityQA == nil || *candidate.StabilityQA == "" {
		return nil, errors.New("candidate has no stability assessment answers")
	}

	var qa []StabilityQAItem
	if err := json.Unmarshal([]byte(*candidate.StabilityQA), &qa); err != nil {
		return nil, fmt.Errorf("failed to parse stability qa: %w", err)
	}
	if len(qa) == 0 {
		return nil, errors.New("candidate has no stability assessment answers")
	}

	state := map[string]any{"qa": qa}
	result, err := s.ts.Score(ctx, "stability_risk", state,
		"根据 `qa` 中记录的 HR 电话稳定性评估问答，判断候选人的跳槽（离职）风险处于以下哪个等级。",
		stabilityRiskLevels,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to assess candidate stability: %w", err)
	}

	label := stabilityRiskLevels[nearestLevelIndex(result.Score, len(stabilityRiskLevels))]
	assessedAt := time.Now()

	if err := s.repo.UpdateCandidateStabilityRiskAssessment(ctx, candidateID, result.Score, result.Confidence, label, assessedAt); err != nil {
		return nil, fmt.Errorf("failed to save stability risk assessment: %w", err)
	}

	return &StabilityRiskAssessment{Score: result.Score, Confidence: result.Confidence, Label: label, AssessedAt: assessedAt}, nil
}

// nearestLevelIndex clamps and rounds a Score's continuous position to the
// nearest valid criteria index.
func nearestLevelIndex(score float64, numLevels int) int {
	idx := int(math.Round(score))
	if idx < 0 {
		return 0
	}
	if idx > numLevels-1 {
		return numLevels - 1
	}
	return idx
}
