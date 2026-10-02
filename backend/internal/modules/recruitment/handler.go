package recruitment

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	permHRView = "hr:view"
	permHREdit = "hr:edit"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterPublicRoutes registers token-based, unauthenticated endpoints
// (offer self-service links, interviewer feedback links).
func (h *Handler) RegisterPublicRoutes(r *gin.RouterGroup, redisClient *redis.Client) {
	offerLink := r.Group("/offer-link")
	{
		offerLink.GET("/:token/meta", h.GetOfferLinkMeta)
		offerLink.POST("/:token/verify", h.VerifyOfferLinkPhone)
		offerLink.GET("/:token/detail", h.GetOfferLinkDetail)
		offerLink.POST("/:token/accept", h.AcceptOfferLink)
		offerLink.POST("/:token/decline", h.DeclineOfferLink)
	}

	// Tighter limits than the general /public bucket, matching rims-bodao's
	// interviews.py (_RATE_GET_MAX=20, _RATE_POST_MAX=10 per minute).
	feedbackGet := r.Group("/interview-feedback")
	feedbackGet.Use(middleware.RateLimitByIP(redisClient, "interview-feedback-get", 20, time.Minute))
	feedbackGet.GET("/:token", h.GetInterviewFeedbackView)

	feedbackPost := r.Group("/interview-feedback")
	feedbackPost.Use(middleware.RateLimitByIP(redisClient, "interview-feedback-post", 10, time.Minute))
	feedbackPost.POST("/:token", h.SubmitInterviewFeedback)
}

// RegisterRoutes registers HR-facing (authenticated) endpoints. Reads require
// hr:view and every write (including uploads, AI analysis and link
// generation) requires hr:edit, so non-HR roles can't see resumes or offer
// salaries just by being logged in.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	view := rbacMiddleware.RequireDBPermission(permHRView)
	edit := rbacMiddleware.RequireDBPermission(permHREdit)

	jobs := r.Group("/jobs")
	{
		jobs.GET("", view, h.ListJobs)
		jobs.POST("", edit, h.CreateJob)
		jobs.GET("/:id", view, h.GetJob)
		jobs.PUT("/:id", edit, h.UpdateJob)
		jobs.PUT("/:id/status", edit, h.UpdateJobStatus)
		jobs.PUT("/:id/stability-template", edit, h.SetJobStabilityTemplate)
		jobs.DELETE("/:id", edit, h.DeleteJob)
		jobs.GET("/:id/applications", view, h.ListJobApplications)
	}

	candidates := r.Group("/candidates")
	{
		candidates.GET("", view, h.ListCandidates)
		candidates.POST("", edit, h.CreateCandidate)
		candidates.POST("/upload-create", edit, h.UploadAndCreateCandidate)
		candidates.POST("/analyze", edit, h.AnalyzeResume)
		candidates.GET("/:id", view, h.GetCandidate)
		candidates.PUT("/:id", edit, h.UpdateCandidate)
		candidates.PUT("/:id/status", edit, h.UpdateCandidateStatus)
		candidates.PUT("/:id/stability-qa", edit, h.SetCandidateStabilityQA)
		candidates.DELETE("/:id", edit, h.DeleteCandidate)
		candidates.GET("/:id/applications", view, h.ListCandidateApplications)
		candidates.GET("/:id/track-logs", view, h.GetCandidateTrackLogs)
		candidates.POST("/:id/change-stage", edit, h.ChangeCandidateStage)
		candidates.GET("/:id/attachments", view, h.GetCandidateAttachments)
		candidates.POST("/:id/attachments", edit, h.UploadCandidateAttachment)
		candidates.DELETE("/:id/attachments/:attachmentId", edit, h.DeleteCandidateAttachment)
		candidates.GET("/:id/attachments/:attachmentId/content", view, h.DownloadCandidateAttachment)
		candidates.POST("/:id/analyze-resume", edit, h.AnalyzeCandidateResume)
		candidates.POST("/:id/assess-stability", edit, h.AssessCandidateStability)
		candidates.POST("/batch-upload", edit, h.BatchUploadCandidates)
		candidates.GET("/batch-progress/:taskId", view, h.GetBatchProgress)
	}

	applications := r.Group("/applications")
	{
		applications.POST("", edit, h.CreateApplication)
		applications.GET("/:id", view, h.GetApplication)
		applications.PUT("/:id/status", edit, h.UpdateApplicationStatus)
		applications.DELETE("/:id", edit, h.DeleteApplication)
		applications.GET("/:id/interviews", view, h.ListInterviews)
		applications.POST("/:id/interviews", edit, h.CreateInterview)
		applications.GET("/:id/offers", view, h.ListApplicationOffers)
		applications.POST("/:id/offers", edit, h.CreateOffer)
	}

	interviews := r.Group("/interviews")
	{
		interviews.GET("/:id", view, h.GetInterview)
		interviews.PUT("/:id", edit, h.UpdateInterview)
		interviews.PUT("/:id/complete", edit, h.CompleteInterview)
		interviews.PUT("/:id/cancel", edit, h.CancelInterview)
		interviews.DELETE("/:id", edit, h.DeleteInterview)
		interviews.PUT("/:id/interviewers/:interviewerId/feedback", edit, h.UpdateInterviewerFeedback)
		interviews.POST("/:id/interviewers/:interviewerId/feedback-token", edit, h.GenerateInterviewFeedbackToken)
	}

	offers := r.Group("/offers")
	{
		offers.GET("", view, h.ListOffers)
		offers.GET("/:id", view, h.GetOffer)
		offers.PUT("/:id", edit, h.UpdateOffer)
		offers.PUT("/:id/send", edit, h.SendOffer)
		offers.PUT("/:id/accept", edit, h.AcceptOffer)
		offers.PUT("/:id/reject", edit, h.RejectOffer)
		offers.PUT("/:id/withdraw", edit, h.WithdrawOffer)
		offers.DELETE("/:id", edit, h.DeleteOffer)
		offers.POST("/:id/generate-link", edit, h.GenerateOfferLink)
	}

	r.POST("/onboarding", edit, h.ConfirmOnboarding)
}

