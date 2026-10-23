//go:build integration

package apitest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

const june = "date_from=2026-06-01&date_to=2026-06-30"

func segmentOf(t *testing.T, v any, path, key string) map[string]any {
	t.Helper()
	for _, s := range dig(t, v, path).([]any) {
		if m := s.(map[string]any); m["key"] == key {
			return m
		}
	}
	t.Fatalf("no segment %s in %s", key, jsonOf(dig(t, v, path)))
	return nil
}

func wantStats(t *testing.T, label string, got map[string]any, n, avg, median, p90 float64) {
	t.Helper()
	if got["n"] != n || got["avg_days"] != avg || got["median_days"] != median || got["p90_days"] != p90 {
		t.Errorf("%s: %v, want n=%v avg=%v median=%v p90=%v", label, got, n, avg, median, p90)
	}
}

// The hiring cycle of the people hired in the window, step by step. A step needs both of its ends: somebody moved
// by hand has a total and nothing else, and every step says on how many people it rests.
func TestAnalysisTimeToHire(t *testing.T) {
	env := testutil.New(t)
	team1, team2 := env.ProjectTeam(t, "Team One"), env.ProjectTeam(t, "Team Two")
	jobA, jobB := env.Job(t, "Job A", team1), env.Job(t, "Job B", team2)
	const by = "t-rep-own-a"
	hire := func(job int, created, onboarded string, status string) int {
		if status == "" {
			status = "已入职"
		}
		id := repCand(t, env, candSpec{Job: job, By: by, Status: status, Created: mustCST(t, created)})
		repMoved(t, env, id, "待入职", "已入职", mustCST(t, onboarded))
		return id
	}
	// H1: entered 06-01; first interview 06-03 (a later one on 06-04); offers sent 06-06 and 06-07 (the last counts),
	// one more after the acceptance (ignored); accepted 06-09; started 06-12
	h1 := hire(jobA, "2026-06-01 10:00", "2026-06-12 10:00", "")
	repInterview(t, env, h1, ivSpec{At: mustCST(t, "2026-06-04 10:00")})
	repInterview(t, env, h1, ivSpec{At: mustCST(t, "2026-06-03 10:00")})
	repEvent(t, env, h1, "Offer已发出", "", "", mustCST(t, "2026-06-06 10:00"), by)
	repEvent(t, env, h1, "Offer已发出", "", "", mustCST(t, "2026-06-07 10:00"), by)
	repEvent(t, env, h1, "Offer已接受", "待录用", "待入职", mustCST(t, "2026-06-09 10:00"), by)
	repEvent(t, env, h1, "Offer已发出", "", "", mustCST(t, "2026-06-10 10:00"), by)
	// H2: 06-02; interview 06-04; sent and accepted 06-05; started 06-10
	h2 := hire(jobA, "2026-06-02 09:00", "2026-06-10 09:00", "")
	repInterview(t, env, h2, ivSpec{At: mustCST(t, "2026-06-04 09:00")})
	repEvent(t, env, h2, "Offer已发出", "", "", mustCST(t, "2026-06-05 09:00"), by)
	repEvent(t, env, h2, "Offer已接受", "待录用", "待入职", mustCST(t, "2026-06-05 18:00"), by)
	// H3: moved by hand, nothing else on record
	hire(jobB, "2026-06-03 09:00", "2026-06-13 09:00", "")
	// H4: an interview, then started without any offer on record
	h4 := hire(jobB, "2026-06-05 09:00", "2026-06-08 09:00", "")
	repInterview(t, env, h4, ivSpec{At: mustCST(t, "2026-06-06 09:00")})
	// not in the window, not onboarded now, in the bin
	hire(jobA, "2026-05-01 09:00", "2026-05-20 09:00", "")
	hire(jobA, "2026-06-01 09:00", "2026-06-09 09:00", "待入职")
	binned := hire(jobA, "2026-06-01 09:00", "2026-06-09 09:00", "")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, binned)

	res := repGet(t, env, testutil.Admin, "/time-to-hire?"+june)
	if res["group_by"] != "none" || len(res["groups"].([]any)) != 0 {
		t.Errorf("no grouping by default: %s", jsonOf(res["groups"]))
	}
	wantStats(t, "total", res["total"].(map[string]any), 4, 8.0, 9.0, 10.7) // 11, 8, 10, 3 days
	wantStats(t, "intake to interview", segmentOf(t, res, "segments", "intake_to_interview"), 3, 1.7, 2.0, 2.0)
	wantStats(t, "interview to offer", segmentOf(t, res, "segments", "interview_to_offer"), 2, 2.5, 2.5, 3.7)
	wantStats(t, "offer to accept", segmentOf(t, res, "segments", "offer_to_accept"), 2, 1.0, 1.0, 1.8)
	wantStats(t, "accept to onboard", segmentOf(t, res, "segments", "accept_to_onboard"), 2, 4.0, 4.0, 4.8)
	if len(res["segments"].([]any)) != 4 {
		t.Errorf("four steps, always: %s", jsonOf(res["segments"]))
	}

	byJob := repGet(t, env, testutil.Admin, "/time-to-hire?group_by=job&"+june)
	groups := byJob["groups"].([]any)
	if len(groups) != 2 {
		t.Fatalf("two vacancies: %s", jsonOf(groups))
	}
	for _, g := range groups {
		m := g.(map[string]any)
		switch m["label"] {
		case "Job A":
			wantStats(t, "Job A", m["total"].(map[string]any), 2, 9.5, 9.5, 10.7)
		case "Job B":
			wantStats(t, "Job B", m["total"].(map[string]any), 2, 6.5, 6.5, 9.3)
		default:
			t.Errorf("group %v", m)
		}
		if len(m["segments"].([]any)) != 4 || m["key"] == "" {
			t.Errorf("a group has its key and four steps: %v", m)
		}
	}
	byTeam := repGet(t, env, testutil.Admin, "/time-to-hire?group_by=team&"+june)
	labels := []string{}
	for _, g := range byTeam["groups"].([]any) {
		labels = append(labels, g.(map[string]any)["label"].(string))
	}
	if strings.Join(labels, ",") != "Team One,Team Two" {
		t.Errorf("by team: %v", labels)
	}
	// nothing hired: zeros, not an error
	quiet := repGet(t, env, testutil.Admin, "/time-to-hire?date_from=2025-01-01&date_to=2025-01-31")
	wantStats(t, "quiet", quiet["total"].(map[string]any), 0, 0, 0, 0)
}

