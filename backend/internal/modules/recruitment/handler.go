package recruitment

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	jobs := r.Group("/jobs")
	{
		jobs.GET("", h.ListJobs)
		jobs.POST("", h.CreateJob)
		jobs.GET("/:id", h.GetJob)
		jobs.PUT("/:id", h.UpdateJob)
		jobs.PUT("/:id/status", h.UpdateJobStatus)
		jobs.DELETE("/:id", h.DeleteJob)
		jobs.GET("/:id/applications", h.ListJobApplications)
	}

	candidates := r.Group("/candidates")
	{
		candidates.GET("", h.ListCandidates)
		candidates.POST("", h.CreateCandidate)
		candidates.GET("/:id", h.GetCandidate)
		candidates.PUT("/:id", h.UpdateCandidate)
		candidates.PUT("/:id/status", h.UpdateCandidateStatus)
		candidates.DELETE("/:id", h.DeleteCandidate)
		candidates.GET("/:id/applications", h.ListCandidateApplications)
		candidates.GET("/:id/track-logs", h.GetCandidateTrackLogs)
		candidates.POST("/:id/change-stage", h.ChangeCandidateStage)
		candidates.GET("/:id/attachments", h.GetCandidateAttachments)
		candidates.POST("/:id/attachments", h.UploadCandidateAttachment)
		candidates.DELETE("/:id/attachments/:attachmentId", h.DeleteCandidateAttachment)
	}

	applications := r.Group("/applications")
	{
		applications.POST("", h.CreateApplication)
		applications.GET("/:id", h.GetApplication)
		applications.PUT("/:id/status", h.UpdateApplicationStatus)
		applications.DELETE("/:id", h.DeleteApplication)
		applications.GET("/:id/interviews", h.ListInterviews)
		applications.POST("/:id/interviews", h.CreateInterview)
		applications.GET("/:id/offers", h.ListApplicationOffers)
		applications.POST("/:id/offers", h.CreateOffer)
	}

	interviews := r.Group("/interviews")
	{
		interviews.GET("/:id", h.GetInterview)
		interviews.PUT("/:id", h.UpdateInterview)
		interviews.PUT("/:id/complete", h.CompleteInterview)
		interviews.PUT("/:id/cancel", h.CancelInterview)
		interviews.DELETE("/:id", h.DeleteInterview)
		interviews.PUT("/:id/interviewers/:interviewerId/feedback", h.UpdateInterviewerFeedback)
	}

	offers := r.Group("/offers")
	{
		offers.GET("", h.ListOffers)
		offers.GET("/:id", h.GetOffer)
		offers.PUT("/:id", h.UpdateOffer)
		offers.PUT("/:id/send", h.SendOffer)
		offers.PUT("/:id/accept", h.AcceptOffer)
		offers.PUT("/:id/reject", h.RejectOffer)
		offers.PUT("/:id/withdraw", h.WithdrawOffer)
		offers.DELETE("/:id", h.DeleteOffer)
	}

	r.POST("/onboarding", h.ConfirmOnboarding)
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
