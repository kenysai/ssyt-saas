package recruitment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/infra/storage"
	"github.com/dgt-saas/backend/internal/infra/typesafe"
	"github.com/dgt-saas/backend/internal/pkg/batchprogress"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"go.uber.org/zap"
)

type Service struct {
	repo          *Repository
	storage       *storage.Storage
	ai            *aiclient.Client
	ts            *typesafe.Client
	batchProgress *batchprogress.Store
}

func NewService(repo *Repository, fileStorage *storage.Storage, ai *aiclient.Client, ts *typesafe.Client, batchProgress *batchprogress.Store) *Service {
	return &Service{repo: repo, storage: fileStorage, ai: ai, ts: ts, batchProgress: batchProgress}
}

// Job operations

func (s *Service) CreateJob(ctx context.Context, req *CreateJobRequest, createdBy int) (*Job, error) {
	if req.Title == "" {
		return nil, invalidInput("title is required")
	}
	if req.EmploymentType == "" {
		return nil, invalidInput("employment_type is required")
	}

	job := &Job{
		Title:          req.Title,
		EmploymentType: req.EmploymentType,
		Status:         JobStatusDraft,
		Headcount:      1,
	}

	// Only set CreatedBy if it's a valid employee ID
	if createdBy > 0 {
		job.CreatedBy = &createdBy
	}

	if req.Code != "" {
		job.Code = &req.Code
	}
	if req.DepartmentID > 0 {
		job.DepartmentID = &req.DepartmentID
	}
	if req.Location != "" {
		job.Location = &req.Location
	}
	if req.Headcount > 0 {
		job.Headcount = req.Headcount
	}
	if req.MinSalary > 0 {
		job.MinSalary = &req.MinSalary
	}
	if req.MaxSalary > 0 {
		job.MaxSalary = &req.MaxSalary
	}
	if req.Currency != "" {
		job.Currency = &req.Currency
	}
	if req.MinExperience > 0 {
		job.MinExperience = &req.MinExperience
	}
	if req.MaxExperience > 0 {
		job.MaxExperience = &req.MaxExperience
	}
	if req.MinEducation != "" {
		job.MinEducation = &req.MinEducation
	}
	if req.Responsibilities != "" {
		job.Responsibilities = &req.Responsibilities
	}
	if req.Requirements != "" {
		job.Requirements = &req.Requirements
	}
	if req.Benefits != "" {
		job.Benefits = &req.Benefits
	}

	err := s.repo.CreateJob(ctx, job)
	if err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}

	// Load department info
	if job.DepartmentID != nil {
	 dept, _ := s.repo.GetDepartmentInfo(ctx, *job.DepartmentID)
		job.Department = dept
	}

	return job, nil
}

func (s *Service) GetJob(ctx context.Context, id int) (*Job, error) {
	job, err := s.repo.GetJobByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}
	if job == nil {
		return nil, ErrJobNotFound
	}

	if job.DepartmentID != nil {
		dept, _ := s.repo.GetDepartmentInfo(ctx, *job.DepartmentID)
		job.Department = dept
	}

	return job, nil
}

func (s *Service) ListJobs(ctx context.Context, filter *JobFilter) (*JobListResponse, error) {
	jobs, total, err := s.repo.ListJobs(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}

	page, pageSize := pagination.Normalize(filter.Page, filter.PageSize)

	return &JobListResponse{
		Items:    jobs,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *Service) UpdateJob(ctx context.Context, id int, req *UpdateJobRequest) (*Job, error) {
	job, err := s.repo.GetJobByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}
	if job == nil {
		return nil, ErrJobNotFound
	}

	if req.Title != "" {
		job.Title = req.Title
	}
	if req.Code != "" {
		job.Code = &req.Code
	}
	if req.DepartmentID > 0 {
		job.DepartmentID = &req.DepartmentID
	}
	if req.Location != "" {
		job.Location = &req.Location
	}
	if req.Headcount > 0 {
		job.Headcount = req.Headcount
	}
	if req.MinSalary > 0 {
		job.MinSalary = &req.MinSalary
	}
	if req.MaxSalary > 0 {
		job.MaxSalary = &req.MaxSalary
	}
	if req.Currency != "" {
		job.Currency = &req.Currency
	}
	if req.MinExperience > 0 {
		job.MinExperience = &req.MinExperience
	}
	if req.MaxExperience > 0 {
		job.MaxExperience = &req.MaxExperience
	}
	if req.MinEducation != "" {
		job.MinEducation = &req.MinEducation
	}
	if req.Responsibilities != "" {
		job.Responsibilities = &req.Responsibilities
	}
	if req.Requirements != "" {
		job.Requirements = &req.Requirements
	}
	if req.Benefits != "" {
		job.Benefits = &req.Benefits
	}

	err = s.repo.UpdateJob(ctx, job)
	if err != nil {
		return nil, fmt.Errorf("failed to update job: %w", err)
	}

	if job.DepartmentID != nil {
		dept, _ := s.repo.GetDepartmentInfo(ctx, *job.DepartmentID)
		job.Department = dept
	}

	return job, nil
}