// Interviews booked in the window by result, with the rates; the rounds from the fourth on count together; an
// interview's own vacancy counts before the candidate's.
func TestAnalysisInterviews(t *testing.T) {
	env := testutil.New(t)
	team1, team2 := env.ProjectTeam(t, "Team One"), env.ProjectTeam(t, "Team Two")
	jobA, jobB := env.Job(t, "Job A", team1), env.Job(t, "Job B", team2)
	const by = "t-rep-own-a"
	c := repCand(t, env, candSpec{Job: jobA, By: by})
	at := func(d int) time.Time { return mustCST(t, fmt.Sprintf("2026-06-%02d 10:00", d)) }
	add := func(round int, result, who string, job int, d int) {
		repInterview(t, env, c, ivSpec{Round: round, Result: result, Interviewer: who, At: at(d), Job: job})
	}
	add(1, "通过", "Zhao", 0, 2)
	add(1, "通过", "Zhao", 0, 3)
	add(1, "通过", "Qian", jobB, 4) // booked for Job B though the candidate is on Job A
	add(1, "未通过", "Qian", 0, 5)
	add(1, "爽约", "Zhao", 0, 6)
	add(1, "待定", "Sun", 0, 7)
	add(1, "待面试", "Sun", 0, 8)
	add(2, "通过", "Zhao", 0, 9)
	add(2, "未通过", "Qian", 0, 10)
	add(5, "通过", "Sun", 0, 11)
	repInterview(t, env, c, ivSpec{Result: "通过", At: mustCST(t, "2026-05-31 23:59")}) // before the window
	repInterview(t, env, c, ivSpec{Result: "通过", At: mustCST(t, "2026-07-01 00:00")}) // after it
	gone := repCand(t, env, candSpec{Job: jobA, By: by, Deleted: true})
	repInterview(t, env, gone, ivSpec{Result: "通过", At: at(12)})

	res := repGet(t, env, testutil.Admin, "/interviews?"+june)
	tot := res["totals"].(map[string]any)
	for k, w := range map[string]any{"pass": 5.0, "fail": 2.0, "no_show": 1.0, "hold": 1.0, "pending": 1.0, "pass_rate_pct": 71.4, "no_show_rate_pct": 12.5} {
		if tot[k] != w {
			t.Errorf("totals.%s = %v, want %v: %v", k, tot[k], w, tot)
		}
	}
	rows := func(group string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, g := range repGet(t, env, testutil.Admin, "/interviews?group_by="+group+"&"+june)["groups"].([]any) {
			m := g.(map[string]any)
			out[m["key"].(string)] = m
		}
		return out
	}
	rounds := rows("round")
	if len(rounds) != 3 || rounds["1"]["pass"] != 3.0 || rounds["1"]["pass_rate_pct"] != 75.0 || rounds["1"]["no_show_rate_pct"] != 20.0 ||
		rounds["2"]["pass_rate_pct"] != 50.0 || rounds["4"]["pass"] != 1.0 {
		t.Errorf("by round (the fifth round is in 4): %v", rounds)
	}
	// a group with nobody held has no rate
	if rounds["4"]["no_show_rate_pct"] != 0.0 {
		t.Errorf("round 4: 1 held, none missed: %v", rounds["4"])
	}
	jobs := rows("job")
	if jobs[fmt.Sprint(jobB)]["pass"] != 1.0 || jobs[fmt.Sprint(jobB)]["label"] != "Job B" || jobs[fmt.Sprint(jobA)]["pass"] != 4.0 {
		t.Errorf("by job: %v", jobs)
	}
	teams := rows("team")
	if teams[fmt.Sprint(team2)]["label"] != "Team Two" || teams[fmt.Sprint(team2)]["pass"] != 1.0 || teams[fmt.Sprint(team1)]["pass"] != 4.0 {
		t.Errorf("by team: %v", teams)
	}
	who := rows("interviewer")
	if who["Zhao"]["pass"] != 3.0 || who["Zhao"]["no_show"] != 1.0 || who["Qian"]["fail"] != 2.0 || who["Sun"]["pending"] != 1.0 || who["Sun"]["pass_rate_pct"] != 100.0 {
		t.Errorf("by interviewer: %v", who)
	}
	// the default grouping is the round, and with nobody to divide the rates are null
	if def := repGet(t, env, testutil.Admin, "/interviews?date_from=2025-01-01&date_to=2025-01-31"); def["group_by"] != "round" ||
		dig(t, def, "totals.pass_rate_pct") != nil || dig(t, def, "totals.no_show_rate_pct") != nil {
		t.Errorf("a quiet window: %s", jsonOf(def))
	}
}

