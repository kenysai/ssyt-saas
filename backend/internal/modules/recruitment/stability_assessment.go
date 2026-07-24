package recruitment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