func (s *Service) UpdateJobStatus(ctx context.Context, id int, status JobStatus) error {
	job, err := s.repo.GetJobByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get job: %w", err)
	}
	if job == nil {
		return ErrJobNotFound
	}

	now := time.Now()
	if status == JobStatusOpen && job.PostedAt == nil {
		// Set posted_at when first opening
		job.PostedAt = &now
	} else if status == JobStatusClosed || status == JobStatusFilled {
		if job.ClosedAt == nil {
			job.ClosedAt = &now
		}
	}

	return s.repo.UpdateJobStatus(ctx, id, status)
}

func (s *Service) DeleteJob(ctx context.Context, id int) error {
	return s.repo.DeleteJob(ctx, id)
}

// Candidate operations

func (s *Service) CreateCandidate(ctx context.Context, req *CreateCandidateRequest) (*Candidate, error) {
	if req.Name == "" {
		return nil, invalidInput("name is required")
	}
	if req.Phone == "" {
		return nil, invalidInput("phone is required")
	}
	if req.Source == "" {
		return nil, invalidInput("source is required")
	}

	// Check for duplicate by phone
	existing, err := s.repo.GetCandidateByPhone(ctx, req.Phone)
	if err != nil {
		return nil, fmt.Errorf("failed to check duplicate: %w", err)
	}
	if existing != nil {
		return nil, ErrCandidatePhoneExists
	}

	candidate := &Candidate{
		Name:   req.Name,
		Phone:  req.Phone,
		Source: req.Source,
		Status: CandidateStatusResumeUploaded,
	}

	if req.Email != "" {
		candidate.Email = &req.Email
	}
	if req.SourceDetail != "" {
		candidate.SourceDetail = &req.SourceDetail
	}
	if req.CurrentCompany != "" {
		candidate.CurrentCompany = &req.CurrentCompany
	}
	if req.CurrentTitle != "" {
		candidate.CurrentTitle = &req.CurrentTitle
	}
	if req.Experience > 0 {
		candidate.Experience = &req.Experience
	}
	if req.Education != "" {
		candidate.Education = &req.Education
	}
	if req.Location != "" {
		candidate.Location = &req.Location
	}
	if req.ExpectedSalary > 0 {
		candidate.ExpectedSalary = &req.ExpectedSalary
	}
	if req.Currency != "" {
		candidate.Currency = &req.Currency
	}
	if req.AvailableDate != "" {
		candidate.AvailableDate = &req.AvailableDate
	}
	if req.ResumeURL != "" {
		candidate.ResumeURL = &req.ResumeURL
	}
	if req.LinkedInURL != "" {
		candidate.LinkedInURL = &req.LinkedInURL
	}
	if req.Notes != "" {
		candidate.Notes = &req.Notes
	}

	err = s.repo.CreateCandidate(ctx, candidate)
	if err != nil {
		return nil, fmt.Errorf("failed to create candidate: %w", err)
	}

	return candidate, nil
}

func (s *Service) GetCandidate(ctx context.Context, id int) (*Candidate, error) {
	candidate, err := s.repo.GetCandidateByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, ErrCandidateNotFound
	}

	// Load applications
	apps, _ := s.repo.ListApplications(ctx, nil, &id)
	candidate.Applications = apps

	return candidate, nil
}

func (s *Service) ListCandidates(ctx context.Context, filter *CandidateFilter) (*CandidateListResponse, error) {
	candidates, total, err := s.repo.ListCandidates(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list candidates: %w", err)
	}

	// Load applications for all candidates on the page in one query
	ids := make([]int, len(candidates))
	for i, c := range candidates {
		ids[i] = c.ID
	}
	appsByCandidate, err := s.repo.ListApplicationsByCandidateIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to list candidate applications: %w", err)
	}
	for _, c := range candidates {
		c.Applications = appsByCandidate[c.ID]
	}

	page, pageSize := pagination.Normalize(filter.Page, filter.PageSize)

	return &CandidateListResponse{
		Items:    candidates,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *Service) UpdateCandidate(ctx context.Context, id int, req *UpdateCandidateRequest) (*Candidate, error) {
	candidate, err := s.repo.GetCandidateByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, ErrCandidateNotFound
	}

	if req.Name != "" {
		candidate.Name = req.Name
	}
	if req.Email != "" {
		candidate.Email = &req.Email
	}
	if req.Phone != "" && req.Phone != candidate.Phone {
		// Check for duplicate phone
		existing, err := s.repo.GetCandidateByPhone(ctx, req.Phone)
		if err != nil {
			return nil, fmt.Errorf("failed to check duplicate: %w", err)
		}
		if existing != nil && existing.ID != id {
			return nil, ErrCandidatePhoneExists
		}
		candidate.Phone = req.Phone
	}
	if req.SourceDetail != "" {
		candidate.SourceDetail = &req.SourceDetail
	}
	if req.CurrentCompany != "" {
		candidate.CurrentCompany = &req.CurrentCompany
	}
	if req.CurrentTitle != "" {
		candidate.CurrentTitle = &req.CurrentTitle
	}
	if req.Experience > 0 {
		candidate.Experience = &req.Experience
	}
	if req.Education != "" {
		candidate.Education = &req.Education
	}
	if req.Location != "" {
		candidate.Location = &req.Location
	}
	if req.ExpectedSalary > 0 {
		candidate.ExpectedSalary = &req.ExpectedSalary
	}
	if req.Currency != "" {
		candidate.Currency = &req.Currency
	}
	if req.AvailableDate != "" {
		candidate.AvailableDate = &req.AvailableDate
	}
	if req.ResumeURL != "" {
		candidate.ResumeURL = &req.ResumeURL
	}
	if req.LinkedInURL != "" {
		candidate.LinkedInURL = &req.LinkedInURL
	}
	if req.Notes != "" {
		candidate.Notes = &req.Notes
	}

	err = s.repo.UpdateCandidate(ctx, candidate)
	if err != nil {
		return nil, fmt.Errorf("failed to update candidate: %w", err)
	}

	return candidate, nil
}