// Offers: sent and withdrawn are events of the window, accepted and declined are the answers of the window
// (the candidate's own time through the link, else when HR marked it), with the reasons and the time taken.
func TestAnalysisOffers(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "Team One")
	jobA, jobB := env.Job(t, "Job A", team), env.Job(t, "Job B", team)
	const by = "t-rep-own-a"
	person := func(job int, status string) int { return repCand(t, env, candSpec{Job: job, By: by, Status: status}) }
	sent := func(id int, at string) { repEvent(t, env, id, "Offer已发出", "", "", mustCST(t, at), by) }

	a1 := person(jobA, "待入职")
	sent(a1, "2026-06-10 10:00")
	repOffer(t, env, a1, offerSpec{Status: "已接受", Decided: mustCST(t, "2026-06-12 10:00")}) // 2 days
	a2 := person(jobA, "待入职")
	sent(a2, "2026-06-15 22:00")
	repOffer(t, env, a2, offerSpec{Status: "已接受", Updated: mustCST(t, "2026-06-20 10:00")}) // marked by HR: no decision time, 4.5 days
	d1 := person(jobB, "淘汰")
	sent(d1, "2026-06-07 10:00")
	repOffer(t, env, d1, offerSpec{Status: "已拒绝", Decided: mustCST(t, "2026-06-08 10:00"), Reason: "薪资差距"}) // 1 day
	d2 := person(jobB, "淘汰")
	repOffer(t, env, d2, offerSpec{Status: "已拒绝", Decided: mustCST(t, "2026-06-09 10:00"), Reason: "家里有事"}) // no sent event: no duration
	d3 := person(jobB, "面试中")
	repOffer(t, env, d3, offerSpec{Status: "已拒绝", Updated: mustCST(t, "2026-06-09 12:00")}) // no reason given
	// outside the window or the scope of the figures
	oldAccepted := person(jobA, "已入职")
	repOffer(t, env, oldAccepted, offerSpec{Status: "已接受", Decided: mustCST(t, "2026-05-30 10:00")})
	lateDeclined := person(jobA, "淘汰")
	repOffer(t, env, lateDeclined, offerSpec{Status: "已拒绝", Decided: mustCST(t, "2026-07-02 10:00")})
	// withdrawn, and waiting for an answer (one of them in the pool, whose offer is not waiting)
	w := person(jobA, "待审")
	repEvent(t, env, w, "Offer已撤回", "", "", mustCST(t, "2026-06-11 10:00"), by)
	wait1, wait2 := person(jobB, "待录用"), person(jobB, "待录用")
	repOffer(t, env, wait1, offerSpec{Status: "已发出"})
	repOffer(t, env, wait2, offerSpec{Status: "已发出"})
	sent(wait1, "2026-06-18 10:00")
	sent(wait2, "2026-07-18 10:00") // after the window
	pooled := repCand(t, env, candSpec{By: by, Pool: true})
	repOffer(t, env, pooled, offerSpec{Status: "已发出"})
	// rejected candidates (stock): the reasons they were given
	rej := func(reason string, at string, extra candSpec) {
		extra.Job, extra.By, extra.Status, extra.Rejected, extra.RejectAt = jobA, by, "淘汰", reason, mustCST(t, at)
		repCand(t, env, extra)
	}
	rej("技能不匹配", "2026-06-02 10:00", candSpec{})
	rej("技能不匹配", "2026-06-03 10:00", candSpec{})
	rej("薪资差距", "2026-06-04 10:00", candSpec{})
	rej(" ", "2026-06-05 10:00", candSpec{})
	rej("技能不匹配", "2026-05-31 10:00", candSpec{})              // before
	rej("技能不匹配", "2026-06-06 10:00", candSpec{Deleted: true}) // in the bin

	res := repGet(t, env, testutil.Admin, "/offers?"+june)
	tot := res["totals"].(map[string]any)
	// sent: a1, a2, d1, wait1 (wait2 is July); withdrawn 1; accepted a1, a2; declined d1, d2, d3; waiting: wait1, wait2 (not the pool's)
	for k, w := range map[string]any{"sent": 4.0, "withdrawn": 1.0, "accepted": 2.0, "declined": 3.0, "awaiting": 2.0, "acceptance_rate_pct": 40.0} {
		if tot[k] != w {
			t.Errorf("totals.%s = %v, want %v: %v", k, tot[k], w, tot)
		}
	}
	dd := res["decision_days"].(map[string]any)
	if dd["n"] != 3.0 || dd["median"] != 2.0 { // 2, 4.5 and 1 days; the one without a sent event has none
		t.Errorf("decision days: %v", dd)
	}
	reasons := func(path string) map[string]float64 {
		out := map[string]float64{}
		for _, r := range dig(t, res, path).([]any) {
			m := r.(map[string]any)
			out[m["reason"].(string)] = m["count"].(float64)
		}
		return out
	}
	if got := reasons("decline_reasons"); len(got) != 3 || got[""] != 1 || got["薪资差距"] != 1 || got["家里有事"] != 1 { // a custom word stays as it is
		t.Errorf("decline reasons: %v", got)
	}
	if got := reasons("reject_reasons"); len(got) != 3 || got["技能不匹配"] != 2 || got["薪资差距"] != 1 || got[""] != 1 {
		t.Errorf("reject reasons (a blank reason is 'not filled'): %v", got)
	}
	if dig(t, res, "reject_reasons.0.reason") != "技能不匹配" {
		t.Errorf("the most common first: %s", jsonOf(res["reject_reasons"]))
	}
	// grouped by vacancy
	byJob := map[string]map[string]any{}
	for _, g := range repGet(t, env, testutil.Admin, "/offers?group_by=job&"+june)["groups"].([]any) {
		byJob[g.(map[string]any)["label"].(string)] = g.(map[string]any)
	}
	if byJob["Job A"]["sent"] != 2.0 || byJob["Job A"]["accepted"] != 2.0 || byJob["Job A"]["acceptance_rate_pct"] != 100.0 ||
		byJob["Job B"]["sent"] != 2.0 || byJob["Job B"]["declined"] != 3.0 || byJob["Job B"]["acceptance_rate_pct"] != 0.0 || byJob["Job B"]["awaiting"] != 2.0 {
		t.Errorf("by job: %v", byJob)
	}
	if got := repGet(t, env, testutil.Admin, "/offers?date_from=2025-01-01&date_to=2025-01-31"); dig(t, got, "totals.acceptance_rate_pct") != nil || num(t, got, "decision_days.n") != 0 {
		t.Errorf("a quiet window: %s", jsonOf(got))
	}
}

