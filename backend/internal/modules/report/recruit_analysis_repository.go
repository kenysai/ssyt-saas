package report

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"
)

// The queries of the analysis tab: hiring cycle, interviews, offers, sources and the job view. Each says whether it
// is a "stock" or an "event" figure (see recruit_sql.go) and takes its candidate conditions from candScope.

// The analysis windows are half-open instants [from, to).

// ---------------------------------------------------------------- hiring cycle

// cycleRow is one hire: the Beijing days of the steps of the way from entry to onboarding. A step the candidate
// has no trace of (somebody moved by hand, with no interview or offer on record) is nil.
type cycleRow struct {
	jobID                     *int
	jobTitle                  *string
	teamID                    *int
	teamName                  *string
	created, onboarded        time.Time
	interview, sent, accepted *time.Time
}

// recruitCycleRows reads the people onboarded in [from, to): the last move to 已入职 is in the window and they are
// onboarded now. The interview is the first one booked, the acceptance the last 'Offer已接受' before the onboarding,
// the offer sent the last 'Offer已发出' before that acceptance.
// event: a hire is a thing that happened, whether the person stands in the pipeline or the pool today.
func (r *Repository) recruitCycleRows(ctx context.Context, from, to time.Time) ([]cycleRow, error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "c.current_status = '已入职'"}, rangeConds("oa.at", &from, &to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT j.id, j.title, t.id, t.name, `+bjDay("c.created_at")+`, `+bjDay("oa.at")+`, `+bjDay("fi.at")+`, `+bjDay("os.at")+`, `+bjDay("ac.at")+`
		FROM candidates c
		LEFT JOIN job_vacancies j ON j.id = c.job_id
		LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id `+lastOnboardedAt+`
		LEFT JOIN LATERAL (SELECT min(i.appointment_time) AS at FROM interviews i WHERE i.candidate_id = c.id) fi ON TRUE
		LEFT JOIN LATERAL (SELECT max(e.created_at) AS at FROM candidate_timeline_events e
			WHERE e.candidate_id = c.id AND e.event_type = 'Offer已接受' AND e.created_at <= oa.at) ac ON TRUE
		LEFT JOIN LATERAL (SELECT max(e.created_at) AS at FROM candidate_timeline_events e
			WHERE e.candidate_id = c.id AND e.event_type = 'Offer已发出' AND e.created_at <= ac.at) os ON TRUE
		WHERE `+where, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("cycle rows: %w", err)
	}
	defer rows.Close()
	var out []cycleRow
	for rows.Next() {
		var x cycleRow
		if err := rows.Scan(&x.jobID, &x.jobTitle, &x.teamID, &x.teamName, &x.created, &x.onboarded, &x.interview, &x.sent, &x.accepted); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// daysBetweenDates is the calendar days from a to b (both Beijing dates at 00:00 UTC).
func daysBetweenDates(a, b time.Time) float64 { return b.Sub(a).Hours() / 24 }

// cycleSegments works out the day values of every stretch of the way from the hires (the total at least 1 day, as
// rims; a stretch that would be negative, because somebody's data is not in the order of the process, is left out).
func cycleSegments(rows []cycleRow) (total []float64, segs map[string][]float64) {
	segs = map[string][]float64{}
	add := func(key string, from, to *time.Time) {
		if from == nil || to == nil {
			return
		}
		if d := daysBetweenDates(*from, *to); d >= 0 {
			segs[key] = append(segs[key], d)
		}
	}
	for _, x := range rows {
		total = append(total, max(daysBetweenDates(x.created, x.onboarded), 1))
		created, onboarded := x.created, x.onboarded
		add(SegIntakeToInterview, &created, x.interview)
		add(SegInterviewToOffer, x.interview, x.sent)
		add(SegOfferToAccept, x.sent, x.accepted)
		add(SegAcceptToOnboard, x.accepted, &onboarded)
	}
	return total, segs
}

var cycleSegmentOrder = []string{SegIntakeToInterview, SegInterviewToOffer, SegOfferToAccept, SegAcceptToOnboard}

func segmentStats(segs map[string][]float64) []CycleSegment {
	out := make([]CycleSegment, 0, len(cycleSegmentOrder))
	for _, k := range cycleSegmentOrder {
		out = append(out, CycleSegment{Key: k, DayStats: summarize(segs[k])})
	}
	return out
}

// Grouping of the analysis tab.
const (
	GroupNone        = "none"
	GroupJob         = "job"
	GroupTeam        = "team"
	GroupRound       = "round"
	GroupInterviewer = "interviewer"
)

func (r *Repository) recruitTimeToHire(ctx context.Context, from, to time.Time, groupBy string) (*TimeToHire, error) {
	rows, err := r.recruitCycleRows(ctx, from, to)
	if err != nil {
		return nil, err
	}
	total, segs := cycleSegments(rows)
	res := &TimeToHire{GroupBy: groupBy, Total: summarize(total), Segments: segmentStats(segs), Groups: []CycleGroup{}}
	if groupBy == GroupNone {
		return res, nil
	}
	type bucket struct {
		label string
		rows  []cycleRow
	}
	groups := map[string]*bucket{}
	for _, x := range rows {
		key, label := "0", ""
		if groupBy == GroupJob && x.jobID != nil {
			key, label = strconv.Itoa(*x.jobID), derefStr(x.jobTitle)
		}
		if groupBy == GroupTeam && x.teamID != nil {
			key, label = strconv.Itoa(*x.teamID), derefStr(x.teamName)
		}
		b := groups[key]
		if b == nil {
			b = &bucket{label: label}
			groups[key] = b
		}
		b.rows = append(b.rows, x)
	}
	for key, b := range groups {
		t, s := cycleSegments(b.rows)
		res.Groups = append(res.Groups, CycleGroup{Key: key, Label: b.label, Total: summarize(t), Segments: segmentStats(s)})
	}
	sort.Slice(res.Groups, func(i, j int) bool {
		a, b := res.Groups[i], res.Groups[j]
		switch {
		case a.Total.N != b.Total.N:
			return a.Total.N > b.Total.N
		case a.Label != b.Label:
			return a.Label < b.Label
		}
		return a.Key < b.Key
	})
	return res, nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ---------------------------------------------------------------- interviews

// interviewGroupSQL are the group keys of the interview analysis: the SQL of the key and of its label, and what has
// to be joined for them. They are fixed strings picked by a whitelisted option, never built from input.
var interviewGroupSQL = map[string]struct{ key, label, joins string }{
	GroupRound: {key: "LEAST(i.round_number, 4)::text", label: "LEAST(i.round_number, 4)::text"},
	GroupJob: {key: "COALESCE(COALESCE(i.job_id, c.job_id), 0)::text", label: "COALESCE(j.title, '')",
		joins: " LEFT JOIN job_vacancies j ON j.id = COALESCE(i.job_id, c.job_id)"},
	GroupTeam: {key: "COALESCE(t.id, 0)::text", label: "COALESCE(t.name, '')",
		joins: " LEFT JOIN job_vacancies j ON j.id = COALESCE(i.job_id, c.job_id) LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id"},
	GroupInterviewer: {key: "i.interviewer_name", label: "i.interviewer_name"},
}

func (c *InterviewCounts) finish() {
	c.PassRatePct = ratePtr(c.Pass, c.Pass+c.Fail)
	c.NoShowRatePct = ratePtr(c.NoShow, c.Pass+c.Fail+c.NoShow)
}

const interviewCountCols = `count(*) FILTER (WHERE i.result = '通过'), count(*) FILTER (WHERE i.result = '未通过'),
	count(*) FILTER (WHERE i.result = '爽约'), count(*) FILTER (WHERE i.result = '待定'), count(*) FILTER (WHERE i.result = '待面试')`

// recruitInterviewAnalysis counts the interviews booked in [from, to) by result, in total and per group.
// event: an interview is a thing that was booked; where the candidate stands today does not change it.
func (r *Repository) recruitInterviewAnalysis(ctx context.Context, from, to time.Time, groupBy string) (*InterviewAnalysis, error) {
	res := &InterviewAnalysis{GroupBy: groupBy, Groups: []InterviewGroup{}}
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent)}, rangeConds("i.appointment_time", &from, &to, &a)...)...)
	if err := r.pool.QueryRow(ctx, `SELECT `+interviewCountCols+` FROM interviews i JOIN candidates c ON c.id = i.candidate_id WHERE `+where, a.vals...).
		Scan(&res.Totals.Pass, &res.Totals.Fail, &res.Totals.NoShow, &res.Totals.Hold, &res.Totals.Pending); err != nil {
		return nil, fmt.Errorf("interview totals: %w", err)
	}
	res.Totals.finish()

	g, ok := interviewGroupSQL[groupBy]
	if !ok {
		return res, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+g.key+`, `+g.label+`, `+interviewCountCols+`
		FROM interviews i JOIN candidates c ON c.id = i.candidate_id`+g.joins+` WHERE `+where+`
		GROUP BY 1, 2`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("interview groups: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var x InterviewGroup
		if err := rows.Scan(&x.Key, &x.Label, &x.Pass, &x.Fail, &x.NoShow, &x.Hold, &x.Pending); err != nil {
			return nil, err
		}
		x.finish()
		res.Groups = append(res.Groups, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(res.Groups, func(i, j int) bool {
		a, b := res.Groups[i], res.Groups[j]
		if groupBy == GroupRound {
			return a.Key < b.Key
		}
		an, bn := a.Pass+a.Fail+a.NoShow+a.Hold+a.Pending, b.Pass+b.Fail+b.NoShow+b.Hold+b.Pending
		switch {
		case an != bn:
			return an > bn
		case a.Label != b.Label:
			return a.Label < b.Label
		}
		return a.Key < b.Key
	})
	return res, nil
}

// ---------------------------------------------------------------- offers

// offerGroupSQL: the group key, its label and the joins, by the candidate's vacancy (an offer is for a person; the
// vacancy the person is attached to is the one the report groups by).
var offerGroupSQL = map[string]struct{ key, label, joins string }{
	GroupJob: {key: "COALESCE(c.job_id, 0)::text", label: "COALESCE(j.title, '')", joins: " LEFT JOIN job_vacancies j ON j.id = c.job_id"},
	GroupTeam: {key: "COALESCE(t.id, 0)::text", label: "COALESCE(t.name, '')",
		joins: " LEFT JOIN job_vacancies j ON j.id = c.job_id LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id"},
}

type offerBucket struct {
	label                                         string
	sent, accepted, declined, withdrawn, awaiting int
}

// offerCountsBy runs the four offer counts grouped by the given key (key "'all'" for one total).
func (r *Repository) offerCountsBy(ctx context.Context, from, to time.Time, groupBy string) (map[string]*offerBucket, error) {
	g, grouped := offerGroupSQL[groupBy]
	keyExpr, labelExpr, joins := "'all'", "''", ""
	if grouped {
		keyExpr, labelExpr, joins = g.key, g.label, g.joins
	}
	out := map[string]*offerBucket{}
	get := func(key, label string) *offerBucket {
		b := out[key]
		if b == nil {
			b = &offerBucket{label: label}
			out[key] = b
		}
		return b
	}
	run := func(what, sql string, args []any, set func(b *offerBucket, n int)) error {
		rows, err := r.pool.Query(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("offers %s: %w", what, err)
		}
		defer rows.Close()
		for rows.Next() {
			var key, label string
			var n int
			if err := rows.Scan(&key, &label, &n); err != nil {
				return err
			}
			set(get(key, label), n)
		}
		return rows.Err()
	}

	// sent and withdrawn: the events of the window
	for _, ev := range []struct {
		event string
		set   func(*offerBucket, int)
	}{
		{"Offer已发出", func(b *offerBucket, n int) { b.sent = n }},
		{"Offer已撤回", func(b *offerBucket, n int) { b.withdrawn = n }},
	} {
		var a rqArgs // event
		where := and(append([]string{candScope(ctx, &a, scopeEvent), "e.event_type = " + a.add(ev.event)}, rangeConds("e.created_at", &from, &to, &a)...)...)
		if err := run(ev.event, `SELECT `+keyExpr+`, `+labelExpr+`, count(*) FROM candidate_timeline_events e JOIN candidates c ON c.id = e.candidate_id`+joins+
			` WHERE `+where+` GROUP BY 1, 2`, a.vals, ev.set); err != nil {
			return nil, err
		}
	}
	// accepted and declined: the offers answered in the window
	for _, st := range []struct {
		status string
		set    func(*offerBucket, int)
	}{
		{"已接受", func(b *offerBucket, n int) { b.accepted = n }},
		{"已拒绝", func(b *offerBucket, n int) { b.declined = n }},
	} {
		var a rqArgs // event
		where := and(append([]string{candScope(ctx, &a, scopeEvent), "o.status = " + a.add(st.status)}, rangeConds(offerDecidedAt, &from, &to, &a)...)...)
		if err := run(st.status, `SELECT `+keyExpr+`, `+labelExpr+`, count(*) FROM offers o JOIN candidates c ON c.id = o.candidate_id`+joins+
			` WHERE `+where+` GROUP BY 1, 2`, a.vals, st.set); err != nil {
			return nil, err
		}
	}
	// awaiting an answer now
	{
		var a rqArgs // stock
		if err := run("awaiting", `SELECT `+keyExpr+`, `+labelExpr+`, count(*) FROM offers o JOIN candidates c ON c.id = o.candidate_id`+joins+
			` WHERE `+and(candScope(ctx, &a, scopeStock), "o.status = '已发出'")+` GROUP BY 1, 2`, a.vals, func(b *offerBucket, n int) { b.awaiting = n }); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (b *offerBucket) counts() OfferCounts {
	return OfferCounts{Sent: b.sent, Accepted: b.accepted, Declined: b.declined, Withdrawn: b.withdrawn, Awaiting: b.awaiting,
		AcceptRatePct: ratePtr(b.accepted, b.accepted+b.declined)}
}

// recruitDecisionDays is how long the candidates of the offers answered in [from, to) took: from the latest
// Offer已发出 event of the candidate before the answer to the answer (an event does not name its offer, so a
// candidate with several offers can be matched to the wrong one; the number is not used for any signal).
// event.
func (r *Repository) recruitDecisionDays(ctx context.Context, from, to time.Time) (DecisionTime, error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "o.status IN ('已接受', '已拒绝')"}, rangeConds(offerDecidedAt, &from, &to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT EXTRACT(EPOCH FROM (d.decided - d.sent)) / 86400.0 FROM (
			SELECT `+offerDecidedAt+` AS decided,
			       (SELECT max(e.created_at) FROM candidate_timeline_events e
			         WHERE e.candidate_id = o.candidate_id AND e.event_type = 'Offer已发出' AND e.created_at <= `+offerDecidedAt+`) AS sent
			FROM offers o JOIN candidates c ON c.id = o.candidate_id WHERE `+where+`) d
		WHERE d.sent IS NOT NULL`, a.vals...)
	if err != nil {
		return DecisionTime{}, fmt.Errorf("decision days: %w", err)
	}
	defer rows.Close()
	var days []float64
	for rows.Next() {
		var d float64
		if err := rows.Scan(&d); err != nil {
			return DecisionTime{}, err
		}
		days = append(days, d)
	}
	if err := rows.Err(); err != nil {
		return DecisionTime{}, err
	}
	s := summarize(days)
	return DecisionTime{N: s.N, Median: s.Median}, nil
}

