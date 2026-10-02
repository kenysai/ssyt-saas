package recruitment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
)

// ErrResumeTooShort mirrors rims-bodao's "image-only PDF, likely no
// extractable text" guard used in both its single-upload and batch-upload
// flows (batch_import.go's processBatchFile has the same 40-char threshold).
var ErrResumeTooShort = errors.New("extracted resume text is too short, file may be an image-only PDF")

// ErrResumeNoPhone is returned when ExtractResumeBasics can't find a phone
// number in the resume text, since phone is the required dedup key for
// candidates in this schema.
var ErrResumeNoPhone = errors.New("could not detect a phone number in the resume, please enter candidate details manually")

// UploadCreateCandidateRequest is the single-file "upload a resume, create a
// candidate" request - the synchronous counterpart to StartBatchImport's
// multi-file async flow. It is also the "confirm" half of the two-step
// analyze→confirm flow: when Overrides is populated the server uses the
// human-edited values instead of the regex-derived basics, and when Analysis
// is non-nil the persisted AI analysis is written verbatim instead of
// re-running the AI.
type UploadCreateCandidateRequest struct {
	Filename string
	Content  []byte
	Source   string // referral, website, recruiter, linkedin, other
	JobID    int    // optional; 0 means no application is linked yet

	// Overrides are optional human-edited field values from the review step,
	// replacing the regex-derived ExtractResumeBasics values. Empty string
	// means "use the extracted value / leave blank", matching the manual
	// form semantics (candidate.EditableFieldsRequest).
	Overrides *CandidateOverrides

	// Analysis is the persisted AI analysis computed by AnalyzeResume. When
	// set, the candidate's AI columns are written from it directly and the
	// AI is NOT re-called.
	Analysis *ResumeAnalysisPayload
}

// CandidateOverrides carries the user-editable candidate fields during the
// review step of an upload-create. Empty string fields are treated as "not
// provided" and fall back to the resolver logic.
type CandidateOverrides struct {
	Name           string
	Email          string
	Phone          string
	CurrentCompany string
	CurrentTitle   string
	Experience     string
	ExpectedSalary string
	Notes          string
}

// UploadCreateCandidateResult reports what happened for a single-file
// upload-create call - the candidate (nil if a duplicate was detected
// instead), whether it was a duplicate, and the AI score if scoring ran.
type UploadCreateCandidateResult struct {
	Candidate         *Candidate
	Duplicate         bool
	ExistingCandidate *Candidate // populated when Duplicate is true
	Score             *ResumeScore
}

// UploadAndCreateCandidate extracts text from a single resume file, parses
// contact basics, dedupes by phone, creates the candidate + resume
// attachment + (optional) job application, then runs AI scoring - all
// synchronously in one request/response cycle (no SSE), matching
// rims-bodao's "upload one resume and get a candidate back" UX without
// its background-thread analysis step.
//
// It doubles as the "confirm" half of the two-step analyze→confirm flow:
// when req.Analysis is non-nil the AI result computed by AnalyzeResume is
// persisted verbatim instead of re-running the model (one AI call total),
// and req.Overrides carries the human-edited field values from the review
// step, taking precedence over the regex-derived basics.
func (s *Service) UploadAndCreateCandidate(ctx context.Context, req *UploadCreateCandidateRequest) (*UploadCreateCandidateResult, error) {
	if req.Source == "" {
		return nil, invalidInput("source is required")
	}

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

	// Resolve the phone to check for duplicates. If the human edited it
	// during the review step, that value wins over the regex-extracted one.
	phone := basics.Phone
	if req.Overrides != nil && req.Overrides.Phone != "" {
		phone = req.Overrides.Phone
	}
	if phone == "" {
		return nil, ErrResumeNoPhone
	}

	existing, err := s.repo.GetCandidateByPhone(ctx, phone)
	if err != nil {
		return nil, fmt.Errorf("failed to check duplicate: %w", err)
	}
	if existing != nil {
		return &UploadCreateCandidateResult{Duplicate: true, ExistingCandidate: existing}, nil
	}

	candidate := &Candidate{
		Name:   basics.Name,
		Phone:  phone,
		Source: req.Source,
		Status: CandidateStatusResumeUploaded,
	}
	if basics.Email != "" {
		candidate.Email = &basics.Email
	}
	if basics.YearsOfExperience > 0 {
		candidate.Experience = &basics.YearsOfExperience
	}
	if req.Overrides != nil {
		applyCandidateOverrides(candidate, req.Overrides)
	}

	if err := s.repo.CreateCandidate(ctx, candidate); err != nil {
		return nil, fmt.Errorf("failed to create candidate: %w", err)
	}

	if req.Analysis != nil {
		_ = s.repo.UpdateCandidateAIAnalysis(ctx, candidate.ID, analysisCandidate(candidate, req.Analysis))
	}

	storageKey, size, err := s.storage.Save(fmt.Sprintf("candidates/%d", candidate.ID), ext, bytes.NewReader(req.Content))
	if err != nil {
		// The candidate record is already saved; a storage failure shouldn't
		// undo that, just skip the attachment + AI scoring that depend on it.
		return &UploadCreateCandidateResult{Candidate: candidate}, nil
	}
	fileSize := int(size)
	att := &CandidateAttachment{
		CandidateID: candidate.ID,
		Name:        req.Filename,
		FileType:    strPtr("resume"),
		StorageKey:  &storageKey,
		FileSize:    &fileSize,
	}
	if err := s.repo.CreateCandidateAttachment(ctx, att); err == nil {
		fileURL := fmt.Sprintf("/api/candidates/%d/attachments/%d/content", candidate.ID, att.ID)
		_ = s.repo.attachFileURL(ctx, att.ID, fileURL)
	}

	if req.JobID > 0 {
		if job, _ := s.repo.GetJobByID(ctx, req.JobID); job != nil {
			_ = s.repo.CreateApplication(ctx, &Application{
				CandidateID: candidate.ID,
				JobID:       req.JobID,
				Status:      CandidateStatusResumeUploaded,
			})
		}
	}

	if req.Analysis != nil {
		// AI already ran during the analyze step; persist its result without
		// re-calling the model.
		return &UploadCreateCandidateResult{Candidate: candidate, Score: req.Analysis.Score()}, nil
	}

	score, err := s.analyzeCandidateResumeText(ctx, candidate.ID, text, req.JobID)
	if err != nil {
		// Candidate + attachment are already saved; scoring failure is
		// surfaced via analysis_status=failed (set inside
		// analyzeCandidateResumeText), not by failing this whole request.
		return &UploadCreateCandidateResult{Candidate: candidate}, nil
	}

	return &UploadCreateCandidateResult{Candidate: candidate, Score: score}, nil
}