func (s *Service) UpdateCandidateStatus(ctx context.Context, id int, status CandidateStatus) error {
	return s.repo.UpdateCandidateStatus(ctx, id, status)
}

func (s *Service) DeleteCandidate(ctx context.Context, id int) error {
	return s.repo.DeleteCandidate(ctx, id)
}

// Application operations

func (s *Service) CreateApplication(ctx context.Context, req *CreateApplicationRequest) (*Application, error) {
	// Validate candidate
	candidate, err := s.repo.GetCandidateByID(ctx, req.CandidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate candidate: %w", err)
	}
	if candidate == nil {
		return nil, ErrCandidateNotFound
	}

	// Validate job
	job, err := s.repo.GetJobByID(ctx, req.JobID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate job: %w", err)
	}
	if job == nil {
		return nil, ErrJobNotFound
	}

	app := &Application{
		CandidateID: req.CandidateID,
		JobID:       req.JobID,
		Status:      CandidateStatusResumeUploaded,
	}

	err = s.repo.CreateApplication(ctx, app)
	if err != nil {
		return nil, fmt.Errorf("failed to create application: %w", err)
	}

	app.Candidate = candidate
	app.Job = job

	return app, nil
}

func (s *Service) GetApplication(ctx context.Context, id int) (*Application, error) {
	app, err := s.repo.GetApplicationByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get application: %w", err)
	}
	if app == nil {
		return nil, ErrApplicationNotFound
	}

	candidate, _ := s.repo.GetCandidateByID(ctx, app.CandidateID)
	job, _ := s.repo.GetJobByID(ctx, app.JobID)
	app.Candidate = candidate
	app.Job = job

	return app, nil
}

func (s *Service) DeleteApplication(ctx context.Context, id int) error {
	return s.repo.DeleteApplication(ctx, id)
}

func (s *Service) ListApplications(ctx context.Context, jobID *int, candidateID *int) ([]*Application, error) {
	apps, err := s.repo.ListApplications(ctx, jobID, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to list applications: %w", err)
	}

	candidateIDs := make([]int, len(apps))
	jobIDs := make([]int, len(apps))
	for i, app := range apps {
		candidateIDs[i] = app.CandidateID
		jobIDs[i] = app.JobID
	}
	candidates, err := s.repo.GetCandidatesByIDs(ctx, candidateIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to load application candidates: %w", err)
	}
	jobs, err := s.repo.GetJobsByIDs(ctx, jobIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to load application jobs: %w", err)
	}
	for _, app := range apps {
		app.Candidate = candidates[app.CandidateID]
		app.Job = jobs[app.JobID]
	}

	return apps, nil
}

func (s *Service) UpdateApplicationStatus(ctx context.Context, id int, status CandidateStatus) error {
	app, err := s.repo.GetApplicationByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get application: %w", err)
	}
	if app == nil {
		return ErrApplicationNotFound
	}

	if status == CandidateStatusHired {
		return s.repo.withTx(ctx, func(tx *Repository) error {
			return markApplicationHired(ctx, tx, app)
		})
	}

	return s.repo.withTx(ctx, func(tx *Repository) error {
		if err := tx.UpdateApplicationStatus(ctx, id, status); err != nil {
			return err
		}
		// Sync candidate status with application status
		return tx.UpdateCandidateStatus(ctx, app.CandidateID, status)
	})
}