// recruitReasons counts the reasons of two kinds of ending: the offers declined in [from, to) (event) and the
// candidates now in 淘汰 who were rejected in [from, to) (stock: a person who leaves 淘汰, or goes to the talent
// pool, drops out; the figure is the rejections standing now, not the history of rejections).
func (r *Repository) recruitReasons(ctx context.Context, from, to time.Time) (declined, rejected []ReasonCount, err error) {
	read := func(sql string, args []any) ([]ReasonCount, error) {
		rows, err := r.pool.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []ReasonCount{}
		for rows.Next() {
			var x ReasonCount
			if err := rows.Scan(&x.Reason, &x.Count); err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, rows.Err()
	}
	var a rqArgs // event
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "o.status = '已拒绝'"}, rangeConds(offerDecidedAt, &from, &to, &a)...)...)
	if declined, err = read(`SELECT COALESCE(NULLIF(btrim(o.rejection_reason), ''), ''), count(*) FROM offers o JOIN candidates c ON c.id = o.candidate_id
		WHERE `+where+` GROUP BY 1 ORDER BY 2 DESC, 1`, a.vals); err != nil {
		return nil, nil, fmt.Errorf("decline reasons: %w", err)
	}
	var b rqArgs // stock
	rwhere := and(append([]string{candScope(ctx, &b, scopeStock), "c.current_status = '淘汰'"}, rangeConds("c.rejected_at", &from, &to, &b)...)...)
	if rejected, err = read(`SELECT COALESCE(NULLIF(btrim(c.rejection_reason), ''), ''), count(*) FROM candidates c WHERE `+rwhere+` GROUP BY 1 ORDER BY 2 DESC, 1`, b.vals); err != nil {
		return nil, nil, fmt.Errorf("reject reasons: %w", err)
	}
	return declined, rejected, nil
}

