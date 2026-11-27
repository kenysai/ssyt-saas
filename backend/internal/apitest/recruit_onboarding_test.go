//go:build integration

package apitest

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/testutil"
)

const overview = "/api/onboarding-overview"

// bj is the Beijing date n days from today, as YYYY-MM-DD.
func bj(n int) string { return bizdate.Today(time.Now()).AddDate(0, 0, n).Format("2006-01-02") }

type overviewPage struct {
	Items              []map[string]any `json:"items"`
	Total              int              `json:"total"`
	Page               int              `json:"page"`
	PageSize           int              `json:"page_size"`
	TotalCount         int              `json:"total_count"`
	OverdueCount       int              `json:"overdue_count"`
	Within7Count       int              `json:"within7_count"`
	PendingDateCount   int              `json:"pending_date_count"`
	JobOptions         []map[string]any `json:"job_options"`
	ProjectTeamOptions []map[string]any `json:"project_team_options"`
}

func getOverview(t *testing.T, env *testutil.Env, id testutil.Identity, query string) overviewPage {
	t.Helper()
	r := env.Do(t, id, "GET", overview+query, nil)
	want(t, r, 200)
	var p overviewPage
	r.Decode(t, &p)
	return p
}

func itemNames(p overviewPage) []string {
	out := []string{}
	for _, it := range p.Items {
		out = append(out, it["name"].(string))
	}
	return out
}

func sameList(a, b []string) bool { return strings.Join(a, "|") == strings.Join(b, "|") }

// the people of the standard overview: names say when they start
func seedOverview(t *testing.T, env *testutil.Env) {
	t.Helper()
	team := env.ProjectTeam(t, "Team One")
	job := env.Job(t, "Go Developer", team)
	pendingOnboarding(t, env, "Late Larry", "t-rec-a", job, bj(8))     // later
	pendingOnboarding(t, env, "Week Wendy", "t-rec-a", job, bj(7))     // within7 (the last day)
	pendingOnboarding(t, env, "Today Tina", "t-rec-a", job, bj(0))     // within7
	pendingOnboarding(t, env, "Overdue Oscar", "t-rec-a", job, bj(-1)) // overdue
	pendingOnboarding(t, env, "Nodate Nancy", "t-rec-a", job, "")      // an accepted offer without a date
	pendingOnboarding(t, env, "Nooffer Nick", "t-rec-a", 0, "-")       // no offer at all (the status was set by hand)
}

