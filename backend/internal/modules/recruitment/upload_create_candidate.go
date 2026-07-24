package recruitment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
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
// multi-file async flow, both built on the same ExtractResumeBasics /
// resumetext.Extract / createDedupedCandidate primitives.
type UploadCreateCandidateRequest struct {
	Filename string
	Content  []byte
	Source   string // referral, website, recruiter, linkedin, other
	JobID    int    // optional; 0 means no application is linked yet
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
func (s *Service) UploadAndCreateCandidate(ctx context.Context, req *UploadCreateCandidateRequest) (*UploadCreateCandidateResult, error) {
	if req.Source == "" {
		return nil, errors.New("source is required")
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
	if basics.Phone == "" {
		return nil, ErrResumeNoPhone
	}
	if basics.Name == "" {
		basics.Name = strings.TrimSuffix(req.Filename, ext)
	}

	existing, err := s.repo.GetCandidateByPhone(ctx, basics.Phone)
	if err != nil {
		return nil, fmt.Errorf("failed to check duplicate: %w", err)
	}
	if existing != nil {
		return &UploadCreateCandidateResult{Duplicate: true, ExistingCandidate: existing}, nil
	}

	candidate := &Candidate{
		Name:   basics.Name,
		Phone:  basics.Phone,
		Source: req.Source,
		Status: CandidateStatusResumeUploaded,
	}
	if basics.Email != "" {
		candidate.Email = &basics.Email
	}
	if basics.YearsOfExperience > 0 {
		candidate.Experience = &basics.YearsOfExperience
	}

	if err := s.repo.CreateCandidate(ctx, candidate); err != nil {
		return nil, fmt.Errorf("failed to create candidate: %w", err)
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

	score, err := s.analyzeCandidateResumeText(ctx, candidate.ID, text, req.JobID)
	if err != nil {
		// Candidate + attachment are already saved; scoring failure is
		// surfaced via analysis_status=failed (set inside
		// analyzeCandidateResumeText), not by failing this whole request.
		return &UploadCreateCandidateResult{Candidate: candidate}, nil
	}

	return &UploadCreateCandidateResult{Candidate: candidate, Score: score}, nil
}