// markApplicationHired sets the application and its candidate to hired and,
// only on the first transition into hired, atomically increments the job's
// filled_count (flipping it to filled at headcount). Must run inside a
// transaction (tx) so the row lock and all writes commit together.
func markApplicationHired(ctx context.Context, tx *Repository, app *Application) error {
	prev, err := tx.lockApplicationStatus(ctx, app.ID)
	if err != nil {
		return err
	}
	if err := tx.UpdateApplicationStatus(ctx, app.ID, CandidateStatusHired); err != nil {
		return err
	}
	if err := tx.UpdateCandidateStatus(ctx, app.CandidateID, CandidateStatusHired); err != nil {
		return err
	}
	if prev == CandidateStatusHired {
		return nil
	}
	return tx.IncrementJobFilledCount(ctx, app.JobID)
}

// Interview operations

func (s *Service) CreateInterview(ctx context.Context, req *CreateInterviewRequest) (*Interview, error) {
	// Validate application
	app, err := s.repo.GetApplicationByID(ctx, req.ApplicationID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate application: %w", err)
	}
	if app == nil {
		return nil, ErrApplicationNotFound
	}

	interview := &Interview{
		ApplicationID: req.ApplicationID,
		Type:          InterviewType(req.Type),
		Round:         req.Round,
		Status:        InterviewStatusScheduled,
	}

	if req.ScheduledAt != "" {
		t, err := time.Parse(time.RFC3339, req.ScheduledAt)
		if err != nil {
			return nil, invalidInput("invalid scheduled_at format: %v", err)
		}
		interview.ScheduledAt = &t
	}
	if req.Duration > 0 {
		interview.Duration = &req.Duration
	}
	if req.Location != "" {
		interview.Location = &req.Location
	}

	err = s.repo.withTx(ctx, func(tx *Repository) error {
		if err := tx.CreateInterview(ctx, interview); err != nil {
			return fmt.Errorf("failed to create interview: %w", err)
		}

		// Add interviewers
		for _, employeeID := range req.InterviewerIDs {
			interviewer := &Interviewer{
				InterviewID: interview.ID,
				EmployeeID:  employeeID,
				CreatedAt:   time.Now(),
			}
			if err := tx.CreateInterviewer(ctx, interviewer); err != nil {
				return err
			}
		}

		// Update application status
		if err := tx.UpdateApplicationStatus(ctx, req.ApplicationID, CandidateStatusHRInterview); err != nil {
			return err
		}
		return tx.UpdateCandidateStatus(ctx, app.CandidateID, CandidateStatusHRInterview)
	})
	if err != nil {
		return nil, err
	}

	return interview, nil
}

func (s *Service) GetInterview(ctx context.Context, id int) (*Interview, error) {
	interview, err := s.repo.GetInterviewByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get interview: %w", err)
	}
	if interview == nil {
		return nil, ErrInterviewNotFound
	}

	interviewers, _ := s.repo.GetInterviewers(ctx, id)
	interview.Interviewers = interviewers

	return interview, nil
}

func (s *Service) ListInterviews(ctx context.Context, applicationID int) ([]*Interview, error) {
	interviews, err := s.repo.ListInterviews(ctx, applicationID)
	if err != nil {
		return nil, fmt.Errorf("failed to list interviews: %w", err)
	}

	ids := make([]int, len(interviews))
	for idx, i := range interviews {
		ids[idx] = i.ID
	}
	interviewersByInterview, err := s.repo.GetInterviewersByInterviewIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to load interviewers: %w", err)
	}
	for _, i := range interviews {
		i.Interviewers = interviewersByInterview[i.ID]
	}

	return interviews, nil
}

func (s *Service) UpdateInterview(ctx context.Context, id int, req *UpdateInterviewRequest) (*Interview, error) {
	interview, err := s.repo.GetInterviewByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get interview: %w", err)
	}
	if interview == nil {
		return nil, ErrInterviewNotFound
	}

	if req.ScheduledAt != "" {
		t, err := time.Parse(time.RFC3339, req.ScheduledAt)
		if err != nil {
			return nil, invalidInput("invalid scheduled_at format: %v", err)
		}
		interview.ScheduledAt = &t
	}
	if req.Duration > 0 {
		interview.Duration = &req.Duration
	}
	if req.Location != "" {
		interview.Location = &req.Location
	}
	if req.Notes != "" {
		interview.Notes = &req.Notes
	}
	if req.Feedback != "" {
		interview.Feedback = &req.Feedback
	}
	if req.Rating > 0 {
		interview.Rating = &req.Rating
	}
	if req.Recommendation != "" {
		interview.Recommendation = &req.Recommendation
	}

	err = s.repo.UpdateInterview(ctx, interview)
	if err != nil {
		return nil, fmt.Errorf("failed to update interview: %w", err)
	}

	return interview, nil
}

func (s *Service) CompleteInterview(ctx context.Context, id int) error {
	return s.repo.UpdateInterviewStatus(ctx, id, InterviewStatusCompleted)
}

func (s *Service) CancelInterview(ctx context.Context, id int) error {
	return s.repo.UpdateInterviewStatus(ctx, id, InterviewStatusCancelled)
}

func (s *Service) DeleteInterview(ctx context.Context, id int) error {
	return s.repo.DeleteInterview(ctx, id)
}