// The channels: the funnel of the people entered in the window by the source text, the sixteenth and later
// together as one row, the resumes without a source as theirs.
func TestAnalysisSources(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	const by = "t-rep-own-a"
	created := mustCST(t, "2026-06-10 10:00")
	mk := func(source, status string) int {
		return repCand(t, env, candSpec{Job: job, By: by, Source: source, Status: status, Created: created})
	}
	boss := mk(" Boss直聘", "已入职") // the text is trimmed
	repInterview(t, env, boss, ivSpec{At: created})
	repMoved(t, env, boss, "待入职", "已入职", created)
	mk("Boss直聘", "待审")
	mk("Boss直聘 ", "淘汰")
	mk("猎聘", "待审")
	mk("猎聘", "面试中")
	mk("", "待审")
	for i := 1; i <= 17; i++ {
		mk(fmt.Sprintf("S%02d", i), "待审")
	}
	repCand(t, env, candSpec{By: by, Pool: true, Created: created, Source: "Boss直聘"}) // a pool resume: counted apart
	repCand(t, env, candSpec{By: by, Pool: true, Created: created})
	repCand(t, env, candSpec{Job: job, By: by, Source: "Boss直聘", Created: mustCST(t, "2026-05-10 10:00")}) // before the window

	res := repGet(t, env, testutil.Admin, "/sources?"+june)
	rows := res["rows"].([]any)
	if len(rows) != 16 {
		t.Fatalf("15 channels and the rest as one row: %d rows", len(rows))
	}
	if r := rows[0].(map[string]any); r["source"] != "Boss直聘" || r["kind"] != "named" || r["intake"] != 3.0 || r["interview"] != 1.0 || r["offer"] != 1.0 || r["onboarded"] != 1.0 || r["rate_pct"] != 33.3 {
		t.Errorf("the first channel: %v", r)
	}
	if r := rows[1].(map[string]any); r["source"] != "猎聘" || r["intake"] != 2.0 {
		t.Errorf("the second channel: %v", r)
	}
	// ties are by name: the unfilled one (an empty text) comes first among the singles, then S01 ...
	if r := rows[2].(map[string]any); r["kind"] != "unfilled" || r["source"] != "" || r["intake"] != 1.0 {
		t.Errorf("the resumes without a source: %v", r)
	}
	last := rows[15].(map[string]any)
	if last["kind"] != "other" || last["intake"] != 5.0 { // S13 .. S17
		t.Errorf("the rest: %v", last)
	}
	if rows[14].(map[string]any)["source"] != "S12" {
		t.Errorf("the 15th channel is S12: %v", rows[14])
	}
	if num(t, res, "pool_intake") != 2 {
		t.Errorf("pool intake: %v", res["pool_intake"])
	}
	if got := repGet(t, env, testutil.Admin, "/sources?date_from=2025-01-01&date_to=2025-01-31"); len(got["rows"].([]any)) != 0 {
		t.Errorf("a quiet window has no channels, and the list is []: %s", jsonOf(got))
	}
}