func (r *Repository) recruitOfferAnalysis(ctx context.Context, from, to time.Time, groupBy string) (*OfferAnalysis, error) {
	res := &OfferAnalysis{GroupBy: groupBy, Groups: []OfferGroup{}}
	total, err := r.offerCountsBy(ctx, from, to, GroupNone)
	if err != nil {
		return nil, err
	}
	if b := total["all"]; b != nil {
		res.Totals = b.counts()
	} else {
		res.Totals = (&offerBucket{}).counts()
	}
	if _, grouped := offerGroupSQL[groupBy]; grouped {
		groups, err := r.offerCountsBy(ctx, from, to, groupBy)
		if err != nil {
			return nil, err
		}
		for key, b := range groups {
			res.Groups = append(res.Groups, OfferGroup{Key: key, Label: b.label, OfferCounts: b.counts()})
		}
		sort.Slice(res.Groups, func(i, j int) bool {
			a, b := res.Groups[i], res.Groups[j]
			switch {
			case a.Sent != b.Sent:
				return a.Sent > b.Sent
			case a.Label != b.Label:
				return a.Label < b.Label
			}
			return a.Key < b.Key
		})
	}
	if res.DecisionDays, err = r.recruitDecisionDays(ctx, from, to); err != nil {
		return nil, err
	}
	if res.DeclineReasons, res.RejectReasons, err = r.recruitReasons(ctx, from, to); err != nil {
		return nil, err
	}
	return res, nil
}

