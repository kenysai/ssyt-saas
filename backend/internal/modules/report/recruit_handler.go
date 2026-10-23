package report

import (
	"time"

	"github.com/gin-gonic/gin"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
)

// The handlers of the recruitment reports are thin: they read and check the query, call RecruitReports and answer.
// What each figure counts is in the repository, what is cached for how long in the service.

// recruitFresh is the "refresh" button: recompute instead of reading the cache.
func recruitFresh(c *gin.Context) bool { return c.Query("fresh") == "1" }

// oneOf checks an option against the allowed values; "" is the default.
func oneOf(c *gin.Context, param, def string, allowed ...string) (string, bool) {
	v := c.Query(param)
	if v == "" {
		return def, true
	}
	for _, a := range allowed {
		if v == a {
			return v, true
		}
	}
	response.Error(c, apperrors.Param(param))
	return "", false
}

// boolQuery reads a true/false parameter.
func boolQuery(c *gin.Context, param string) (bool, bool) {
	switch c.Query(param) {
	case "", "false", "0":
		return false, true
	case "true", "1":
		return true, true
	}
	response.Error(c, apperrors.Param(param))
	return false, false
}

// rangeQuery reads date_from and date_to (either may be missing).
func rangeQuery(c *gin.Context) (dayRange, bool) {
	r, err := parseRange(c.Query("date_from"), c.Query("date_to"))
	if err != nil {
		response.Error(c, err)
		return r, false
	}
	return r, true
}

// analysisRange is rangeQuery for the analysis tab: no dates means the last 30 days.
func (h *Handler) analysisRange(c *gin.Context) (dayRange, bool) {
	r, err := parseRangeDefault(c.Query("date_from"), c.Query("date_to"), h.rr.today())
	if err != nil {
		response.Error(c, err)
		return r, false
	}
	return r, true
}

// answer writes the report, or the error.
func answer[T any](c *gin.Context, v *T, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, v)
}

// RecruitOverview handles GET /api/reports/recruitment/overview?date_from&date_to&fresh.
func (h *Handler) RecruitOverview(c *gin.Context) {
	rng, ok := rangeQuery(c)
	if !ok {
		return
	}
	v, err := h.rr.Overview(c.Request.Context(), rng, recruitFresh(c))
	answer(c, v, err)
}

// hrWindow reads days and stale_days of the efficiency table.
func hrWindow(c *gin.Context) (days, staleDays int, ok bool) {
	var good bool
	if days, good = intQuery(c, "days", 30); !good {
		return
	}
	if staleDays, good = intQuery(c, "stale_days", defaultStaleDays); !good {
		return
	}
	if err := apperrors.FirstErr(intParam("days", days, 1, 3650), intParam("stale_days", staleDays, 1, maxStaleDays)); err != nil {
		response.Error(c, err)
		return
	}
	return days, staleDays, true
}

// RecruitHRPerformance handles GET /api/reports/recruitment/hr-performance?days&stale_days&fresh.
func (h *Handler) RecruitHRPerformance(c *gin.Context) {
	days, stale, ok := hrWindow(c)
	if !ok {
		return
	}
	v, err := h.rr.HRPerformance(c.Request.Context(), days, stale, recruitFresh(c))
	answer(c, v, err)
}

// dayQuery reads a day parameter; the default is today in Beijing.
func (h *Handler) dayQuery(c *gin.Context, param string) (time.Time, bool) {
	v := c.Query(param)
	if v == "" {
		return h.rr.today(), true
	}
	d, err := parseDay(param, v)
	if err != nil {
		response.Error(c, err)
		return d, false
	}
	return d, true
}

// RecruitDaily handles GET /api/reports/recruitment/daily?day&fresh.
func (h *Handler) RecruitDaily(c *gin.Context) {
	day, ok := h.dayQuery(c, "day")
	if !ok {
		return
	}
	v, err := h.rr.Daily(c.Request.Context(), day, recruitFresh(c))
	answer(c, v, err)
}

// RecruitWeekly handles GET /api/reports/recruitment/weekly?week_start&fresh. Any day of the week will do: the
// week is the Monday-to-Sunday one it is in, and the answer says which.
func (h *Handler) RecruitWeekly(c *gin.Context) {
	day, ok := h.dayQuery(c, "week_start")
	if !ok {
		return
	}
	v, err := h.rr.Weekly(c.Request.Context(), day, recruitFresh(c))
	answer(c, v, err)
}

// monthQuery reads a YYYY-MM parameter; the default is this month in Beijing.
func (h *Handler) monthQuery(c *gin.Context) (time.Time, bool) {
	v := c.Query("month")
	if v == "" {
		t := h.rr.today()
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), true
	}
	m, err := parseMonth(v)
	if err != nil {
		response.Error(c, err)
		return m, false
	}
	return m, true
}

