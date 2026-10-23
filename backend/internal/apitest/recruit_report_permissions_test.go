//go:build integration

package apitest

import (
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Who may read what: every recruitment report needs recruit:report (the one who only views candidates may not, nor
// the one with no recruitment permission, nor anybody who is not signed in), the efficiency table needs
// recruit:report-hr, and what shows names and phone numbers needs recruit:view as well.
func TestRecruitReportPermissions(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	env.Job(t, "J", team)

	type route struct {
		method, path string
		body         any
		extra        string // what it needs beyond recruit:report: "" | "hr" | "view" | "all-scope"
	}
	const base = "/api/reports/recruitment"
	routes := []route{
		{"GET", base + "/overview", nil, ""},
		{"GET", base + "/daily", nil, "view"},
		{"GET", base + "/weekly", nil, ""},
		{"GET", base + "/monthly", nil, ""},
		{"GET", base + "/time-to-hire", nil, ""},
		{"GET", base + "/interviews", nil, ""},
		{"GET", base + "/offers", nil, ""},
		{"GET", base + "/sources", nil, ""},
		{"GET", base + "/jobs", nil, ""},
		{"GET", base + "/hr-performance", nil, "hr"},
		{"GET", base + "/funnel-candidates?stage=intake", nil, "view"},
		{"GET", base + "/export?type=overview&format=csv", nil, ""},
		{"GET", base + "/export?type=hr_performance&format=csv", nil, "hr"},
		{"GET", base + "/export?type=daily&format=csv", nil, "view"},
		{"GET", base + "/export?type=funnel_candidates&stage=intake&format=csv", nil, "view"},
		{"GET", base + "/ai-summary/history?period=weekly&start=2026-06-01&end=2026-06-07", nil, "all-scope"},
		{"POST", "/api/reports/recruitment-funnel/ai-summary-stream", map[string]any{"period": "weekly", "start": "2026-06-01", "end": "2026-06-07"}, "all-scope"},
	}
	people := []struct {
		name string
		who  testutil.Identity
		may  func(extra string) bool
	}{
		{"admin", testutil.Admin, func(string) bool { return true }},
		{"recruit:report with scope all", repAll, func(e string) bool { return e == "" || e == "view" || e == "all-scope" }},
		{"recruit:report, no recruit:view", repNoView, func(e string) bool { return e == "" || e == "all-scope" || e == "hr" && false }},
		{"recruit:report + report-hr + edit", repHR, func(string) bool { return true }},
		{"recruit:view only", repNoRep, func(string) bool { return false }},
		{"the seeded recruit:view role", testutil.User("t-rec-view"), func(string) bool { return false }},
		{"no permission", noPerm, func(string) bool { return false }},
		{"recruiter with the own scope (report)", repOwnA, func(e string) bool { return e == "" || e == "view" }},
		{"department scope (report)", repDept1, func(e string) bool { return e == "" || e == "view" }},
	}
	for _, rt := range routes {
		r := env.Do(t, testutil.Anonymous, rt.method, rt.path, rt.body)
		wantErr(t, r, 401, "UNAUTHORIZED")
		for _, p := range people {
			r := env.Do(t, p.who, rt.method, rt.path, rt.body)
			desc := fmt.Sprintf("%s %s as %s", rt.method, rt.path, p.name)
			switch {
			case p.may(rt.extra):
				if r.Status != 200 {
					t.Errorf("%s: want 200, got %.120s", desc, r)
				}
			case rt.extra == "all-scope" && p.name != "no permission" && p.name != "recruit:view only" && p.name != "the seeded recruit:view role":
				// has recruit:report but not the whole company's data
				if r.Status != 403 || errCode(t, r) != "REPORT_RECRUIT_INSIGHT_SCOPE" {
					t.Errorf("%s: want 403 REPORT_RECRUIT_INSIGHT_SCOPE, got %.120s", desc, r)
				}
			default:
				if r.Status != 403 || errCode(t, r) != "FORBIDDEN" {
					t.Errorf("%s: want 403 FORBIDDEN, got %.120s", desc, r)
				}
			}
		}
	}
}

// The old report routes keep their own permission (report:view): the recruitment reports did not widen or narrow
// them, and the old export still refuses the recruitment type.
func TestRecruitReportsLeaveTheOtherReportsAlone(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	// recruit:report is not report:view
	wantErr(t, env.Do(t, repAll, "GET", "/api/reports/project-summary", nil), 403, "FORBIDDEN")
	wantErr(t, env.Do(t, repHR, "POST", "/api/reports/export", map[string]any{"report_type": "project_summary", "format": "csv"}), 403, "FORBIDDEN")
	// and the old export still has no recruitment type: that report is these endpoints now
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/reports/export", map[string]any{"report_type": "recruitment_funnel", "format": "csv"}), 400, "REPORT_TYPE_INVALID")
	// the home page's recruitment numbers are what they were (company-wide, not limited by the recruitment scope)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/reports/dashboard", nil), 200)
}
