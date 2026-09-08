package recruitment

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
)

// ResumeAnalysisPayload is the persisted side of an AI resume analysis,
// carried between the "analyze" (preview) and "commit" (import) steps so the
// AI is only called once per candidate. On composite it is unmarshaled and
// written to the Candidate's AI columns by UpdateCandidateAIAnalysis.
type ResumeAnalysisPayload struct {
	AIParsedInfo      string `json:"ai_parsed_info"`
	AIMatchScore      int    `json:"ai_match_score"`
	WorkExperience    string `json:"work_experience"`
	AIEducation       string `json:"ai_education"`
	ProjectExperience string `json:"project_experience"`
}

// Score re-derives the *ResumeScore that produced this payload, so the confirm
// step can surface the score in its response without re-running the AI.
func (p *ResumeAnalysisPayload) Score() *ResumeScore {
	var score ResumeScore
	if err := json.Unmarshal([]byte(p.AIParsedInfo), &score); err != nil {
		return nil
	}
	return &score
}

// AnalyzeResumeRequest carries a single resume file to be analyzed without
// persisting anything. It is the "preview" half of the two-step
// analyze→confirm flow: the caller inspects the extracted fields and AI score,
// edits them, then commits via UploadAndCreateCandidate.
type AnalyzeResumeRequest struct {
	Filename string
	Content  []byte
	JobID    int // optional; used only to pick a JD for AI scoring
}

// AnalyzeResumeResult is the non-persisting analysis payload. Score and
// Analysis are nil when the resume is a duplicate (there is nothing to score
// for a candidate that already exists).
type AnalyzeResumeResult struct {
	Basics            *ResumeBasics
	Sections          *resumeSections
	Score             *ResumeScore
	Analysis          *ResumeAnalysisPayload
	Duplicate         bool
	ExistingCandidate *Candidate // populated only when Duplicate is true
}

// AnalyzeResume extracts text, parses basics + sections, and runs AI scoring
// against a resume file WITHOUT creating a candidate or saving anything to
// storage. The result is returned to the frontend for human review, and the
// caller echoes back the analysis via UploadAndCreateCandidate on confirm.
func (s *Service) AnalyzeResume(ctx context.Context, req *AnalyzeResumeRequest) (*AnalyzeResumeResult, error) {
	ext := filepath.Ext(req.Filename)
	text, err := resumetext.Extract(ext, req.Content)
	if err != nil {
		return nil, fmt.Errorf("failed to extract resume text: %w", err)
	}
	if len(strings.TrimSpace(text)) < 40 {
		return nil, ErrResumeTooShort
	}

	basics := ExtractResumeBasics(text)
	if basics.Name == "" {
		basics.Name = NameFromFilename(strings.TrimSuffix(req.Filename, ext))
	}

	result := &AnalyzeResumeResult{Basics: &basics}

	if basics.Phone != "" {
		existing, err := s.repo.GetCandidateByPhone(ctx, basics.Phone)
		if err != nil {
			return nil, fmt.Errorf("failed to check duplicate: %w", err)
		}
		if existing != nil {
			result.Duplicate = true
			result.ExistingCandidate = existing
			return result, nil
		}
	}

	sections := extractResumeSections(text)
	result.Sections = &sections

	var jdText, jobTitle string
	if req.JobID > 0 {
		job, err := s.repo.GetJobByID(ctx, req.JobID)
		if err != nil {
			return nil, fmt.Errorf("failed to get job: %w", err)
		}
		if job != nil {
			jobTitle = job.Title
			var jdParts []string
			if job.Responsibilities != nil {
				jdParts = append(jdParts, *job.Responsibilities)
			}
			if job.Requirements != nil {
				jdParts = append(jdParts, *job.Requirements)
			}
			jdText = strings.Join(jdParts, "\n")
		}
	}

	result.Score = s.scoreResume(ctx, text, jdText, jobTitle)

	// Fill regex gaps from the AI score so the preview surfaces fields the
	// regex missed (name/phone/email). The user sees and can confirm them, and
	// they're validated against the same rules the regex path uses.
	applyScoreFallback(&basics, result.Score)

	analysis, err := buildResumeAnalysisPayload(result.Score, result.Sections)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal resume analysis: %w", err)
	}
	result.Analysis = analysis

	return result, nil
}

// buildResumeAnalysisPayload marshals a score + extracted sections into the
// exact JSON strings analyzeCandidateResumeText would have persisted, so the
// commit step can write them verbatim.
func buildResumeAnalysisPayload(score *ResumeScore, sections *resumeSections) (*ResumeAnalysisPayload, error) {
	scoreJSON, err := json.Marshal(score)
	if err != nil {
		return nil, err
	}

	payload := &ResumeAnalysisPayload{
		AIParsedInfo: string(scoreJSON),
		AIMatchScore: score.TotalScore,
	}
	if sections != nil {
		if len(sections.WorkExp) > 0 {
			if b, err := json.Marshal(sections.WorkExp); err == nil {
				payload.WorkExperience = string(b)
			}
		}
		if sections.Education != nil {
			if b, err := json.Marshal(sections.Education); err == nil {
				payload.AIEducation = string(b)
			}
		}
		if len(sections.Projects) > 0 {
			if b, err := json.Marshal(sections.Projects); err == nil {
				payload.ProjectExperience = string(b)
			}
		}
	}
	return payload, nil
}