// RecruitMonthly handles GET /api/reports/recruitment/monthly?month&fresh.
func (h *Handler) RecruitMonthly(c *gin.Context) {
	m, ok := h.monthQuery(c)
	if !ok {
		return
	}
	v, err := h.rr.Monthly(c.Request.Context(), m, recruitFresh(c))
	answer(c, v, err)
}

// funnelQuery is the query of the list behind a funnel bar.
type funnelQuery struct {
	stage          string
	loss           bool
	rng            dayRange
	page, pageSize int
}

func readFunnelQuery(c *gin.Context) (q funnelQuery, ok bool) {
	var good bool
	if q.stage, good = oneOf(c, "stage", "", funnelStages...); !good {
		return
	}
	if q.stage == "" {
		response.Error(c, apperrors.Param("stage"))
		return
	}
	if q.loss, good = boolQuery(c, "loss"); !good {
		return
	}
	if q.rng, good = rangeQuery(c); !good {
		return
	}
	if q.page, q.pageSize, good = pageParams(c); !good {
		return
	}
	return q, true
}

// RecruitFunnelCandidates handles GET /api/reports/recruitment/funnel-candidates?stage&loss&date_from&date_to&page&page_size.
func (h *Handler) RecruitFunnelCandidates(c *gin.Context) {
	q, ok := readFunnelQuery(c)
	if !ok {
		return
	}
	v, err := h.rr.FunnelCandidates(c.Request.Context(), q.stage, q.loss, q.rng, q.page, q.pageSize, recruitFresh(c))
	answer(c, v, err)
}

// RecruitTimeToHire handles GET /api/reports/recruitment/time-to-hire?date_from&date_to&group_by=none|job|team.
func (h *Handler) RecruitTimeToHire(c *gin.Context) {
	rng, ok := h.analysisRange(c)
	if !ok {
		return
	}
	group, ok := oneOf(c, "group_by", GroupNone, GroupNone, GroupJob, GroupTeam)
	if !ok {
		return
	}
	v, err := h.rr.TimeToHire(c.Request.Context(), rng, group, recruitFresh(c))
	answer(c, v, err)
}

// RecruitInterviews handles GET /api/reports/recruitment/interviews?date_from&date_to&group_by=round|job|team|interviewer.
func (h *Handler) RecruitInterviews(c *gin.Context) {
	rng, ok := h.analysisRange(c)
	if !ok {
		return
	}
	group, ok := oneOf(c, "group_by", GroupRound, GroupRound, GroupJob, GroupTeam, GroupInterviewer)
	if !ok {
		return
	}
	v, err := h.rr.Interviews(c.Request.Context(), rng, group, recruitFresh(c))
	answer(c, v, err)
}

// RecruitOffers handles GET /api/reports/recruitment/offers?date_from&date_to&group_by=none|job|team.
func (h *Handler) RecruitOffers(c *gin.Context) {
	rng, ok := h.analysisRange(c)
	if !ok {
		return
	}
	group, ok := oneOf(c, "group_by", GroupNone, GroupNone, GroupJob, GroupTeam)
	if !ok {
		return
	}
	v, err := h.rr.Offers(c.Request.Context(), rng, group, recruitFresh(c))
	answer(c, v, err)
}

// RecruitSources handles GET /api/reports/recruitment/sources?date_from&date_to.
func (h *Handler) RecruitSources(c *gin.Context) {
	rng, ok := h.analysisRange(c)
	if !ok {
		return
	}
	v, err := h.rr.Sources(c.Request.Context(), rng, recruitFresh(c))
	answer(c, v, err)
}

// jobsQuery is the query of the job view.
type jobsQuery struct {
	rng               dayRange
	status            string
	teamID, staleDays int
}

func (h *Handler) readJobsQuery(c *gin.Context) (q jobsQuery, ok bool) {
	var good bool
	if q.rng, good = h.analysisRange(c); !good {
		return
	}
	if q.status, good = oneOf(c, "status", "招聘中", "招聘中", "已结束", "all"); !good {
		return
	}
	if q.teamID, good = intQuery(c, "project_team_id", 0); !good {
		return
	}
	if q.staleDays, good = intQuery(c, "stale_days", defaultStaleDays); !good {
		return
	}
	if err := apperrors.FirstErr(intParam("stale_days", q.staleDays, 1, maxStaleDays), intParam("project_team_id", q.teamID, 0, 1<<31-1)); err != nil {
		response.Error(c, err)
		return
	}
	return q, true
}

// RecruitJobs handles GET /api/reports/recruitment/jobs?date_from&date_to&status&project_team_id&stale_days.
func (h *Handler) RecruitJobs(c *gin.Context) {
	q, ok := h.readJobsQuery(c)
	if !ok {
		return
	}
	v, err := h.rr.Jobs(c.Request.Context(), q.rng, q.status, q.teamID, q.staleDays, recruitFresh(c))
	answer(c, v, err)
}
