package recruit

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the recruitment routes. Every group carries InjectRecruitScope, so each query
// sees only the candidates the user's recruitment data scope allows. The static paths (/trash, /creator-options)
// are registered next to /:id; gin tells them apart.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("recruit:view")
	edit := rbac.RequireDBPermission("recruit:edit")
	offer := rbac.RequireDBPermission("recruit:offer")
	manageJobs := rbac.RequireDBPermission("recruit:manage-jobs")
	purge := rbac.RequireDBPermission("recruit:purge")
	scope := rbac.InjectRecruitScope()

	teams := r.Group("/project-teams", scope)
	{
		teams.GET("", view, h.ListTeams)
		teams.POST("", manageJobs, h.CreateTeam)
		teams.PUT("/:id", manageJobs, h.UpdateTeam)
		teams.DELETE("/:id", manageJobs, h.DeleteTeam)
	}

	jobs := r.Group("/jobs", scope)
	{
		jobs.GET("", view, h.ListJobs)
		jobs.POST("", manageJobs, h.CreateJob)
		jobs.PUT("/:id", manageJobs, h.UpdateJob)
		jobs.DELETE("/:id", manageJobs, h.DeleteJob)
	}

	// the pending-onboarding overview: the candidates in 待入职, within the recruitment data scope
	r.Group("/onboarding-overview", scope).GET("", view, h.OnboardingOverview)

	cands := r.Group("/candidates", scope)
	{
		cands.GET("", view, h.ListCandidates)
		cands.POST("", edit, h.CreateCandidate)
		cands.GET("/creator-options", view, h.CreatorOptions)
		cands.GET("/trash", view, h.ListTrash)
		cands.POST("/trash/restore", edit, h.RestoreBatch)
		cands.DELETE("/trash/purge", purge, h.PurgeBatch)
		cands.DELETE("/trash", purge, h.EmptyTrash)
		cands.GET("/:id", view, h.GetCandidate)
		cands.PUT("/:id", edit, h.UpdateCandidate)
		cands.DELETE("/:id", edit, h.DeleteCandidate)
		cands.POST("/:id/status", edit, h.ChangeStatus)
		cands.POST("/:id/to-pool", edit, h.ToPool)
		cands.POST("/:id/recommend", edit, h.Recommend)
		cands.GET("/:id/timeline", view, h.ListTimeline)
		cands.POST("/:id/timeline", edit, h.AddNote)
		cands.DELETE("/:id/timeline/:eid", edit, h.DeleteNote)
		cands.POST("/:id/restore", edit, h.RestoreCandidate)
		cands.DELETE("/:id/purge", purge, h.PurgeCandidate)

		// offers of a candidate
		cands.GET("/:id/offers", view, h.ListOffers)
		cands.POST("/:id/offers", offer, h.CreateOffer)
		cands.PUT("/:id/offers/:oid", offer, h.UpdateOffer)
		cands.DELETE("/:id/offers/:oid", offer, h.DeleteOffer)
		cands.POST("/:id/offers/:oid/send", offer, h.SendOffer)
		cands.POST("/:id/offers/:oid/generate-link", offer, h.GenerateOfferLink)
		cands.POST("/:id/offers/:oid/accept", offer, h.AcceptOffer)
		cands.POST("/:id/offers/:oid/reject", offer, h.RejectOffer)
		cands.POST("/:id/offers/:oid/withdraw", offer, h.WithdrawOffer)
	}

	h.registerIntakeRoutes(r, rbac)
	h.registerInterviewRoutes(r, rbac)
	h.registerPoolRoutes(r, rbac)
	h.registerArchiveRoutes(r, rbac)
	h.registerExamRoutes(r, rbac)
	h.registerEmployeeLinkRoutes(r, rbac)
}
