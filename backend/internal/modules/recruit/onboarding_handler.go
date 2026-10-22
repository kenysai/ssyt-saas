package recruit

import (
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// OnboardingOverview handles GET /api/onboarding-overview.
func (h *Handler) OnboardingOverview(c *gin.Context) {
	f := &OnboardingFilter{
		Page: 1, Keyword: c.Query("keyword"), Risk: c.Query("risk"), Sort: c.Query("sort"),
	}
	var err error
	if f.DateFrom, err = parseOnboardingDate("date_from", c.Query("date_from")); err != nil {
		fail(c, err)
		return
	}
	if f.DateTo, err = parseOnboardingDate("date_to", c.Query("date_to")); err != nil {
		fail(c, err)
		return
	}
	for _, in := range []struct {
		name string
		dst  *int
	}{{"job_id", &f.JobID}, {"project_team_id", &f.ProjectTeamID}, {"page", &f.Page}, {"page_size", &f.PageSize}} {
		n, set, ok := queryInt(c, in.name)
		if !ok {
			return
		}
		if set {
			*in.dst = n
		}
	}
	page, err := h.service.OnboardingOverview(c.Request.Context(), f)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, page)
}