// Job handlers

func (h *Handler) CreateJob(c *gin.Context) {
	var req CreateJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Title == "" {
		response.BadRequest(c, "title is required")
		return
	}

	userID := getUserIDFromContext(c)
	job, err := h.service.CreateJob(c.Request.Context(), &req, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, job)
}

func (h *Handler) GetJob(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	job, err := h.service.GetJob(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, job)
}

func (h *Handler) ListJobs(c *gin.Context) {
	filter := &JobFilter{
		Title:    c.Query("title"),
		Status:   JobStatus(c.Query("status")),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}

	if departmentID := c.Query("department_id"); departmentID != "" {
		if id, err := strconv.Atoi(departmentID); err == nil {
			filter.DepartmentID = &id
		}
	}

	resp, err := h.service.ListJobs(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) UpdateJob(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	job, err := h.service.UpdateJob(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, job)
}

func (h *Handler) UpdateJobStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Status == "" {
		response.BadRequest(c, "status is required")
		return
	}

	err = h.service.UpdateJobStatus(c.Request.Context(), id, JobStatus(req.Status))
	if err != nil {
		if err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"success": true})
}

func (h *Handler) SetJobStabilityTemplate(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req SetJobStabilityTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	job, err := h.service.SetJobStabilityTemplate(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, job)
}

func (h *Handler) DeleteJob(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteJob(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) ListJobApplications(c *gin.Context) {
	jobID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid job id")
		return
	}

	apps, err := h.service.ListApplications(c.Request.Context(), &jobID, nil)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, apps)
}

// Candidate handlers

