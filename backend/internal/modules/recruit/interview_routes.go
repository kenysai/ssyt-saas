package recruit

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// registerInterviewRoutes registers the interview routes (called at the end of RegisterRoutes). The candidate
// routes carry the recruitment owner scope like the others; the calendar does too, since it lists the
// interviews of candidates. The interviewer options and the invitation parser read no candidate.
func (h *Handler) registerInterviewRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("recruit:view")
	edit := rbac.RequireDBPermission("recruit:edit")
	scope := rbac.InjectRecruitScope()

	cands := r.Group("/candidates", scope)
	{
		cands.GET("/:id/interviews", view, h.ListInterviews)
		cands.POST("/:id/interviews", edit, h.CreateInterview)
		cands.PUT("/:id/interviews/:iid", edit, h.UpdateInterview)
		cands.DELETE("/:id/interviews/:iid", edit, h.DeleteInterview)
		cands.POST("/:id/interviews/:iid/feedback-token", edit, h.IssueFeedbackToken)
	}

	interviews := r.Group("/interviews")
	{
		interviews.GET("/range", scope, view, h.InterviewRange)
		interviews.POST("/parse-link", edit, h.ParseInterviewLink)
		interviews.GET("/interviewer-options", edit, h.InterviewerOptions)
	}
}
