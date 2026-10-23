package report

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/dgt-saas/backend/internal/pkg/sse"
)

// InsightRequest is the body of POST /api/reports/recruitment-funnel/ai-summary-stream.
type InsightRequest struct {
	Period string `json:"period" binding:"required"`
	Start  string `json:"start" binding:"required"`
	End    string `json:"end" binding:"required"`
	Force  bool   `json:"force"`
	Lang   string `json:"lang"` // zh (the default) or en: the language the insight is written in
}

// InsightHistoryItem is one version of an insight.
type InsightHistoryItem struct {
	Version           int       `json:"version"`
	Summary           string    `json:"summary"`
	UsedAI            bool      `json:"used_ai"`
	IsCurrent         bool      `json:"is_current"`
	Source            string    `json:"source"` // "ai" or "local_fallback"
	ModelName         *string   `json:"model_name"`
	GeneratedBy       *string   `json:"generated_by"` // the user's name; null for the system
	GeneratedAt       time.Time `json:"generated_at"`
	NumbersUnverified []string  `json:"numbers_unverified"`
}

// InsightHistory is GET /ai-summary/history.
type InsightHistory struct {
	Period string               `json:"period"`
	Lang   string               `json:"lang"`
	Start  string               `json:"start"`
	End    string               `json:"end"`
	Items  []InsightHistoryItem `json:"items"`
}

// insightAllowed says whether the request may see an insight: an insight describes the whole company and is kept for
// everybody to read, so only a request whose recruitment scope is "all" may make or read one (a recruiter who sees
// only their own candidates would otherwise learn about everybody else's through it).
func insightAllowed(c *gin.Context) bool {
	owner, ok := datascope.OwnerFrom(c.Request.Context())
	return ok && owner.Mode == datascope.OwnerAll
}

// RecruitInsightStream handles POST /api/reports/recruitment-funnel/ai-summary-stream: everything that can fail
// with a plain error (the scope, the body, the cool-down, the database) is answered before the stream opens; from
// then on every end is an event.
func (h *Handler) RecruitInsightStream(c *gin.Context) {
	if !insightAllowed(c) {
		response.Error(c, ErrInsightScope)
		return
	}
	var req InsightRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	win, err := parseInsightWindow(req.Period, req.Start, req.End)
	if err != nil {
		response.Error(c, err)
		return
	}
	lang, err := parseInsightLang(req.Lang)
	if err != nil {
		response.Error(c, err)
		return
	}
	audit.Detail(c, "period", req.Period)
	audit.Detail(c, "lang", lang)
	audit.Detail(c, "start", req.Start)
	audit.Detail(c, "force", req.Force)
	plan, err := h.rr.ins.plan(c.Request.Context(), win, lang, req.Force)
	if err != nil {
		response.Error(c, err)
		return
	}
	s := sse.Open(c)
	defer s.Close()
	h.rr.ins.stream(s.Context(), plan, auth.GetUserID(c), func(ev map[string]any) { _ = s.Send(ev) })
}

// RecruitInsightHistory handles GET /api/reports/recruitment/ai-summary/history?period&start&end: every version of
// the period, newest first. It calls no model and takes no lease.
func (h *Handler) RecruitInsightHistory(c *gin.Context) {
	if !insightAllowed(c) {
		response.Error(c, ErrInsightScope)
		return
	}
	for _, p := range []string{"period", "start", "end"} {
		if c.Query(p) == "" {
			response.Error(c, apperrors.Param(p))
			return
		}
	}
	win, err := parseInsightWindow(c.Query("period"), c.Query("start"), c.Query("end"))
	if err != nil {
		response.Error(c, err)
		return
	}
	lang, err := parseInsightLang(c.Query("lang"))
	if err != nil {
		response.Error(c, err)
		return
	}
	versions, err := h.rr.repo.insightHistory(c.Request.Context(), win.key(lang))
	if err != nil {
		response.Error(c, err)
		return
	}
	out := &InsightHistory{Period: win.Period, Lang: lang, Start: win.Start.Format(dateFmt), End: win.End.Format(dateFmt), Items: []InsightHistoryItem{}}
	for i := range versions {
		v := &versions[i]
		by := v.GeneratedFor
		if by == nil {
			by = v.GeneratedBy
		}
		out.Items = append(out.Items, InsightHistoryItem{Version: v.Version, Summary: v.Summary, UsedAI: v.UsedAI, IsCurrent: v.IsCurrent,
			Source: sourceOf(v), ModelName: v.ModelName, GeneratedBy: by, GeneratedAt: v.GeneratedAt, NumbersUnverified: unverifiedNumbers(v.Summary, v.Snapshot)})
	}
	response.OK(c, out)
}