func TestOnboardingOverviewTiersAndFigures(t *testing.T) {
	env := testutil.New(t)
	seedOverview(t, env)
	p := getOverview(t, env, recView, "")
	if p.Total != 6 || p.TotalCount != 6 || p.OverdueCount != 1 || p.Within7Count != 2 || p.PendingDateCount != 2 || p.Page != 1 || p.PageSize != 20 {
		t.Fatalf("figures: %+v", p)
	}
	// by onboarding date, people without one last
	if got := itemNames(p); !sameList(got, []string{"Overdue Oscar", "Today Tina", "Week Wendy", "Late Larry", "Nodate Nancy", "Nooffer Nick"}) {
		t.Fatalf("default order: %v", got)
	}
	byName := map[string]map[string]any{}
	for _, it := range p.Items {
		byName[it["name"].(string)] = it
	}
	for name, w := range map[string]struct {
		risk string
		days any
		date any
	}{
		"Overdue Oscar": {"overdue", float64(-1), bj(-1)},
		"Today Tina":    {"within7", float64(0), bj(0)},
		"Week Wendy":    {"within7", float64(7), bj(7)},
		"Late Larry":    {"later", float64(8), bj(8)},
		"Nodate Nancy":  {"no-date", nil, nil},
		"Nooffer Nick":  {"no-date", nil, nil},
	} {
		it := byName[name]
		if it["risk"] != w.risk || it["days_until_onboard"] != w.days || it["onboard_date"] != w.date {
			t.Errorf("%s: %v", name, it)
		}
	}
	if it := byName["Nooffer Nick"]; it["offer_status"] != nil || it["job_title"] != nil {
		t.Errorf("a person without an offer or vacancy: %v", it)
	}
	if it := byName["Today Tina"]; it["offer_status"] != "已接受" || it["job_title"] != "Go Developer" || it["project_team_name"] != "Team One" || it["owner_name"] != "Test Recruit A" || it["updated_at"] == nil {
		t.Errorf("a full row: %v", it)
	}
	// the exact shape of a row and of the page
	for _, k := range []string{"candidate_id", "name", "job_title", "project_team_name", "offer_status", "onboard_date", "days_until_onboard", "risk", "offer_signed_date", "owner_name", "updated_at"} {
		if _, ok := byName["Today Tina"][k]; !ok {
			t.Errorf("a row lacks %s", k)
		}
	}
	if len(byName["Today Tina"]) != 11 {
		t.Errorf("a row has other fields: %v", byName["Today Tina"])
	}
	if len(p.JobOptions) != 1 || p.JobOptions[0]["name"] != "Go Developer" || len(p.ProjectTeamOptions) != 1 || p.ProjectTeamOptions[0]["name"] != "Team One" {
		t.Errorf("options: %v %v", p.JobOptions, p.ProjectTeamOptions)
	}
	// the figures are of everybody, whatever the filters leave
	f := getOverview(t, env, recView, "?risk=later")
	if f.Total != 1 || f.TotalCount != 6 || f.OverdueCount != 1 || f.Within7Count != 2 || f.PendingDateCount != 2 {
		t.Fatalf("filtered: %+v", f)
	}
}

func TestOnboardingOverviewFiltersAndSorts(t *testing.T) {
	env := testutil.New(t)
	seedOverview(t, env)
	other := env.ProjectTeam(t, "Team Two")
	otherJob := env.Job(t, "Java Developer", other)
	pendingOnboarding(t, env, "Java Jack", "t-rec-a", otherJob, bj(3))

	q := func(v url.Values) string { return "?" + v.Encode() }
	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"keyword in a name", q(url.Values{"keyword": {"tina"}}), []string{"Today Tina"}},
		{"keyword in the job, any case", q(url.Values{"keyword": {"JAVA"}}), []string{"Java Jack"}},
		{"keyword with wildcards is plain text", q(url.Values{"keyword": {"%"}}), []string{}},
		{"overdue", q(url.Values{"risk": {"overdue"}}), []string{"Overdue Oscar"}},
		{"within7", q(url.Values{"risk": {"within7"}}), []string{"Today Tina", "Java Jack", "Week Wendy"}},
		{"later", q(url.Values{"risk": {"later"}}), []string{"Late Larry"}},
		{"no-date", q(url.Values{"risk": {"no-date"}}), []string{"Nodate Nancy", "Nooffer Nick"}},
		{"all", q(url.Values{"risk": {"all"}}), []string{"Overdue Oscar", "Today Tina", "Java Jack", "Week Wendy", "Late Larry", "Nodate Nancy", "Nooffer Nick"}},
		{"from a date: people without one are out", q(url.Values{"date_from": {bj(3)}}), []string{"Java Jack", "Week Wendy", "Late Larry"}},
		{"to a date", q(url.Values{"date_to": {bj(0)}}), []string{"Overdue Oscar", "Today Tina"}},
		{"a range", q(url.Values{"date_from": {bj(0)}, "date_to": {bj(3)}}), []string{"Today Tina", "Java Jack"}},
		{"a vacancy", "?job_id=" + itoa(otherJob), []string{"Java Jack"}},
		{"a team", "?project_team_id=" + itoa(other), []string{"Java Jack"}},
		{"date descending, no date last", "?sort=date_desc", []string{"Late Larry", "Week Wendy", "Java Jack", "Today Tina", "Overdue Oscar", "Nodate Nancy", "Nooffer Nick"}},
		{"date ascending", "?sort=date_asc", []string{"Overdue Oscar", "Today Tina", "Java Jack", "Week Wendy", "Late Larry", "Nodate Nancy", "Nooffer Nick"}},
	}
	for _, c := range cases {
		if got := itemNames(getOverview(t, env, recView, c.query)); !sameList(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}

	// the other sorts, on the dates the offers were signed and when the candidates changed
	env.Exec(t, `UPDATE offers SET candidate_decided_at = '2026-10-10 03:00+00' WHERE candidate_id = (SELECT id FROM candidates WHERE name = 'Late Larry')`)
	env.Exec(t, `UPDATE offers SET candidate_decided_at = '2026-10-12 03:00+00' WHERE candidate_id = (SELECT id FROM candidates WHERE name = 'Today Tina')`)
	if got := itemNames(getOverview(t, env, recView, "?sort=offer_signed_asc")); !sameList(got[:2], []string{"Late Larry", "Today Tina"}) {
		t.Errorf("offer_signed_asc: %v", got)
	}
	if got := itemNames(getOverview(t, env, recView, "?sort=offer_signed_desc")); !sameList(got[:2], []string{"Today Tina", "Late Larry"}) {
		t.Errorf("offer_signed_desc: %v", got)
	}
	env.Exec(t, `UPDATE candidates SET updated_at = '2026-01-01' WHERE name = 'Java Jack'`)
	env.Exec(t, `UPDATE candidates SET updated_at = '2030-01-01' WHERE name = 'Nooffer Nick'`)
	if got := itemNames(getOverview(t, env, recView, "?sort=updated_asc")); got[0] != "Java Jack" {
		t.Errorf("updated_asc: %v", got)
	}
	if got := itemNames(getOverview(t, env, recView, "?sort=updated_desc")); got[0] != "Nooffer Nick" {
		t.Errorf("updated_desc: %v", got)
	}
}

