package recruit

import (
	"errors"
	"io"
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListInterviews handles GET /api/candidates/:id/interviews.
func (h *Handler) ListInterviews(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	out, err := h.service.ListInterviews(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// CreateInterview handles POST /api/candidates/:id/interviews.
func (h *Handler) CreateInterview(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateInterviewRequest
	if !bind(c, &req) {
		return
	}
	it, err := h.service.CreateInterview(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, it)
}

// UpdateInterview handles PUT /api/candidates/:id/interviews/:iid.
func (h *Handler) UpdateInterview(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	iid, ok := pathID(c, "iid")
	if !ok {
		return
	}
	var req UpdateInterviewRequest
	if !bind(c, &req) {
		return
	}
	it, err := h.service.UpdateInterview(c.Request.Context(), actor(c), id, iid, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, it)
}

// DeleteInterview handles DELETE /api/candidates/:id/interviews/:iid.
func (h *Handler) DeleteInterview(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	iid, ok := pathID(c, "iid")
	if !ok {
		return
	}
	if err := h.service.DeleteInterview(c.Request.Context(), id, iid); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// IssueFeedbackToken handles POST /api/candidates/:id/interviews/:iid/feedback-token. The body is optional.
func (h *Handler) IssueFeedbackToken(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	iid, ok := pathID(c, "iid")
	if !ok {
		return
	}
	var req FeedbackTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		response.BindError(c, err)
		return
	}
	out, err := h.service.IssueFeedbackToken(c.Request.Context(), id, iid, req.Rotate)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// InterviewRange handles GET /api/interviews/range?start&end&creator_ids (the calendar).
func (h *Handler) InterviewRange(c *gin.Context) {
	out, err := h.service.InterviewRange(c.Request.Context(), c.Query("start"), c.Query("end"), csv(c.Query("creator_ids")))
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// ParseInterviewLink handles POST /api/interviews/parse-link.
func (h *Handler) ParseInterviewLink(c *gin.Context) {
	var req ParseLinkRequest
	if !bind(c, &req) {
		return
	}
	out, err := h.service.ParseMeetingText(req.Text)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// InterviewerOptions handles GET /api/interviews/interviewer-options.
func (h *Handler) InterviewerOptions(c *gin.Context) {
	out, err := h.service.InterviewerOptions(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}
