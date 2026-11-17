//go:build integration

package apitest

import (
	"sort"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func candidateNames(t *testing.T, page any) []string {
	t.Helper()
	var out []string
	for _, it := range dig(t, page, "items").([]any) {
		out = append(out, it.(map[string]any)["name"].(string))
	}
	sort.Strings(out)
	return out
}

// The list behind a funnel bar takes its condition from the same function as the funnel's count, so the number on
// the bar and the people in the list are the same people.
func TestFunnelCandidatesMatchFunnelCounts(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	funnelFixture(t, env, "t-rep-own-a")
	ov := repGet(t, env, testutil.Admin, "/overview")
	counts := funnelCounts(t, ov, "funnel")

	reached := map[string][]string{
		"intake":    {"acceptedThenRejected", "declined", "handHired", "hired", "interviewing", "pendingOffer", "pendingOnboard", "rejectedPlain", "review", "shortlisted"},
		"interview": {"acceptedThenRejected", "declined", "hired", "interviewing", "pendingOffer", "pendingOnboard"},
		"offer":     {"acceptedThenRejected", "declined", "handHired", "hired", "pendingOffer", "pendingOnboard"},
		"onboarded": {"handHired", "hired"},
	}
	for i, stage := range []string{"intake", "interview", "offer", "onboarded"} {
		page := repGet(t, env, testutil.Admin, "/funnel-candidates?stage="+stage)
		if int(num(t, page, "total")) != counts[i] {
			t.Errorf("%s: the list has %v people, the funnel says %d", stage, page["total"], counts[i])
		}
		if got := candidateNames(t, page); strings.Join(got, ",") != strings.Join(reached[stage], ",") {
			t.Errorf("%s reached: %v, want %v", stage, got, reached[stage])
		}
	}

	// the people lost on the way to a level: interview: never interviewed; offer: interviewed, never at the offer
	// level; onboarded: at the offer level, never onboarded. Where the funnel's "lost" (the difference of two
	// counts) and the list disagree, the list is the truth: here the offer level has as many people as the
	// interview level (somebody was moved there by hand), so the difference is 0 while one person was lost.
	lost := map[string][]string{
		"interview": {"handHired", "rejectedPlain", "review", "shortlisted"},
		"offer":     {"interviewing"},
		"onboarded": {"acceptedThenRejected", "declined", "pendingOffer", "pendingOnboard"},
	}
	for stage, names := range lost {
		page := repGet(t, env, testutil.Admin, "/funnel-candidates?loss=true&stage="+stage)
		if got := candidateNames(t, page); strings.Join(got, ",") != strings.Join(names, ",") {
			t.Errorf("%s lost: %v, want %v", stage, got, names)
		}
	}
	for i, stage := range []string{"interview", "onboarded"} {
		idx := []int{1, 3}[i]
		page := repGet(t, env, testutil.Admin, "/funnel-candidates?loss=true&stage="+stage)
		if want := int(num(t, ov, "funnel."+itoa(idx)+".lost")); int(num(t, page, "total")) != want {
			t.Errorf("%s: lost %d in the funnel, %v in the list (they agree when the levels are in order)", stage, want, page["total"])
		}
	}
	if page := repGet(t, env, testutil.Admin, "/funnel-candidates?loss=true&stage=intake"); num(t, page, "total") != 0 || len(dig(t, page, "items").([]any)) != 0 {
		t.Errorf("nobody is lost before the first level: %s", jsonOf(page))
	}

	// a row
	page := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=onboarded")
	row := dig(t, page, "items.0").(map[string]any)
	for _, k := range []string{"candidate_id", "name", "phone", "current_status", "job_title", "base_city"} {
		if _, ok := row[k]; !ok {
			t.Errorf("a row lacks %s: %v", k, row)
		}
	}
	if row["job_title"] != "Go Engineer" || row["current_status"] != "已入职" {
		t.Errorf("row: %v", row)
	}
}

// The list behind a bar words the candidate's Base地 the way every other screen does: the dictionary's name when
// the row carries a code ("浙江 / 杭州" for a city, "香港" for a province), else the city that was typed.
func TestFunnelCandidatesWordTheBaseCity(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	mk := func(name, sql string) int {
		id := repCand(t, env, candSpec{Name: name, Job: job, By: "t-rep-own-a"})
		if sql != "" {
			env.Exec(t, sql, id)
		}
		return id
	}
	mk("Coded", `UPDATE candidates SET district_code = '330100', base_city = NULL WHERE id = $1`)
	mk("Province", `UPDATE candidates SET district_code = '810000', base_city = NULL WHERE id = $1`)
	mk("Typed", `UPDATE candidates SET base_city = '伦敦' WHERE id = $1`)
	mk("None", `UPDATE candidates SET base_city = NULL WHERE id = $1`)

	page := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=intake&page_size=100")
	city := map[string][3]string{} // name: {district_name, district_name_en, base_city}
	for _, it := range dig(t, page, "items").([]any) {
		row := it.(map[string]any)
		name, _ := row["name"].(string)
		district, _ := row["district_name"].(string)
		districtEn, _ := row["district_name_en"].(string)
		base, _ := row["base_city"].(string)
		city[name] = [3]string{district, districtEn, base}
	}
	for name, want := range map[string][3]string{
		"Coded":    {"浙江 / 杭州", "Zhejiang / Hangzhou", ""},
		"Province": {"香港", "Hong Kong", ""},
		"Typed":    {"", "", "伦敦"},
		"None":     {"", "", ""},
	} {
		if got := city[name]; got != want {
			t.Errorf("%s: district_name, district_name_en, base_city = %v, want %v (the list: %v)", name, got, want, city)
		}
	}
	if len(city) != 4 {
		t.Errorf("the list holds %d people, want 4: %v", len(city), city)
	}
}

func TestFunnelCandidatesPaging(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	for i := 0; i < 5; i++ {
		repCand(t, env, candSpec{Job: job, By: "t-rep-own-a"})
	}
	p1 := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=intake&page_size=2")
	p3 := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=intake&page_size=2&page=3")
	if num(t, p1, "total") != 5 || len(dig(t, p1, "items").([]any)) != 2 || num(t, p1, "page") != 1 || num(t, p1, "page_size") != 2 {
		t.Errorf("page 1: %s", jsonOf(p1))
	}
	if num(t, p3, "total") != 5 || len(dig(t, p3, "items").([]any)) != 1 || num(t, p3, "page") != 3 {
		t.Errorf("page 3 holds the last one: %s", jsonOf(p3))
	}
	if over := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=intake&page_size=500"); num(t, over, "page_size") != 100 {
		t.Errorf("a page is at most 100 (rims returned everybody at once): %v", over["page_size"])
	}
	if past := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=intake&page=9"); len(dig(t, past, "items").([]any)) != 0 || num(t, past, "total") != 5 {
		t.Errorf("past the end: %s", jsonOf(past))
	}
	// the people of a date range
	team2 := env.ProjectTeam(t, "T2")
	job2 := env.Job(t, "J2", team2)
	repCand(t, env, candSpec{Job: job2, By: "t-rep-own-a", Created: cst(2026, 1, 5, 9, 0)})
	if got := repGet(t, env, testutil.Admin, "/funnel-candidates?stage=intake&date_from=2026-01-01&date_to=2026-01-31"); num(t, got, "total") != 1 {
		t.Errorf("date range: %s", jsonOf(got))
	}
}