func TestOnboardingOverviewPaging(t *testing.T) {
	env := testutil.New(t)
	for i := 0; i < 7; i++ {
		pendingOnboarding(t, env, "Person "+itoa(i), "t-rec-a", 0, bj(i+1))
	}
	p := getOverview(t, env, recView, "?page_size=3&page=3")
	if p.Total != 7 || p.Page != 3 || p.PageSize != 3 || len(p.Items) != 1 || p.Items[0]["name"] != "Person 6" {
		t.Fatalf("page 3 of 3: %+v", p)
	}
	if p := getOverview(t, env, recView, "?page_size=3&page=9"); len(p.Items) != 0 || p.Total != 7 {
		t.Fatalf("past the end: %+v", p)
	}
	if p := getOverview(t, env, recView, "?page_size=1000"); p.PageSize != 200 {
		t.Fatalf("page size is capped at 200: %d", p.PageSize)
	}
	if p := getOverview(t, env, recView, "?page_size=0"); p.PageSize != 20 {
		t.Fatalf("page size defaults to 20: %d", p.PageSize)
	}
}

func TestOnboardingOverviewRefusals(t *testing.T) {
	env := testutil.New(t)
	seedOverview(t, env)
	for _, c := range []struct {
		query, code, field string
	}{
		{"?risk=soon", "RECRUIT_FIELD_INVALID", "risk"},
		{"?sort=name", "RECRUIT_FIELD_INVALID", "sort"},
		{"?date_from=tomorrow", "RECRUIT_FIELD_INVALID", "date_from"},
		{"?date_to=2026-02-30", "RECRUIT_FIELD_INVALID", "date_to"},
		{"?page=0", "RECRUIT_FIELD_INVALID", "page"},
		{"?page=-1", "RECRUIT_FIELD_INVALID", "page"},
		{"?page=9999999", "RECRUIT_FIELD_INVALID", "page"},
		{"?page=x", "REQUEST_PARAM_INVALID", ""},
		{"?page_size=x", "REQUEST_PARAM_INVALID", ""},
		{"?job_id=x", "REQUEST_PARAM_INVALID", ""},
		{"?project_team_id=x", "REQUEST_PARAM_INVALID", ""},
	} {
		r := env.Do(t, recView, "GET", overview+c.query, nil)
		wantErr(t, r, 400, c.code)
		if c.field != "" && errDetails(t, r)["field"] != c.field {
			t.Errorf("%s: details %v", c.query, errDetails(t, r))
		}
	}
}