func (s *Service) UpdateInterviewerFeedback(ctx context.Context, interviewerID int, feedback string, rating int) error {
	return s.repo.UpdateInterviewerFeedback(ctx, interviewerID, feedback, rating)
}

// Offer operations

func (s *Service) CreateOffer(ctx context.Context, req *CreateOfferRequest, createdBy int) (*Offer, error) {
	// Validate application
	app, err := s.repo.GetApplicationByID(ctx, req.ApplicationID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate application: %w", err)
	}
	if app == nil {
		return nil, ErrApplicationNotFound
	}

	if req.PositionTitle == "" {
		return nil, invalidInput("position_title is required")
	}
	if req.Salary <= 0 {
		return nil, invalidInput("salary must be greater than 0")
	}
	if req.Currency == "" {
		return nil, invalidInput("currency is required")
	}
	if req.SalaryFrequency == "" {
		return nil, invalidInput("salary_frequency is required")
	}

	offer := &Offer{
		ApplicationID:   req.ApplicationID,
		Status:          OfferStatusDraft,
		PositionTitle:   req.PositionTitle,
		Salary:          req.Salary,
		Currency:        req.Currency,
		SalaryFrequency: req.SalaryFrequency,
	}

	// Only set CreatedBy if it's a valid employee ID
	if createdBy > 0 {
		offer.CreatedBy = &createdBy
	}

	if req.DepartmentID > 0 {
		offer.DepartmentID = &req.DepartmentID
	}
	if req.Bonus > 0 {
		offer.Bonus = &req.Bonus
	}
	if req.StartDate != "" {
		t, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			return nil, invalidInput("invalid start_date format: %v", err)
		}
		offer.StartDate = &t
	}
	if req.ProbationMonths > 0 {
		offer.ProbationMonths = &req.ProbationMonths
	}
	if req.WorkLocation != "" {
		offer.WorkLocation = &req.WorkLocation
	}
	if req.Benefits != "" {
		offer.Benefits = &req.Benefits
	}
	if req.Notes != "" {
		offer.Notes = &req.Notes
	}
	if req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, req.ExpiresAt)
		if err != nil {
			return nil, invalidInput("invalid expires_at format: %v", err)
		}
		offer.ExpiresAt = &t
	}

	err = s.repo.CreateOffer(ctx, offer)
	if err != nil {
		return nil, fmt.Errorf("failed to create offer: %w", err)
	}

	offer.Application = app

	return offer, nil
}

func (s *Service) GetOffer(ctx context.Context, id int) (*Offer, error) {
	offer, err := s.repo.GetOfferByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return nil, ErrOfferNotFound
	}

	app, _ := s.repo.GetApplicationByID(ctx, offer.ApplicationID)
	offer.Application = app

	return offer, nil
}

func (s *Service) ListOffers(ctx context.Context, applicationID *int) ([]*Offer, error) {
	offers, err := s.repo.ListOffers(ctx, applicationID)
	if err != nil {
		return nil, fmt.Errorf("failed to list offers: %w", err)
	}

	appIDs := make([]int, len(offers))
	for i, offer := range offers {
		appIDs[i] = offer.ApplicationID
	}
	apps, err := s.repo.GetApplicationsByIDs(ctx, appIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to load offer applications: %w", err)
	}
	for _, offer := range offers {
		offer.Application = apps[offer.ApplicationID]
	}

	return offers, nil
}

func (s *Service) UpdateOffer(ctx context.Context, id int, req *UpdateOfferRequest) (*Offer, error) {
	offer, err := s.repo.GetOfferByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return nil, ErrOfferNotFound
	}

	if offer.Status != OfferStatusDraft {
		return nil, ErrOfferNotEditable
	}

	if req.PositionTitle != "" {
		offer.PositionTitle = req.PositionTitle
	}
	if req.Salary > 0 {
		offer.Salary = req.Salary
	}
	if req.Currency != "" {
		offer.Currency = req.Currency
	}
	if req.SalaryFrequency != "" {
		offer.SalaryFrequency = req.SalaryFrequency
	}
	if req.Bonus > 0 {
		offer.Bonus = &req.Bonus
	}
	if req.StartDate != "" {
		t, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			return nil, invalidInput("invalid start_date format: %v", err)
		}
		offer.StartDate = &t
	}
	if req.ProbationMonths > 0 {
		offer.ProbationMonths = &req.ProbationMonths
	}
	if req.WorkLocation != "" {
		offer.WorkLocation = &req.WorkLocation
	}
	if req.Benefits != "" {
		offer.Benefits = &req.Benefits
	}
	if req.Notes != "" {
		offer.Notes = &req.Notes
	}
	if req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, req.ExpiresAt)
		if err != nil {
			return nil, invalidInput("invalid expires_at format: %v", err)
		}
		offer.ExpiresAt = &t
	}

	err = s.repo.UpdateOffer(ctx, offer)
	if err != nil {
		return nil, fmt.Errorf("failed to update offer: %w", err)
	}

	return offer, nil
}