func (h *Handler) CreateCandidate(c *gin.Context) {
	var req CreateCandidateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Name == "" {
		response.BadRequest(c, "name is required")
		return
	}
	if req.Phone == "" {
		response.BadRequest(c, "phone is required")
		return
	}

	candidate, err := h.service.CreateCandidate(c.Request.Context(), &req)
	if err != nil {
		if err.Error() == "candidate with this phone already exists" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, candidate)
}

func (h *Handler) UploadAndCreateCandidate(c *gin.Context) {
	source := c.PostForm("source")
	if source == "" {
		response.BadRequest(c, "source is required")
		return
	}
	jobID, _ := strconv.Atoi(c.PostForm("job_id")) // optional, 0 = not linked to a job yet

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		response.BadRequest(c, "failed to read uploaded file")
		return
	}

	req := &UploadCreateCandidateRequest{
		Filename: header.Filename,
		Content:  content,
		Source:   source,
		JobID:    jobID,
	}

	if overrides := parseCandidateOverridesForm(c); overrides != nil {
		req.Overrides = overrides
	}
	if analysisJSON := c.PostForm("analysis_json"); analysisJSON != "" {
		var analysis ResumeAnalysisPayload
		if err := json.Unmarshal([]byte(analysisJSON), &analysis); err != nil {
			response.BadRequest(c, "invalid analysis_json")
			return
		}
		req.Analysis = &analysis
	}

	result, err := h.service.UploadAndCreateCandidate(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrResumeTooShort), errors.Is(err, ErrResumeNoPhone):
			response.BadRequest(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	if result.Duplicate {
		response.Conflict(c, fmt.Sprintf("candidate with phone %s already exists (id=%d, name=%s)",
			result.ExistingCandidate.Phone, result.ExistingCandidate.ID, result.ExistingCandidate.Name))
		return
	}

	response.Created(c, gin.H{
		"candidate": result.Candidate,
		"score":     result.Score,
	})
}

