package report

import (
	"github.com/gin-gonic/gin"

	"github.com/dgt-saas/backend/internal/modules/auth"
)

// WithRecruit enables the recruitment reports (/api/reports/recruitment/*).
func (h *Handler) WithRecruit(deps RecruitDeps) *Handler {
	h.rr = newRecruitReports(h.service.repo, deps)
	return h
}

// ResetRecruitCache forgets the cached recruitment reports (the tests do it between two tests, which share one app).
func (h *Handler) ResetRecruitCache() {
	if h.rr != nil {
		h.rr.cache.clear()
	}
}

// registerRecruitRoutes registers the recruitment reports. Every route carries the recruitment data scope, so every
// figure counts only the candidates the user may see. They need recruit:report; the efficiency table needs
// recruit:report-hr, and the lists that show names and phone numbers (the daily report, the list behind a funnel bar) need recruit:view too.
// The AI insight is one of the stream routes that nginx treats specially, so it keeps the path of its location
// (/api/reports/recruitment-funnel/ai-summary-stream, frontend/nginx.conf).
func (h *Handler) registerRecruitRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	if h.rr == nil {
		return
	}
	scope := rbac.InjectRecruitScope()
	report := rbac.RequireDBPermission("recruit:report")
	hr := rbac.RequireDBPermission("recruit:report-hr")
	view := rbac.RequireDBPermission("recruit:view")

	g := r.Group("/reports/recruitment", scope)
	{
		g.GET("/overview", report, h.RecruitOverview)
		g.GET("/hr-performance", hr, h.RecruitHRPerformance)
		g.GET("/daily", report, view, h.RecruitDaily)
		g.GET("/weekly", report, h.RecruitWeekly)
		g.GET("/monthly", report, h.RecruitMonthly)
		g.GET("/funnel-candidates", report, view, h.RecruitFunnelCandidates)
		g.GET("/time-to-hire", report, h.RecruitTimeToHire)
		g.GET("/interviews", report, h.RecruitInterviews)
		g.GET("/offers", report, h.RecruitOffers)
		g.GET("/sources", report, h.RecruitSources)
		g.GET("/jobs", report, h.RecruitJobs)
		g.GET("/ai-summary/history", report, h.RecruitInsightHistory)

		// The export is one route for every tab: the tab's own permission is checked here, after recruit:report.
		guard := map[string]gin.HandlerFunc{exportHRPerformance: hr, exportFunnelCandidates: view, exportDaily: view}
		g.GET("/export", report, func(c *gin.Context) {
			if check, ok := guard[c.Query("type")]; ok {
				if check(c); c.IsAborted() {
					return
				}
			}
			h.RecruitExport(c)
		})
	}
	r.POST("/reports/recruitment-funnel/ai-summary-stream", scope, report, h.RecruitInsightStream)
}