// The job view: the people on each vacancy now, how long it has been open, and the flags of the rules, each at its
// boundary, most urgent first.
func TestAnalysisJobsAndAttentionFlags(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T1")
	team2 := env.ProjectTeam(t, "T2")
	const by = "t-rep-own-a"
	now := time.Now()
	ago := func(d int) time.Time { return now.AddDate(0, 0, -d) }
	job := func(title string, tm int) int { return env.Job(t, title, tm) }
	on := func(j int, status string, created, updated time.Time) int {
		return repCand(t, env, candSpec{Job: j, By: by, Status: status, Created: created, Updated: updated})
	}

	noActive := job("1 NoActive", team)
	on(noActive, "淘汰", ago(1), ago(1))
	stalled := job("2 Stalled", team)
	for i := 0; i < 4; i++ {
		on(stalled, "面试中", ago(30), ago(20)) // in hand, untouched for 20 days (the limit is 14)
	}
	backlog := job("3 Backlog", team)
	for i := 0; i < 5; i++ {
		on(backlog, "待审", ago(10), ago(0)) // waiting for a first look for 10 days
	}
	notBacklog := job("3b FourWaiting", team)
	for i := 0; i < 4; i++ {
		on(notBacklog, "待审", ago(10), ago(0))
	}
	offerWait := job("4 OfferWait", team)
	for i, days := range []int{6, 1} {
		c := on(offerWait, "待录用", ago(10), ago(0))
		repOffer(t, env, c, offerSpec{Status: "已发出"})
		repEvent(t, env, c, "Offer已发出", "", "", ago(days), by)
		_ = i
	}
	overdue := job("5 Overdue", team)
	c := on(overdue, "待入职", ago(10), ago(0))
	repOffer(t, env, c, offerSpec{Status: "已接受", Decided: ago(3), OnboardOn: ago(2).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")})
	notOverdue := job("5b Later", team)
	c = on(notOverdue, "待入职", ago(10), ago(0))
	repOffer(t, env, c, offerSpec{Status: "已接受", Decided: ago(3), OnboardOn: ago(-5).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")})
	full := job("6 Full", team2)
	on(full, "已入职", ago(10), ago(5))
	on(full, "待审", ago(0), ago(0))
	healthy := job("7 Healthy", team2)
	on(healthy, "待审", ago(1), ago(0))
	on(healthy, "面试中", ago(2), ago(1))
	closed := env.Job(t, "8 Closed", team2)
	env.Exec(t, `UPDATE job_vacancies SET status = '已结束' WHERE id = $1`, closed)
	env.Exec(t, `UPDATE job_vacancies SET created_at = $2 WHERE id = $1`, healthy, ago(9))

	rows := func(q string) []map[string]any {
		var out []map[string]any
		for _, r := range repGet(t, env, testutil.Admin, "/jobs"+q)["rows"].([]any) {
			out = append(out, r.(map[string]any))
		}
		return out
	}
	byTitle := func(rs []map[string]any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, r := range rs {
			out[r["title"].(string)] = r
		}
		return out
	}
	list := rows("")
	jobs := byTitle(list)
	if len(list) != 9 || jobs["8 Closed"] != nil {
		t.Fatalf("by default the open vacancies: %d rows", len(list))
	}
	flags := func(title string) string {
		var out []string
		for _, f := range jobs[title]["flags"].([]any) {
			out = append(out, f.(string))
		}
		return strings.Join(out, ",")
	}
	for title, want := range map[string]string{
		"1 NoActive": "NO_ACTIVE_CANDIDATES", "2 Stalled": "STALLED", "3 Backlog": "REVIEW_BACKLOG", "3b FourWaiting": "",
		"4 OfferWait": "OFFER_WAITING_LONG", "5 Overdue": "ONBOARD_OVERDUE", "5b Later": "", "6 Full": "FULL_BUT_OPEN", "7 Healthy": "",
	} {
		if got := flags(title); got != want {
			t.Errorf("%s: flags %q, want %q", title, got, want)
		}
	}
	// the score is the weights of the flags, and the order is by it
	for title, want := range map[string]float64{"1 NoActive": 2, "2 Stalled": 2, "3 Backlog": 1, "4 OfferWait": 3, "5 Overdue": 3, "6 Full": 1, "7 Healthy": 0} {
		if jobs[title]["attention_score"] != want {
			t.Errorf("%s: score %v, want %v", title, jobs[title]["attention_score"], want)
		}
	}
	var order []string
	for _, r := range list {
		order = append(order, r["title"].(string))
	}
	// the highest score first; among equals the vacancy open longest (7 Healthy, 9 days), then by title
	if got, want := strings.Join(order, ","), "4 OfferWait,5 Overdue,1 NoActive,2 Stalled,3 Backlog,6 Full,7 Healthy,3b FourWaiting,5b Later"; got != want {
		t.Errorf("order:\n got  %s\n want %s", got, want)
	}
	// the numbers of a row
	s := jobs["2 Stalled"]
	if s["stale_count"] != 4.0 || s["headcount"] != 1.0 || s["project_team"] != "T1" || s["status"] != "招聘中" || len(s["status_counts"].([]any)) != 7 || s["last_activity_at"] == nil {
		t.Errorf("a row: %v", s)
	}
	if st := statusCountsOf(s); st["面试中"] != 4 {
		t.Errorf("status counts: %v", st)
	}
	if f := jobs["6 Full"]; f["fill_pct"] != 100.0 || f["onboarded"] != 1.0 {
		t.Errorf("a full vacancy: %v", f)
	}
	if jobs["7 Healthy"]["open_days"] != 9.0 {
		t.Errorf("open for 9 days: %v", jobs["7 Healthy"]["open_days"])
	}
	// the funnel of a row is the batch that entered in the window (the last 30 days by default)
	if got := funnelCounts(t, jobs["2 Stalled"], "funnel"); got[0] != 0 || got[1] != 0 {
		t.Errorf("entered 30 days ago: out of the default window: %v", got)
	}
	// filters
	if got := byTitle(rows("?status=all")); got["8 Closed"] == nil || len(got) != 10 {
		t.Errorf("all: %d", len(got))
	}
	if flagsOf := byTitle(rows("?status=已结束")); len(flagsOf) != 1 || flagsOf["8 Closed"]["flags"].([]any) == nil || len(flagsOf["8 Closed"]["flags"].([]any)) != 0 {
		t.Errorf("a closed vacancy has no 'nobody in hand' flag: %v", flagsOf)
	}
	if got := rows(fmt.Sprintf("?project_team_id=%d", team2)); len(got) != 2 {
		t.Errorf("one team: %d", len(got))
	}
	if got := byTitle(rows("?stale_days=30")); flagsOfJob(got["2 Stalled"]) != "" {
		t.Errorf("a longer stale limit: %v", got["2 Stalled"]["flags"])
	}
}

func flagsOfJob(j map[string]any) string {
	var out []string
	for _, f := range j["flags"].([]any) {
		out = append(out, f.(string))
	}
	return strings.Join(out, ",")
}

func statusCountsOf(row map[string]any) map[string]float64 {
	out := map[string]float64{}
	for _, c := range row["status_counts"].([]any) {
		m := c.(map[string]any)
		out[m["status"].(string)] = m["count"].(float64)
	}
	return out
}