// applyCandidateOverrides copies non-empty human-edited fields onto the
// candidate, taking precedence over the regex-derived basics. Empty strings
// leave the extracted value in place.
func applyCandidateOverrides(candidate *Candidate, o *CandidateOverrides) {
	if o.Name != "" {
		candidate.Name = o.Name
	}
	if o.Phone != "" {
		candidate.Phone = o.Phone
	}
	if o.Email != "" {
		candidate.Email = &o.Email
	}
	if o.CurrentCompany != "" {
		candidate.CurrentCompany = &o.CurrentCompany
	}
	if o.CurrentTitle != "" {
		candidate.CurrentTitle = &o.CurrentTitle
	}
	if v, err := strconv.Atoi(o.Experience); err == nil && v > 0 {
		candidate.Experience = &v
	}
	if v, err := strconv.ParseFloat(o.ExpectedSalary, 64); err == nil && v > 0 {
		candidate.ExpectedSalary = &v
	}
	if o.Notes != "" {
		candidate.Notes = &o.Notes
	}
}

// analysisCandidate applies a pre-computed ResumeAnalysisPayload to a
// candidate so UpdateCandidateAIAnalysis can persist it verbatim.
func analysisCandidate(candidate *Candidate, a *ResumeAnalysisPayload) *Candidate {
	candidate.AIParsedInfo = strPtr(a.AIParsedInfo)
	candidate.AIMatchScore = &a.AIMatchScore
	candidate.AnalysisStatus = "done"
	if a.WorkExperience != "" {
		candidate.WorkExperience = strPtr(a.WorkExperience)
	}
	if a.AIEducation != "" {
		candidate.AIEducation = strPtr(a.AIEducation)
	}
	if a.ProjectExperience != "" {
		candidate.ProjectExperience = strPtr(a.ProjectExperience)
	}
	// Fill in AI-extracted profile fields when the human didn't already
	// override them during the review step (applyCandidateOverrides runs
	// before this, so a non-nil value here means the human provided one).
	if score := a.Score(); score != nil {
		if candidate.CurrentCompany == nil && score.CurrentCompany != "" {
			candidate.CurrentCompany = &score.CurrentCompany
		}
		if candidate.CurrentTitle == nil && score.CurrentTitle != "" {
			candidate.CurrentTitle = &score.CurrentTitle
		}
		if candidate.ExpectedSalary == nil && score.ExpectedSalary > 0 {
			candidate.ExpectedSalary = &score.ExpectedSalary
		}
		// Fill name/phone/email that regex + human overrides left empty, using
		// the AI score as a last resort. Each value is validated with the same
		// check the regex path uses, and a candidate value that already looks
		// real is never overwritten.
		if candidate.Name == "" {
			if n := strings.TrimSpace(score.Name); looksLikeName(n) {
				candidate.Name = n
			}
		}
		if !phoneRe.MatchString(candidate.Phone) {
			if p := normalizePhoneDigits(normalizeFullWidthDigits(score.Phone)); phoneRe.MatchString(p) {
				candidate.Phone = p
			}
		}
		if candidate.Email != nil && *candidate.Email == "" && emailRe.MatchString(score.Email) {
			e := strings.TrimSpace(score.Email)
			candidate.Email = &e
		}
	}
	return candidate
}
