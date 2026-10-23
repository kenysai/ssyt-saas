//go:build integration

package apitest

import (
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Bad input is answered with 400 and a stable code (and the name of the parameter), for every parameter of every
// report: never a 500, never a silently different report.
func TestReportParametersAreValidated(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	const (
		date   = "REPORT_RECRUIT_DATE_INVALID"
		order  = "REPORT_RECRUIT_RANGE_ORDER"
		long   = "REPORT_RECRUIT_RANGE_TOO_LONG"
		month  = "REPORT_RECRUIT_MONTH_INVALID"
		number = "REPORT_RECRUIT_NUMBER_OUT_OF_RANGE"
		param  = "REQUEST_PARAM_INVALID"
	)
	cases := []struct {
		path, code, name string // the parameter the error names ("" = none)
	}{
		// dates
		{"/overview?date_from=2026-6-1", date, "date_from"},
		{"/overview?date_to=tomorrow", date, "date_to"},
		{"/overview?date_from=2026-02-30", date, "date_from"},
		{"/overview?date_from=2026-06-08&date_to=2026-06-01", order, ""},
		{"/overview?date_from=2025-01-01&date_to=2026-01-02", long, ""},
		{"/daily?day=2026-13-01", date, "day"},
		{"/daily?day=yesterday", date, "day"},
		{"/weekly?week_start=monday", date, "week_start"},
		{"/weekly?week_start=2026-6-1", date, "week_start"},
		{"/monthly?month=2026-13", month, ""},
		{"/monthly?month=2026-6", month, ""},
		{"/monthly?month=2026-06-01", month, ""},
		{"/funnel-candidates?stage=intake&date_from=x", date, "date_from"},
		{"/time-to-hire?date_from=2025-01-01&date_to=2026-01-02", long, ""},
		{"/interviews?date_from=2026-06-08&date_to=2026-06-01", order, ""},
		{"/offers?date_to=2026-02-30", date, "date_to"},
		{"/sources?date_from=nope", date, "date_from"},
		{"/jobs?date_from=nope", date, "date_from"},
		// numbers
		{"/hr-performance?days=0", number, "days"},
		{"/hr-performance?days=3651", number, "days"},
		{"/hr-performance?days=abc", param, "days"},
		{"/hr-performance?stale_days=0", number, "stale_days"},
		{"/hr-performance?stale_days=366", number, "stale_days"},
		{"/hr-performance?stale_days=1.5", param, "stale_days"},
		{"/jobs?stale_days=0", number, "stale_days"},
		{"/jobs?stale_days=400", number, "stale_days"},
		{"/jobs?project_team_id=abc", param, "project_team_id"},
		{"/jobs?project_team_id=-1", number, "project_team_id"},
		{"/funnel-candidates?stage=intake&page=abc", param, "page"},
		{"/funnel-candidates?stage=intake&page_size=x", param, "page_size"},
		// options
		{"/funnel-candidates", param, "stage"},
		{"/funnel-candidates?stage=offer-sent", param, "stage"},
		{"/funnel-candidates?stage=Intake", param, "stage"},
		{"/funnel-candidates?stage=intake&loss=maybe", param, "loss"},
		{"/time-to-hire?group_by=round", param, "group_by"},
		{"/time-to-hire?group_by=interviewer", param, "group_by"},
		{"/interviews?group_by=none", param, "group_by"},
		{"/interviews?group_by=Round", param, "group_by"},
		{"/interviews?group_by=1%3BDROP%20TABLE%20candidates", param, "group_by"},
		{"/offers?group_by=round", param, "group_by"},
		{"/jobs?status=open", param, "status"},
		{"/jobs?status=", "", ""}, // empty is the default, not an error
	}
	for _, c := range cases {
		r := env.Do(t, testutil.Admin, "GET", "/api/reports/recruitment"+c.path, nil)
		if c.code == "" {
			want(t, r, 200)
			continue
		}
		wantErr(t, r, 400, c.code)
		if c.name != "" && errDetails(t, r)["param"] != c.name {
			t.Errorf("%s: names %v, want %s", c.path, errDetails(t, r), c.name)
		}
		if c.code == number && (errDetails(t, r)["min"] == nil || errDetails(t, r)["max"] == nil) {
			t.Errorf("%s: a range error carries its limits: %v", c.path, errDetails(t, r))
		}
	}
	// the limits themselves are fine
	for _, path := range []string{"/hr-performance?days=1&stale_days=1", "/hr-performance?days=3650&stale_days=365", "/jobs?stale_days=365&project_team_id=0",
		"/overview?date_from=2025-01-01&date_to=2026-01-01", fmt.Sprintf("/funnel-candidates?stage=intake&page_size=%d", 100)} {
		want(t, env.Do(t, testutil.Admin, "GET", "/api/reports/recruitment"+path, nil), 200)
	}
}