// AnalyzeResume is the "preview" half of the two-step analyze→confirm flow.
// It parses a resume, extracts field basics + sections, and runs AI scoring
// WITHOUT persisting a candidate or saving the file. The client reviews the
// result, edits fields, then commits via UploadAndCreateCandidate (passing
// the analysis back as analysis_json to avoid re-running the AI).
func (h *Handler) AnalyzeResume(c *gin.Context) {
	jobID, _ := strconv.Atoi(c.PostForm("job_id")) // optional, used only to pick a JD

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		response.BadRequest(c, "failed to read uploaded file")
		return
	}

	result, err := h.service.AnalyzeResume(c.Request.Context(), &AnalyzeResumeRequest{
		Filename: header.Filename,
		Content:  content,
		JobID:    jobID,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrResumeTooShort), errors.Is(err, ErrResumeNoPhone):
			response.BadRequest(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	if result.Duplicate {
		response.OK(c, gin.H{
			"duplicate":          true,
			"existing_candidate": result.ExistingCandidate,
		})
		return
	}

	response.OK(c, gin.H{
		"duplicate": false,
		"basics":    result.Basics,
		"score":     result.Score,
		"analysis":  result.Analysis,
	})
}

// parseCandidateOverridesForm rebuilds a *CandidateOverrides from the optional
// human-edited multipart fields sent by the review step. Returns nil when
// none of the override fields are present, so upload-create keeps its
// original behavior for existing callers.
func parseCandidateOverridesForm(c *gin.Context) *CandidateOverrides {
	o := &CandidateOverrides{
		Name:           c.PostForm("name"),
		Email:          c.PostForm("email"),
		Phone:          c.PostForm("phone"),
		CurrentCompany: c.PostForm("current_company"),
		CurrentTitle:   c.PostForm("current_title"),
		Experience:     c.PostForm("experience"),
		ExpectedSalary: c.PostForm("expected_salary"),
		Notes:          c.PostForm("notes"),
	}
	if o.Name == "" && o.Email == "" && o.Phone == "" && o.CurrentCompany == "" &&
		o.CurrentTitle == "" && o.Experience == "" && o.ExpectedSalary == "" && o.Notes == "" {
		return nil
	}
	return o
}

func (h *Handler) GetCandidate(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	candidate, err := h.service.GetCandidate(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "candidate not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, candidate)
}

func (h *Handler) ListCandidates(c *gin.Context) {
	filter := &CandidateFilter{
		Name:     c.Query("name"),
		Status:   CandidateStatus(c.Query("status")),
		Source:   c.Query("source"),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}

	if jobIDStr := c.Query("job_id"); jobIDStr != "" {
		jobID, err := strconv.Atoi(jobIDStr)
		if err == nil && jobID > 0 {
			filter.JobID = &jobID
		}
	}

	resp, err := h.service.ListCandidates(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) UpdateCandidate(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateCandidateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	candidate, err := h.service.UpdateCandidate(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "candidate not found" {
			response.NotFound(c, err.Error())
			return
		}
		if err.Error() == "candidate with this phone already exists" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, candidate)
}

func (h *Handler) UpdateCandidateStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	err = h.service.UpdateCandidateStatus(c.Request.Context(), id, CandidateStatus(req.Status))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) SetCandidateStabilityQA(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req SetCandidateStabilityQARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	candidate, err := h.service.SetCandidateStabilityQA(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "candidate not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, candidate)
}

func (h *Handler) DeleteCandidate(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteCandidate(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "candidate not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) ListCandidateApplications(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	apps, err := h.service.ListApplications(c.Request.Context(), nil, &candidateID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, apps)
}

func (h *Handler) GetCandidateTrackLogs(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	logs, err := h.service.GetCandidateTrackLogs(c.Request.Context(), candidateID, 50)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, logs)
}

func (h *Handler) ChangeCandidateStage(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	var req struct {
		ToStage   string `json:"to_stage"`
		Note      string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	operatorID := getUserIDFromContext(c)
	err = h.service.ChangeCandidateStage(c.Request.Context(), candidateID, CandidateStatus(req.ToStage), operatorID, req.Note)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Application handlers

func (h *Handler) CreateApplication(c *gin.Context) {
	var req CreateApplicationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.CandidateID == 0 {
		response.BadRequest(c, "candidate_id is required")
		return
	}
	if req.JobID == 0 {
		response.BadRequest(c, "job_id is required")
		return
	}

	app, err := h.service.CreateApplication(c.Request.Context(), &req)
	if err != nil {
		if err.Error() == "candidate not found" || err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, app)
}

func (h *Handler) GetApplication(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	app, err := h.service.GetApplication(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "application not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, app)
}

func (h *Handler) UpdateApplicationStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	err = h.service.UpdateApplicationStatus(c.Request.Context(), id, CandidateStatus(req.Status))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) DeleteApplication(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteApplication(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "application not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Interview handlers

func (h *Handler) CreateInterview(c *gin.Context) {
	applicationID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid application id")
		return
	}

	var req CreateInterviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	req.ApplicationID = applicationID

	if req.Type == "" {
		response.BadRequest(c, "type is required")
		return
	}

	interview, err := h.service.CreateInterview(c.Request.Context(), &req)
	if err != nil {
		if err.Error() == "application not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, interview)
}

func (h *Handler) GetInterview(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	interview, err := h.service.GetInterview(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "interview not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, interview)
}

func (h *Handler) ListInterviews(c *gin.Context) {
	applicationID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid application id")
		return
	}

	interviews, err := h.service.ListInterviews(c.Request.Context(), applicationID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, interviews)
}

func (h *Handler) UpdateInterview(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateInterviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	interview, err := h.service.UpdateInterview(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "interview not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, interview)
}

func (h *Handler) CompleteInterview(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.CompleteInterview(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) CancelInterview(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.CancelInterview(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) DeleteInterview(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteInterview(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) UpdateInterviewerFeedback(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("interviewerId"))
	if err != nil {
		response.BadRequest(c, "invalid interviewer id")
		return
	}

	var req struct {
		Feedback string `json:"feedback"`
		Rating   int    `json:"rating"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	err = h.service.UpdateInterviewerFeedback(c.Request.Context(), id, req.Feedback, req.Rating)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) GenerateInterviewFeedbackToken(c *gin.Context) {
	interviewerID, err := strconv.Atoi(c.Param("interviewerId"))
	if err != nil {
		response.BadRequest(c, "invalid interviewer id")
		return
	}

	token, expiry, err := h.service.GenerateInterviewFeedbackToken(c.Request.Context(), interviewerID)
	if err != nil {
		if err.Error() == "interviewer not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{
		"token":      token,
		"link":       fmt.Sprintf("/feedback/%s", token),
		"expires_at": expiry,
	})
}

// Interview feedback link handlers (public, token-based)

func (h *Handler) GetInterviewFeedbackView(c *gin.Context) {
	view, err := h.service.GetInterviewFeedbackView(c.Request.Context(), c.Param("token"))
	if err != nil {
		respondFeedbackLinkError(c, err)
		return
	}
	response.OK(c, view)
}

func (h *Handler) SubmitInterviewFeedback(c *gin.Context) {
	var req InterviewFeedbackSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.TechnicalFeedback == "" {
		response.BadRequest(c, "technical_feedback is required")
		return
	}

	if err := h.service.SubmitInterviewFeedback(c.Request.Context(), c.Param("token"), &req); err != nil {
		respondFeedbackLinkError(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true, "message": "反馈已提交，感谢您的评价！"})
}

func respondFeedbackLinkError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrFeedbackLinkNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrFeedbackLinkExpired):
		c.JSON(http.StatusGone, response.Response{
			Success: false,
			Error:   &response.ErrorInfo{Code: "FEEDBACK_LINK_EXPIRED", Message: err.Error()},
		})
	case errors.Is(err, ErrFeedbackAlreadySubmitted):
		response.Conflict(c, err.Error())
	case errors.Is(err, ErrFeedbackInvalidRecommendation):
		response.BadRequest(c, err.Error())
	default:
		response.Error(c, err)
	}
}

// Offer handlers

func (h *Handler) CreateOffer(c *gin.Context) {
	applicationID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid application id")
		return
	}

	var req CreateOfferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	req.ApplicationID = applicationID

	if req.Salary <= 0 {
		response.BadRequest(c, "salary must be greater than 0")
		return
	}

	userID := getUserIDFromContext(c)
	offer, err := h.service.CreateOffer(c.Request.Context(), &req, userID)
	if err != nil {
		if err.Error() == "application not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, offer)
}

func (h *Handler) GetOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	offer, err := h.service.GetOffer(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "offer not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, offer)
}

func (h *Handler) ListOffers(c *gin.Context) {
	offers, err := h.service.ListOffers(c.Request.Context(), nil)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, offers)
}

func (h *Handler) ListApplicationOffers(c *gin.Context) {
	applicationID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid application id")
		return
	}

	offers, err := h.service.ListOffers(c.Request.Context(), &applicationID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, offers)
}

func (h *Handler) UpdateOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateOfferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	offer, err := h.service.UpdateOffer(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "offer not found" {
			response.NotFound(c, err.Error())
			return
		}
		if err.Error() == "can only update draft offers" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, offer)
}

func (h *Handler) SendOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.SendOffer(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "offer not found" {
			response.NotFound(c, err.Error())
			return
		}
		if err.Error() == "can only send draft offers" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) AcceptOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.AcceptOffer(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) RejectOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.RejectOffer(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) WithdrawOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.WithdrawOffer(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) DeleteOffer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteOffer(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) GenerateOfferLink(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	token, expiry, err := h.service.GenerateOfferLink(c.Request.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrOfferLinkNotSendable):
			response.BadRequest(c, err.Error())
		case err.Error() == "offer not found":
			response.NotFound(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.OK(c, gin.H{
		"token":      token,
		"link":       fmt.Sprintf("/offer/%s", token),
		"expires_at": expiry,
	})
}

// Offer self-service link handlers (public, token-based)

func (h *Handler) GetOfferLinkMeta(c *gin.Context) {
	meta, err := h.service.GetOfferLinkMeta(c.Request.Context(), c.Param("token"))
	if err != nil {
		respondOfferLinkError(c, err)
		return
	}
	response.OK(c, meta)
}

func (h *Handler) VerifyOfferLinkPhone(c *gin.Context) {
	var req struct {
		Phone4 string `json:"phone4"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	result, err := h.service.VerifyOfferLinkPhone(c.Request.Context(), c.Param("token"), req.Phone4)
	if err != nil {
		respondOfferLinkError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetOfferLinkDetail(c *gin.Context) {
	detail, err := h.service.GetOfferLinkDetail(c.Request.Context(), c.Param("token"), c.Query("phone4"))
	if err != nil {
		respondOfferLinkError(c, err)
		return
	}
	response.OK(c, detail)
}

func (h *Handler) AcceptOfferLink(c *gin.Context) {
	var req OfferLinkAcceptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := h.service.AcceptOfferLink(c.Request.Context(), c.Param("token"), &req, c.ClientIP()); err != nil {
		respondOfferLinkError(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

func (h *Handler) DeclineOfferLink(c *gin.Context) {
	var req OfferLinkDeclineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := h.service.DeclineOfferLink(c.Request.Context(), c.Param("token"), &req, c.ClientIP()); err != nil {
		respondOfferLinkError(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// respondOfferLinkError maps offer-link sentinel errors to their appropriate
// HTTP status, matching rims-bodao's offer_link.py status code choices
// (404/410/409/401/429).
func respondOfferLinkError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrOfferLinkNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrOfferLinkExpired):
		c.JSON(http.StatusGone, response.Response{
			Success: false,
			Error:   &response.ErrorInfo{Code: "OFFER_LINK_EXPIRED", Message: err.Error()},
		})
	case errors.Is(err, ErrOfferLinkNotActive):
		response.Conflict(c, err.Error())
	case errors.Is(err, ErrOfferLinkWrongPhone):
		response.Unauthorized(c, err.Error())
	case errors.Is(err, ErrOfferLinkTooManyTries):
		response.Error(c, apperrors.New(apperrors.ErrTooManyReq, err.Error()))
	default:
		response.Error(c, err)
	}
}

// Onboarding handler

func (h *Handler) ConfirmOnboarding(c *gin.Context) {
	var req OnboardingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.OfferID == 0 {
		response.BadRequest(c, "offer_id is required")
		return
	}

	employeeID, err := h.service.ConfirmOnboarding(c.Request.Context(), &req)
	if err != nil {
		if err.Error() == "offer not found" || err.Error() == "application not found" || err.Error() == "candidate not found" {
			response.NotFound(c, err.Error())
			return
		}
		if err.Error() == "offer must be accepted before onboarding" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, gin.H{"employee_id": employeeID})
}

// Candidate Attachment handlers

func (h *Handler) GetCandidateAttachments(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	attachments, err := h.service.GetCandidateAttachments(c.Request.Context(), candidateID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, attachments)
}

func (h *Handler) UploadCandidateAttachment(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	// Parse multipart form
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required")
		return
	}
	defer file.Close()

	// Get form values
	name := c.PostForm("name")
	if name == "" {
		name = header.Filename
	}
	fileType := c.PostForm("file_type")
	if fileType == "" {
		fileType = "other"
	}

	uploadedBy := getUserIDFromContext(c)

	att, err := h.service.UploadCandidateAttachment(c.Request.Context(), candidateID, &UploadAttachmentRequest{
		Name:     name,
		FileType: fileType,
		File:     file,
		Header:   header,
	}, uploadedBy)
	if err != nil {
		if err.Error() == "candidate not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, att)
}

func (h *Handler) DeleteCandidateAttachment(c *gin.Context) {
	attachmentID, err := strconv.Atoi(c.Param("attachmentId"))
	if err != nil {
		response.BadRequest(c, "invalid attachment id")
		return
	}

	err = h.service.DeleteCandidateAttachment(c.Request.Context(), attachmentID)
	if err != nil {
		if err.Error() == "candidate attachment not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) DownloadCandidateAttachment(c *gin.Context) {
	attachmentID, err := strconv.Atoi(c.Param("attachmentId"))
	if err != nil {
		response.BadRequest(c, "invalid attachment id")
		return
	}

	att, f, err := h.service.OpenCandidateAttachment(c.Request.Context(), attachmentID)
	if err != nil {
		if err.Error() == "candidate attachment not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		response.InternalError(c, "failed to read attachment file")
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, att.Name))
	c.DataFromReader(http.StatusOK, info.Size(), "application/octet-stream", f, nil)
}

func (h *Handler) AnalyzeCandidateResume(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	score, err := h.service.AnalyzeCandidateResume(c.Request.Context(), candidateID)
	if err != nil {
		if err.Error() == "candidate has no resume attachment" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, score)
}

func (h *Handler) AssessCandidateStability(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	result, err := h.service.AssessCandidateStability(c.Request.Context(), candidateID)
	if err != nil {
		switch err.Error() {
		case "candidate not found":
			response.NotFound(c, err.Error())
			return
		case "candidate has no stability assessment answers", "typesafe client not configured":
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

func (h *Handler) BatchUploadCandidates(c *gin.Context) {
	jobID, err := strconv.Atoi(c.PostForm("job_id"))
	if err != nil || jobID <= 0 {
		response.BadRequest(c, "job_id is required")
		return
	}

	form, err := c.MultipartForm()
	if err != nil {
		response.BadRequest(c, "multipart form is required")
		return
	}
	fileHeaders := form.File["files"]
	if len(fileHeaders) == 0 {
		response.BadRequest(c, "at least one file is required")
		return
	}

	files := make([]BatchFile, 0, len(fileHeaders))
	for _, fh := range fileHeaders {
		f, err := fh.Open()
		if err != nil {
			response.BadRequest(c, fmt.Sprintf("failed to read file %s", fh.Filename))
			return
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			response.BadRequest(c, fmt.Sprintf("failed to read file %s", fh.Filename))
			return
		}
		files = append(files, BatchFile{Filename: fh.Filename, Content: content})
	}

	operatorID := getUserIDFromContext(c)

	taskID, err := h.service.StartBatchImport(c.Request.Context(), jobID, files, operatorID)
	if err != nil {
		if err.Error() == "job not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, gin.H{"task_id": taskID, "total": len(files)})
}

func (h *Handler) GetBatchProgress(c *gin.Context) {
	taskID := c.Param("taskId")

	task, err := h.service.GetBatchProgress(c.Request.Context(), taskID)
	if err != nil {
		response.Error(c, err)
		return
	}
	if task == nil {
		response.NotFound(c, "batch task not found")
		return
	}

	response.OK(c, task)
}

// Helpers

func parseIntParam(c *gin.Context, key string, defaultVal int) int {
	val := c.Query(key)
	if val == "" {
		return defaultVal
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return i
}

func getUserIDFromContext(c *gin.Context) int {
	// First try employee_id (set by auth middleware)
	if employeeID, exists := c.Get("employee_id"); exists {
		if id, ok := employeeID.(int); ok && id > 0 {
			return id
		}
	}
	// Fallback: try user_id as int
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(int); ok {
			return id
		}
	}
	return 0
}
