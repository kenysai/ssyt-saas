package recruit

import (
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	feedbackViewLimit   = 20 // per client address and minute (rims' numbers)
	feedbackSubmitLimit = 10
	feedbackBodyLimit   = 32 << 10
	feedbackThanks      = "反馈已提交，感谢您的评价！"
)

// registerInterviewFeedbackRoutes registers the interviewer's feedback link: no login, the token in the path is the
// only authorisation. Both routes are rate limited per client address, and neither answer may be stored or passed on
// by anybody (the page holds a candidate's background).
func (h *Handler) registerInterviewFeedbackRoutes(r *gin.RouterGroup, redisClient *redis.Client) {
	g := r.Group("/interview-feedback", publicPageHeaders)
	g.GET("/:token", middleware.RateLimitByIP(redisClient, "interview-feedback-view", feedbackViewLimit, time.Minute), h.ViewFeedback)
	g.POST("/:token", middleware.RateLimitByIP(redisClient, "interview-feedback-submit", feedbackSubmitLimit, time.Minute), h.SubmitFeedback)
}

// publicPageHeaders: not cached, no referrer (the link carries the token), not indexed. They are set before
// anything else runs, so the answers of the rate limit carry them too.
func publicPageHeaders(c *gin.Context) {
	hd := c.Writer.Header()
	hd.Set("Cache-Control", "no-store")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Robots-Tag", "noindex")
	c.Next()
}

// ViewFeedback handles GET /api/interview-feedback/:token.
func (h *Handler) ViewFeedback(c *gin.Context) {
	out, err := h.service.ViewFeedback(c.Request.Context(), c.Param("token"))
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// SubmitFeedback handles POST /api/interview-feedback/:token.
func (h *Handler) SubmitFeedback(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, feedbackBodyLimit)
	var req SubmitFeedbackRequest
	if !bind(c, &req) {
		return
	}
	interviewID, err := h.service.SubmitFeedback(c.Request.Context(), c.Param("token"), &req)
	if err != nil {
		fail(c, err)
		return
	}
	audit.Detail(c, "interview_id", interviewID) // which interview, never who the candidate is
	response.OK(c, gin.H{"ok": true, "message": feedbackThanks})
}