// The overview reads the latest accepted offer of each person, and only people who are 待入职, alive and in the pipeline.
func TestOnboardingOverviewWhoIsListed(t *testing.T) {
	env := testutil.New(t)
	// two accepted offers: the one with the highest id counts, even when it was created earlier
	cand := pendingOnboarding(t, env, "Two Offers", "t-rec-a", 0, "-")
	acceptedOffer(t, env, cand, bj(30), "")
	newest := acceptedOffer(t, env, cand, bj(2), "")
	env.Exec(t, `UPDATE offers SET created_at = created_at - interval '10 days' WHERE id = $1`, newest)
	// later offers that are not accepted do not count
	env.Exec(t, `INSERT INTO offers (candidate_id, status, company_id, company_snapshot, created_by_user_id, onboard_date)
		VALUES ($1, '已拒绝', $2, '{}'::jsonb, 't-rec-a', $3), ($1, '已发出', $2, '{}'::jsonb, 't-rec-a', $3)`, cand, env.DefaultCompanyID(t), bj(90))

	// not listed
	pendingOnboarding(t, env, "In The Pool", "t-rec-a", 0, bj(1))
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserved_at = now() WHERE name = 'In The Pool'`)
	pendingOnboarding(t, env, "In The Trash", "t-rec-a", 0, bj(1))
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE name = 'In The Trash'`)
	for _, status := range []string{"待审", "待约面", "面试中", "待录用", "已入职", "淘汰"} {
		c := env.Candidate(t, "Status "+status, 0, "t-rec-a")
		if status == "淘汰" {
			env.Exec(t, `UPDATE candidates SET current_status = $2, rejection_reason = 'x', rejected_at = now() WHERE id = $1`, c, status)
		} else {
			env.Exec(t, `UPDATE candidates SET current_status = $2 WHERE id = $1`, c, status)
		}
		acceptedOffer(t, env, c, bj(1), "")
	}

	p := getOverview(t, env, recView, "")
	if p.TotalCount != 1 || len(p.Items) != 1 || p.Items[0]["name"] != "Two Offers" || p.Items[0]["onboard_date"] != bj(2) {
		t.Fatalf("overview: %+v", p)
	}
}

// Signing times are shown as Beijing dates: 17:00 UTC is already tomorrow there.
func TestOnboardingOverviewOfferDateIsBeijing(t *testing.T) {
	env := testutil.New(t)
	cand := pendingOnboarding(t, env, "Signed Late", "t-rec-a", 0, "-")
	acceptedOffer(t, env, cand, bj(5), "2026-10-20 17:00:00+00")
	hr := pendingOnboarding(t, env, "Marked By HR", "t-rec-a", 0, bj(5)) // no signing time
	_ = hr
	p := getOverview(t, env, recView, "?sort=offer_signed_asc")
	got := map[string]any{}
	for _, it := range p.Items {
		got[it["name"].(string)] = it["offer_signed_date"]
	}
	if got["Signed Late"] != "2026-10-21" || got["Marked By HR"] != nil {
		t.Fatalf("offer_signed_date: %v", got)
	}
	if itemNames(p)[0] != "Signed Late" {
		t.Fatalf("a signed offer sorts before an unsigned one: %v", itemNames(p))
	}
}