func (s *Service) SendOffer(ctx context.Context, id int) error {
	offer, err := s.repo.GetOfferByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return ErrOfferNotFound
	}

	if offer.Status != OfferStatusDraft {
		return ErrOfferNotDraft
	}

	return s.repo.withTx(ctx, func(tx *Repository) error {
		if err := tx.TransitionOfferStatus(ctx, id, []OfferStatus{OfferStatusDraft}, OfferStatusSent); err != nil {
			if errors.Is(err, ErrOfferNotPending) {
				return ErrOfferNotDraft
			}
			return err
		}
		return setApplicationAndCandidateStatus(ctx, tx, offer.ApplicationID, CandidateStatusOffer)
	})
}

// setApplicationAndCandidateStatus moves an offer's application and its
// candidate to status. A soft-deleted application is skipped (matches the
// previous nil-check behavior); any other failure is returned.
func setApplicationAndCandidateStatus(ctx context.Context, tx *Repository, applicationID int, status CandidateStatus) error {
	app, err := tx.GetApplicationByID(ctx, applicationID)
	if err != nil {
		return err
	}
	if app == nil {
		return nil
	}
	if err := tx.UpdateApplicationStatus(ctx, app.ID, status); err != nil {
		return err
	}
	return tx.UpdateCandidateStatus(ctx, app.CandidateID, status)
}

func (s *Service) AcceptOffer(ctx context.Context, id int) error {
	offer, err := s.repo.GetOfferByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return ErrOfferNotFound
	}

	return s.repo.withTx(ctx, func(tx *Repository) error {
		// Compare-and-set on status='sent': a concurrent second accept gets
		// ErrOfferNotPending instead of double-counting the hire.
		if err := tx.TransitionOfferStatus(ctx, id, []OfferStatus{OfferStatusSent}, OfferStatusAccepted); err != nil {
			return err
		}
		return hireForOffer(ctx, tx, offer)
	})
}

// hireForOffer applies the hire side effects of an accepted offer inside tx.
// A soft-deleted application is skipped, as before.
func hireForOffer(ctx context.Context, tx *Repository, offer *Offer) error {
	app, err := tx.GetApplicationByID(ctx, offer.ApplicationID)
	if err != nil {
		return err
	}
	if app == nil {
		return nil
	}
	return markApplicationHired(ctx, tx, app)
}

func (s *Service) RejectOffer(ctx context.Context, id int) error {
	offer, err := s.repo.GetOfferByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return ErrOfferNotFound
	}

	return s.repo.withTx(ctx, func(tx *Repository) error {
		if err := tx.TransitionOfferStatus(ctx, id, []OfferStatus{OfferStatusSent}, OfferStatusDeclined); err != nil {
			return err
		}
		// Update application status back to interview
		return setApplicationAndCandidateStatus(ctx, tx, offer.ApplicationID, CandidateStatusHRInterview)
	})
}

// withdrawableOfferStatuses are the non-terminal states an offer can be
// withdrawn from; accepted/declined/expired/withdrawn offers can't be.
var withdrawableOfferStatuses = []OfferStatus{
	OfferStatusDraft, OfferStatusPendingApproval, OfferStatusApproved,
	OfferStatusApprovalRejected, OfferStatusSent,
}

func (s *Service) WithdrawOffer(ctx context.Context, id int) error {
	return s.repo.TransitionOfferStatus(ctx, id, withdrawableOfferStatuses, OfferStatusWithdrawn)
}

func (s *Service) DeleteOffer(ctx context.Context, id int) error {
	return s.repo.DeleteOffer(ctx, id)
}

// Onboarding workflow

type OnboardingRequest struct {
	OfferID        int    `json:"offer_id"`
	EmployeeNo     string `json:"employee_no"`
	DepartmentID   int    `json:"department_id"`
	JoinDate       string `json:"join_date"`
	PositionTitle  string `json:"position_title,omitempty"`
}

func (s *Service) ConfirmOnboarding(ctx context.Context, req *OnboardingRequest) (int, error) {
	// Validate offer
	offer, err := s.repo.GetOfferByID(ctx, req.OfferID)
	if err != nil {
		return 0, fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return 0, ErrOfferNotFound
	}

	if offer.Status != OfferStatusAccepted {
		return 0, ErrOfferNotAccepted
	}

	// Get application and candidate
	app, err := s.repo.GetApplicationByID(ctx, offer.ApplicationID)
	if err != nil {
		return 0, fmt.Errorf("failed to get application: %w", err)
	}
	if app == nil {
		return 0, ErrApplicationNotFound
	}

	candidate, err := s.repo.GetCandidateByID(ctx, app.CandidateID)
	if err != nil {
		return 0, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return 0, ErrCandidateNotFound
	}

	// Create employee record (this would typically call employee service)
	// For now, we return a placeholder - this should be integrated with employee module
	// employeeID, err := s.employeeService.CreateEmployeeFromCandidate(ctx, candidate, req)

	// Mark candidate as hired
	if err := s.repo.UpdateCandidateStatus(ctx, candidate.ID, CandidateStatusHired); err != nil {
		return 0, err
	}

	// Return candidate ID as placeholder (actual implementation should create employee)
	return candidate.ID, nil
}
// Candidate Track Log operations (append-only history)

