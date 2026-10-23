package report

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/response"
)

const (
	xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	csvType  = "text/csv; charset=utf-8"
)

// RecruitExport handles GET /api/reports/recruitment/export?type&format&<the parameters of that tab>. The file is
// the answer (an attachment); nothing is stored. The permission of the tab was checked by the route.
func (h *Handler) RecruitExport(c *gin.Context) {
	typ := c.Query("type")
	if !validExportType(typ) {
		response.Error(c, ErrUnknownReportType)
		return
	}
	format := c.DefaultQuery("format", "xlsx")
	if format != "xlsx" && format != "csv" {
		response.Error(c, ErrUnsupportedFormat)
		return
	}
	table, ok := h.exportTable(c, typ)
	if !ok {
		return
	}
	table = safeTable(table)
	var data []byte
	var err error
	contentType, ext := xlsxType, "xlsx"
	if format == "csv" {
		contentType, ext = csvType, "csv"
		data, err = BuildCSV(table)
	} else {
		data, err = BuildXLSX(table)
	}
	if err != nil {
		response.Error(c, err)
		return
	}
	name := fmt.Sprintf("recruit-%s-%s.%s", typ, bizdate.Today(time.Now()).Format("20060102"), ext)
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, contentType, data)
}

// exportTable reads the tab's own parameters, builds its report (through the cache like the screen) and returns the
// table; ok is false when an answer was written.
func (h *Handler) exportTable(c *gin.Context, typ string) (Table, bool) {
	ctx := c.Request.Context()
	fresh := recruitFresh(c)
	fail := func(err error) (Table, bool) {
		response.Error(c, err)
		return Table{}, false
	}
	switch typ {
	case exportOverview, exportTeamPerformance:
		rng, ok := rangeQuery(c)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Overview(ctx, rng, fresh)
		if err != nil {
			return fail(err)
		}
		if typ == exportTeamPerformance {
			return TeamPerformanceTable(v.TeamPerformance), true
		}
		return OverviewTable(v), true
	case exportHRPerformance:
		days, stale, ok := hrWindow(c)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.HRPerformance(ctx, days, stale, fresh)
		if err != nil {
			return fail(err)
		}
		return HRPerformanceTable(v), true
	case exportDaily:
		day, ok := h.dayQuery(c, "day")
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Daily(ctx, day, fresh)
		if err != nil {
			return fail(err)
		}
		return DailyTable(v), true
	case exportWeekly:
		day, ok := h.dayQuery(c, "week_start")
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Weekly(ctx, day, fresh)
		if err != nil {
			return fail(err)
		}
		return WeeklyTable(v), true
	case exportMonthly:
		m, ok := h.monthQuery(c)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Monthly(ctx, m, fresh)
		if err != nil {
			return fail(err)
		}
		return MonthlyTable(v), true
	case exportFunnelCds:
		q, ok := readFunnelQuery(c)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.FunnelCandidates(ctx, q.stage, q.loss, q.rng, 1, exportMaxRows, fresh)
		if err != nil {
			return fail(err)
		}
		return FunnelCandidatesTable(v), true
	case exportTimeToHire:
		rng, ok := h.analysisRange(c)
		if !ok {
			return Table{}, false
		}
		group, ok := oneOf(c, "group_by", GroupNone, GroupNone, GroupJob, GroupTeam)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.TimeToHire(ctx, rng, group, fresh)
		if err != nil {
			return fail(err)
		}
		return TimeToHireTable(v), true
	case exportInterviews:
		rng, ok := h.analysisRange(c)
		if !ok {
			return Table{}, false
		}
		group, ok := oneOf(c, "group_by", GroupRound, GroupRound, GroupJob, GroupTeam, GroupInterviewer)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Interviews(ctx, rng, group, fresh)
		if err != nil {
			return fail(err)
		}
		return InterviewsTable(v), true
	case exportOffers:
		rng, ok := h.analysisRange(c)
		if !ok {
			return Table{}, false
		}
		group, ok := oneOf(c, "group_by", GroupNone, GroupNone, GroupJob, GroupTeam)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Offers(ctx, rng, group, fresh)
		if err != nil {
			return fail(err)
		}
		return OffersTable(v), true
	case exportSources:
		rng, ok := h.analysisRange(c)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Sources(ctx, rng, fresh)
		if err != nil {
			return fail(err)
		}
		return SourcesTable(v), true
	case exportJobs:
		q, ok := h.readJobsQuery(c)
		if !ok {
			return Table{}, false
		}
		v, err := h.rr.Jobs(ctx, q.rng, q.status, q.teamID, q.staleDays, fresh)
		if err != nil {
			return fail(err)
		}
		return JobsTable(v), true
	}
	return fail(ErrUnknownReportType)
}