// What the recruitment data scope allows, nothing else.
func TestOnboardingOverviewFollowsTheDataScope(t *testing.T) {
	env := testutil.New(t)
	pendingOnboarding(t, env, "Mine", "t-rec-a", 0, bj(1))
	pendingOnboarding(t, env, "Theirs", "t-rec-b", 0, bj(1))
	pendingOnboarding(t, env, "Nobody's", "", 0, bj(1))

	if got := itemNames(getOverview(t, env, recA, "?sort=updated_asc")); len(got) != 1 || got[0] != "Mine" {
		t.Errorf("scope own: %v", got)
	}
	if p := getOverview(t, env, recA, ""); p.TotalCount != 1 {
		t.Errorf("the figures count only what the scope allows: %+v", p)
	}
	if got := getOverview(t, env, recB, ""); len(got.Items) != 1 || got.Items[0]["name"] != "Theirs" {
		t.Errorf("scope own, the other recruiter: %v", itemNames(got))
	}
	if p := getOverview(t, env, recView, ""); p.Total != 3 { // scope all
		t.Errorf("scope all: %v", itemNames(p))
	}
	if p := getOverview(t, env, testutil.Admin, ""); p.Total != 3 {
		t.Errorf("admin: %v", itemNames(p))
	}
	// the filter options do not tell what is out of scope either
	team := env.ProjectTeam(t, "Hidden Team")
	hiddenJob := env.Job(t, "Hidden Job", team)
	pendingOnboarding(t, env, "Hidden Person", "t-rec-b", hiddenJob, bj(1))
	if p := getOverview(t, env, recA, ""); len(p.JobOptions) != 0 || len(p.ProjectTeamOptions) != 0 {
		t.Errorf("options leak: %+v", p)
	}
	// department scope: what my departments' members entered
	dept := env.Department(t, "Recruiting", 0)
	boss := env.CreateUser(t, "t-boss", env.Employee(t, "Boss", dept), "t_rec_dept")
	env.Exec(t, `UPDATE users SET employee_id = $1 WHERE id = 't-rec-b'`, env.Employee(t, "Member B", dept))
	got := itemNames(getOverview(t, env, boss, ""))
	if len(got) != 2 || !(strings.Contains(strings.Join(got, ","), "Theirs") && strings.Contains(strings.Join(got, ","), "Hidden Person")) {
		t.Errorf("scope department: %v", got)
	}
	// permission
	want(t, env.Do(t, testutil.Anonymous, "GET", overview, nil), 401)
	want(t, env.Do(t, noPerm, "GET", overview, nil), 403)
}

// Through the whole chain: a candidate who accepts through the link, and one HR marks, show up.
func TestOnboardingOverviewAfterAcceptance(t *testing.T) {
	env := testutil.New(t)
	cand, _, token := linkedOffer(t, env, phoneA)
	if p := getOverview(t, env, recView, ""); p.TotalCount != 0 {
		t.Fatalf("nobody is pending yet: %+v", p)
	}
	want(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}), 200)
	p := getOverview(t, env, recView, "")
	if p.TotalCount != 1 || p.Items[0]["candidate_id"] != float64(cand) || p.Items[0]["offer_status"] != "已接受" || p.Items[0]["risk"] != "no-date" ||
		p.Items[0]["offer_signed_date"] != bj(0) {
		t.Fatalf("after accepting: %+v", p)
	}
	hr := newCandidate(t, env, recA, "HR Marked", "13700000077", nil)
	oid := draftOffer(t, env, recA, hr, map[string]any{"onboard_date": bj(10)})
	want(t, env.Do(t, recA, "POST", opath(hr, oid, "/send"), nil), 200)
	want(t, env.Do(t, recA, "POST", opath(hr, oid, "/accept"), nil), 200)
	p = getOverview(t, env, recView, "?keyword=HR")
	if len(p.Items) != 1 || p.Items[0]["onboard_date"] != bj(10) || p.Items[0]["risk"] != "later" || p.Items[0]["offer_signed_date"] != nil {
		t.Fatalf("after HR accepted: %+v", p)
	}
}