// CreateTrackLog creates a new track log entry (append-only)
func (s *Service) CreateTrackLog(ctx context.Context, candidateID int, req *CreateTrackLogRequest) (*CandidateTrackLog, error) {
	trackLog := &CandidateTrackLog{
		CandidateID: candidateID,
		Action:      req.Action,
		CreatedAt:   time.Now(),
	}

	if req.FromStage != "" {
		stage := CandidateStatus(req.FromStage)
		trackLog.FromStage = &stage
	}
	if req.ToStage != "" {
		stage := CandidateStatus(req.ToStage)
		trackLog.ToStage = &stage
	}
	if req.Note != "" {
		trackLog.Note = &req.Note
	}
	if req.OperatorID > 0 {
		trackLog.OperatorID = &req.OperatorID
	}

	err := s.repo.CreateTrackLog(ctx, trackLog)
	if err != nil {
		return nil, fmt.Errorf("failed to create track log: %w", err)
	}

	return trackLog, nil
}

// GetCandidateTrackLogs returns all track logs for a candidate
func (s *Service) GetCandidateTrackLogs(ctx context.Context, candidateID int, limit int) (*CandidateTrackLogListResponse, error) {
	if limit <= 0 {
		limit = 50
	}

	logs, err := s.repo.GetTrackLogs(ctx, candidateID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get track logs: %w", err)
	}

	return &CandidateTrackLogListResponse{
		Items: logs,
		Total: len(logs),
	}, nil
}

// ChangeCandidateStage changes candidate stage with validation and track log
func (s *Service) ChangeCandidateStage(ctx context.Context, candidateID int, toStage CandidateStatus, operatorID int, note string) error {
	candidate, err := s.repo.GetCandidateByID(ctx, candidateID)
	if err != nil {
		return fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return ErrCandidateNotFound
	}

	fromStage := candidate.Status

	// Validate transition
	if !IsValidCandidateTransition(fromStage, toStage) {
		return fmt.Errorf("%w from %s to %s", ErrInvalidStageChange, fromStage, toStage)
	}

	trackLog := &CandidateTrackLog{
		CandidateID: candidateID,
		Action:      "stage_change",
		FromStage:   &fromStage,
		ToStage:     &toStage,
		CreatedAt:   time.Now(),
	}
	if note != "" {
		trackLog.Note = &note
	}
	if operatorID > 0 {
		trackLog.OperatorID = &operatorID
	}

	// Status change and its history entry commit together.
	return s.repo.withTx(ctx, func(tx *Repository) error {
		if err := tx.UpdateCandidateStatus(ctx, candidateID, toStage); err != nil {
			return fmt.Errorf("failed to update candidate status: %w", err)
		}
		if err := tx.CreateTrackLog(ctx, trackLog); err != nil {
			return fmt.Errorf("failed to create track log: %w", err)
		}
		return nil
	})
}

// ChangeOfferStatus changes offer status with validation
func (s *Service) ChangeOfferStatus(ctx context.Context, offerID int, toStatus OfferStatus, operatorID int) error {
	offer, err := s.repo.GetOfferByID(ctx, offerID)
	if err != nil {
		return fmt.Errorf("failed to get offer: %w", err)
	}
	if offer == nil {
		return ErrOfferNotFound
	}

	fromStatus := offer.Status

	// Validate transition
	if !IsValidOfferTransition(fromStatus, toStatus) {
		return fmt.Errorf("%w: invalid offer status transition from %s to %s", ErrOfferNotPending, fromStatus, toStatus)
	}

	// Update offer status (guarded on the status we validated against)
	err = s.repo.TransitionOfferStatus(ctx, offerID, []OfferStatus{fromStatus}, toStatus)
	if err != nil {
		return fmt.Errorf("failed to update offer status: %w", err)
	}

	return nil
}

// Candidate Attachment operations

func (s *Service) GetCandidateAttachments(ctx context.Context, candidateID int) ([]*CandidateAttachment, error) {
	return s.repo.GetCandidateAttachments(ctx, candidateID)
}

// OpenCandidateAttachment returns the attachment metadata and an open file
// handle for its stored content. The caller must Close the returned file.
func (s *Service) OpenCandidateAttachment(ctx context.Context, attachmentID int) (*CandidateAttachment, *os.File, error) {
	att, err := s.repo.GetCandidateAttachmentByID(ctx, attachmentID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get candidate attachment: %w", err)
	}
	if att == nil || att.StorageKey == nil {
		return nil, nil, ErrAttachmentNotFound
	}

	f, err := s.storage.Open(*att.StorageKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open attachment file: %w", err)
	}

	return att, f, nil
}