// ---------------------------------------------------------------- sources

// maxSourceRows is how many channels the source table names; the rest are one "other" row.
const maxSourceRows = 15

// recruitSources is the funnel per channel (the source text of the candidate, trimmed) of the candidates entered
// in [from, to). A candidate with no source text is the "unfilled" channel; no synonyms are merged (the sources
// are free text of at most 32 characters).
// stock: like the funnel; the resumes entered straight into the talent pool are counted apart (pool_intake).
func (r *Repository) recruitSources(ctx context.Context, from, to time.Time) (*SourceAnalysis, error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeStock)}, rangeConds("c.created_at", &from, &to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT btrim(c.source), count(*), count(*) FILTER (WHERE `+reachedInterview+`), count(*) FILTER (WHERE `+reachedOffer+`),
		       count(*) FILTER (WHERE `+reachedOnboarded+`)
		FROM candidates c WHERE `+where+` GROUP BY 1`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("sources: %w", err)
	}
	defer rows.Close()
	var all []SourceRow
	for rows.Next() {
		var s SourceRow
		if err := rows.Scan(&s.Source, &s.Intake, &s.Interview, &s.Offer, &s.Onboarded); err != nil {
			return nil, err
		}
		s.Kind = SourceNamed
		if s.Source == "" {
			s.Kind = SourceUnfilled
		}
		all = append(all, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	res := &SourceAnalysis{Rows: groupSources(all)}
	total, pipeline, err := r.recruitIntakeCounts(ctx, from, to)
	if err != nil {
		return nil, err
	}
	res.PoolIntake = total - pipeline
	return res, nil
}

// groupSources keeps the first maxSourceRows channels by intake (then by name) and merges the rest into one "other"
// row, last.
func groupSources(all []SourceRow) []SourceRow {
	sort.Slice(all, func(i, j int) bool {
		if all[i].Intake != all[j].Intake {
			return all[i].Intake > all[j].Intake
		}
		return all[i].Source < all[j].Source
	})
	out := []SourceRow{}
	var other *SourceRow
	for i, s := range all {
		if i < maxSourceRows {
			out = append(out, s)
			continue
		}
		if other == nil {
			other = &SourceRow{Kind: SourceOther}
		}
		other.Intake += s.Intake
		other.Interview += s.Interview
		other.Offer += s.Offer
		other.Onboarded += s.Onboarded
	}
	if other != nil {
		out = append(out, *other)
	}
	for i := range out {
		out[i].RatePct = ratePtr(out[i].Onboarded, out[i].Intake)
	}
	return out
}

// ---------------------------------------------------------------- the job view

// recruitJobs is one row per vacancy: the people in each status now, the funnel of those entered in [from, to),
// how long it has been open, and the flags of the rules (recruit_rules.go). The vacancies themselves are not limited
// by the scope (a vacancy has no owner); the people counted are the request's.
// stock.
func (r *Repository) recruitJobs(ctx context.Context, status string, teamID int, from, to, now time.Time, staleDays int, today time.Time) ([]JobRow, error) {
	var a rqArgs
	staleP := a.add(now.AddDate(0, 0, -staleDays))
	todayP := a.add(today)
	rng := rangeConds("c.created_at", &from, &to, &a)
	inWindow := and(rng...)
	cols := ""
	for _, st := range statusWords {
		cols += `, count(c.id) FILTER (WHERE c.current_status = '` + st + `')`
	}
	var conds []string
	if status != "" && status != "all" {
		conds = append(conds, "j.status = "+a.add(status))
	}
	if teamID > 0 {
		conds = append(conds, "j.project_team_id = "+a.add(teamID))
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + and(conds...)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT j.id, j.title, t.id, t.name, j.status, j.headcount, j.created_at`+cols+`,
		       count(c.id) FILTER (WHERE c.current_status IN `+inHand+` AND c.updated_at < `+staleP+`),
		       min(c.created_at) FILTER (WHERE c.current_status = '待审'),
		       max(c.updated_at),
		       count(c.id) FILTER (WHERE `+inWindow+`),
		       count(c.id) FILTER (WHERE `+inWindow+` AND `+reachedInterview+`),
		       count(c.id) FILTER (WHERE `+inWindow+` AND `+reachedOffer+`),
		       count(c.id) FILTER (WHERE `+inWindow+` AND `+reachedOnboarded+`),
		       count(c.id) FILTER (WHERE c.current_status = '待入职' AND EXISTS (SELECT 1 FROM offers o
		           WHERE o.candidate_id = c.id AND o.status = '已接受' AND o.onboard_date < `+todayP+`
		             AND o.id = (SELECT max(o2.id) FROM offers o2 WHERE o2.candidate_id = c.id AND o2.status = '已接受'))),
		       min(os.at)
		FROM job_vacancies j
		JOIN recruit_project_teams t ON t.id = j.project_team_id
		LEFT JOIN candidates c ON c.job_id = j.id AND `+candScope(ctx, &a, scopeStock)+`
		LEFT JOIN LATERAL (SELECT max(e.created_at) AS at FROM candidate_timeline_events e
			WHERE e.candidate_id = c.id AND e.event_type = 'Offer已发出'
			  AND EXISTS (SELECT 1 FROM offers o WHERE o.candidate_id = c.id AND o.status = '已发出')) os ON TRUE`+where+`
		GROUP BY j.id, t.id`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("jobs: %w", err)
	}
	defer rows.Close()
	out := []JobRow{}
	for rows.Next() {
		var j JobRow
		counts := make([]int, len(statusWords))
		var created time.Time
		var stale, fTotal, fItv, fOffer, fOnb, overdue int
		var oldestPending, oldestOffer *time.Time
		dest := []any{&j.JobID, &j.Title, &j.ProjectTeamID, &j.ProjectTeam, &j.Status, &j.Headcount, &created}
		for i := range counts {
			dest = append(dest, &counts[i])
		}
		dest = append(dest, &stale, &oldestPending, &j.LastActivityAt, &fTotal, &fItv, &fOffer, &fOnb, &overdue, &oldestOffer)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		j.StatusCounts = make([]StatusCount, len(statusWords))
		pending, active := 0, 0
		for i, st := range statusWords {
			j.StatusCounts[i] = StatusCount{Status: st, Count: counts[i]}
			switch st {
			case "待审":
				pending = counts[i]
				active += counts[i]
			case "待约面", "面试中", "待录用", "待入职":
				active += counts[i]
			case "已入职":
				j.Onboarded = counts[i]
			}
		}
		if j.LastActivityAt != nil {
			t := j.LastActivityAt.UTC()
			j.LastActivityAt = &t
		}
		j.StaleCount = stale
		j.Funnel = funnelFromCounts(fTotal, fItv, fOffer, fOnb)
		j.FillPct = pct1(j.Onboarded, j.Headcount)
		j.OpenDays = max(int(now.Sub(created).Hours()/24), 0)
		facts := jobFacts{Open: j.Status == "招聘中", Headcount: j.Headcount, Active: active, Stalled: stale, Pending: pending,
			OldestPendingDays: -1, Onboarded: j.Onboarded, OldestOfferWaitDays: -1, OnboardOverdue: overdue}
		if oldestPending != nil {
			facts.OldestPendingDays = int(now.Sub(*oldestPending).Hours() / 24)
		}
		if oldestOffer != nil {
			facts.OldestOfferWaitDays = int(now.Sub(*oldestOffer).Hours() / 24)
		}
		j.Flags = attentionFlags(facts)
		j.AttentionScore = attentionScore(j.Flags)
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortByAttention(out)
	return out, nil
}