func (s *Service) UploadCandidateAttachment(ctx context.Context, candidateID int, req *UploadAttachmentRequest, uploadedBy int) (*CandidateAttachment, error) {
	// Verify candidate exists
	candidate, err := s.repo.GetCandidateByID(ctx, candidateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get candidate: %w", err)
	}
	if candidate == nil {
		return nil, ErrCandidateNotFound
	}

	fileBytes, err := req.ReadContent()
	if err != nil {
		return nil, fmt.Errorf("failed to read uploaded file: %w", err)
	}

	ext := filepath.Ext(req.Header.Filename)
	namespace := fmt.Sprintf("candidates/%d", candidateID)
	storageKey, size, err := s.storage.Save(namespace, ext, bytes.NewReader(fileBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to store file: %w", err)
	}
	fileSize := int(size)

	att := &CandidateAttachment{
		CandidateID: candidateID,
		Name:        req.Name,
		FileType:    &req.FileType,
		StorageKey:  &storageKey,
		FileSize:    &fileSize,
	}

	if uploadedBy > 0 {
		att.UploadedBy = &uploadedBy
	}

	err = s.repo.CreateCandidateAttachment(ctx, att)
	if err != nil {
		return nil, fmt.Errorf("failed to create attachment: %w", err)
	}

	att.FileURL = strPtr(fmt.Sprintf("/api/candidates/%d/attachments/%d/content", candidateID, att.ID))
	if err := s.repo.attachFileURL(ctx, att.ID, *att.FileURL); err != nil {
		return nil, fmt.Errorf("failed to set attachment file url: %w", err)
	}

	// If this is a resume, extract its text and kick off AI scoring in the
	// background so the upload doesn't block on the LLM. analysis_status is
	// set to "analyzing" before returning, so clients polling the candidate
	// see the pending state; the background run moves it to done/failed.
	// A parse/scoring failure never fails the upload itself.
	if req.FileType == "resume" {
		text, extractErr := resumetext.Extract(ext, fileBytes)
		if extractErr != nil {
			zap.L().Warn("resume text extraction failed, skipping AI analysis",
				zap.Int("candidate_id", candidateID), zap.Error(extractErr))
		} else {
			if err := s.repo.UpdateCandidateAnalysisStatus(ctx, candidateID, "analyzing"); err != nil {
				zap.L().Warn("failed to mark candidate analyzing", zap.Int("candidate_id", candidateID), zap.Error(err))
			}
			go s.analyzeResumeInBackground(candidateID, text)
		}
	}

	return att, nil
}

// resumeAnalysisTimeout bounds a background resume scoring run.
const resumeAnalysisTimeout = 5 * time.Minute

// analyzeResumeInBackground runs AI resume scoring detached from the HTTP
// request (like the batch import pipeline), logging failures and marking
// analysis_status=failed so the candidate doesn't stay "analyzing" forever.
func (s *Service) analyzeResumeInBackground(candidateID int, text string) {
	ctx, cancel := context.WithTimeout(context.Background(), resumeAnalysisTimeout)
	defer cancel()

	jobID := s.mostRecentApplicationJobID(ctx, candidateID)
	if _, err := s.analyzeCandidateResumeText(ctx, candidateID, text, jobID); err != nil {
		zap.L().Error("background resume analysis failed", zap.Int("candidate_id", candidateID), zap.Error(err))
		if err := s.repo.UpdateCandidateAnalysisStatus(ctx, candidateID, "failed"); err != nil {
			zap.L().Warn("failed to mark candidate analysis failed", zap.Int("candidate_id", candidateID), zap.Error(err))
		}
	}
}

// mostRecentApplicationJobID returns the job ID of the candidate's most
// recent application, or 0 if the candidate has no applications yet. Used to
// pick a JD for AI resume scoring.
func (s *Service) mostRecentApplicationJobID(ctx context.Context, candidateID int) int {
	apps, err := s.repo.ListApplications(ctx, nil, &candidateID)
	if err != nil || len(apps) == 0 {
		return 0
	}
	return apps[0].JobID
}

func (s *Service) DeleteCandidateAttachment(ctx context.Context, attachmentID int) error {
	att, err := s.repo.GetCandidateAttachmentByID(ctx, attachmentID)
	if err != nil {
		return fmt.Errorf("failed to get candidate attachment: %w", err)
	}
	if att == nil {
		return ErrAttachmentNotFound
	}

	if err := s.repo.DeleteCandidateAttachment(ctx, attachmentID); err != nil {
		return err
	}

	if att.StorageKey != nil {
		// Best-effort: the DB soft-delete already succeeded, so we don't fail
		// the request if the underlying file cleanup errors.
		_ = s.storage.Delete(*att.StorageKey)
	}

	return nil
}

// Helper function
func strPtr(s string) *string {
	return &s
}
