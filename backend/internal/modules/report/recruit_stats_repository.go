package report

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/dgt-saas/backend/internal/modules/district"
)

// The queries behind the overview, the daily, weekly and monthly reports and the list behind a funnel bar. Each
// says in a comment whether it is a "stock" or an "event" figure (see recruit_sql.go); every candidate condition
// comes from candScope.

// funnelCounts is the funnel of the candidates entered in [from, to) (a nil side is open): how many ever reached
// each level.
// stock: the people in the pipeline now, grouped by when they entered.
func (r *Repository) recruitFunnelCounts(ctx context.Context, from, to *time.Time) (total, interview, offer, onboarded int, err error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeStock)}, rangeConds("c.created_at", from, to, &a)...)...)
	err = r.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE `+reachedInterview+`),
		       count(*) FILTER (WHERE `+reachedOffer+`),
		       count(*) FILTER (WHERE `+reachedOnboarded+`)
		FROM candidates c WHERE `+where, a.vals...).Scan(&total, &interview, &offer, &onboarded)
	return
}

func (r *Repository) recruitFunnel(ctx context.Context, from, to *time.Time) ([]FunnelStage, error) {
	total, interview, offer, onboarded, err := r.recruitFunnelCounts(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("recruit funnel: %w", err)
	}
	return funnelFromCounts(total, interview, offer, onboarded), nil
}

// lastOnboardedAt is the lateral subquery giving the moment a candidate was last moved to 已入职 (the time line is the
// truth: updated_at changes with any edit), as "oa.at"; it is NULL for somebody never moved there.
const lastOnboardedAt = `LEFT JOIN LATERAL (SELECT max(e.created_at) AS at FROM candidate_timeline_events e
	WHERE e.candidate_id = c.id AND e.event_type = '状态变更' AND e.to_value = '已入职') oa ON TRUE`

// recruitTeamPerf is the project-team table for the candidates entered in [from, to): how many, how many are
// onboarded now, and the average days from entry to the last move to 已入职 (Beijing calendar days, not below 0 as
// rims). A candidate without a vacancy belongs to no team.
// stock: the people in the pipeline now.
func (r *Repository) recruitTeamPerf(ctx context.Context, from, to *time.Time) ([]TeamPerf, error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeStock)}, rangeConds("c.created_at", from, to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.name, count(*), count(*) FILTER (WHERE c.current_status = '已入职'),
		       avg(`+bjDay("oa.at")+` - `+bjDay("c.created_at")+`) FILTER (WHERE c.current_status = '已入职' AND oa.at IS NOT NULL)::float8
		FROM recruit_project_teams t
		JOIN job_vacancies j ON j.project_team_id = t.id
		JOIN candidates c ON c.job_id = j.id `+lastOnboardedAt+`
		WHERE `+where+`
		GROUP BY t.id, t.name`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("team performance: %w", err)
	}
	defer rows.Close()
	out := []TeamPerf{}
	for rows.Next() {
		var p TeamPerf
		var avg *float64
		if err := rows.Scan(&p.ProjectTeamID, &p.ProjectTeam, &p.Total, &p.Onboarded, &avg); err != nil {
			return nil, err
		}
		p.RatePct = pct1(p.Onboarded, p.Total)
		if avg != nil {
			p.AvgCycleDays = math.Max(round1(*avg), 0)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.RatePct != b.RatePct:
			return a.RatePct > b.RatePct
		case a.Onboarded != b.Onboarded:
			return a.Onboarded > b.Onboarded
		case a.ProjectTeam != b.ProjectTeam:
			return a.ProjectTeam < b.ProjectTeam
		}
		return a.ProjectTeamID < b.ProjectTeamID
	})
	return out, rows.Err()
}

// ---------------------------------------------------------------- the overview's figures

// recruitStatusCounts is the people in each status now, and how many of all of them entered since `since`.
// stock.
func (r *Repository) recruitStatusCounts(ctx context.Context, since time.Time) (map[string]int, int, error) {
	var a rqArgs
	sinceP := a.add(since)
	rows, err := r.pool.Query(ctx, `
		SELECT c.current_status, count(*), count(*) FILTER (WHERE c.created_at >= `+sinceP+`)
		FROM candidates c WHERE `+candScope(ctx, &a, scopeStock)+` GROUP BY c.current_status`, a.vals...)
	if err != nil {
		return nil, 0, fmt.Errorf("status counts: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	recent := 0
	for rows.Next() {
		var st string
		var n, rec int
		if err := rows.Scan(&st, &n, &rec); err != nil {
			return nil, 0, err
		}
		counts[st] = n
		recent += rec
	}
	return counts, recent, rows.Err()
}

// recruitOpenJobs is the number of vacancies that are hiring. A vacancy has no owner, so the recruitment scope
// does not limit it (the vacancy list is visible to everybody with recruit:view as well).
func (r *Repository) recruitOpenJobs(ctx context.Context) (n int, err error) {
	err = r.pool.QueryRow(ctx, `SELECT count(*) FROM job_vacancies WHERE status = '招聘中'`).Scan(&n)
	return
}

// recruitPendingSlots is the number of interviews still to come (slots, not people).
// event: an interview is a thing that was booked; the candidate being in the talent pool changes nothing about it.
func (r *Repository) recruitPendingSlots(ctx context.Context, now time.Time) (n int, err error) {
	var a rqArgs
	nowP := a.add(now)
	err = r.pool.QueryRow(ctx, `
		SELECT count(*) FROM interviews i JOIN candidates c ON c.id = i.candidate_id
		WHERE i.result = '待面试' AND i.appointment_time >= `+nowP+` AND `+candScope(ctx, &a, scopeEvent), a.vals...).Scan(&n)
	return
}

// recruitOffersAwaiting is the number of offers sent and not answered yet.
// stock: offers waiting on people who are in the pipeline now.
func (r *Repository) recruitOffersAwaiting(ctx context.Context) (n int, err error) {
	var a rqArgs
	err = r.pool.QueryRow(ctx, `
		SELECT count(*) FROM offers o JOIN candidates c ON c.id = o.candidate_id
		WHERE o.status = '已发出' AND `+candScope(ctx, &a, scopeStock), a.vals...).Scan(&n)
	return
}

// ---------------------------------------------------------------- the daily report

// recruitDaily is one Beijing day: resumes entered, interviews booked for it by result, and the lists of new
// resumes, interviews still pending and no-shows.
// event: everything is what happened on that day; the talent pool is not left out (a resume entered into the pool
// counts, shown apart from the pipeline's), and a person moved there later does not change the day.
func (r *Repository) recruitDaily(ctx context.Context, day time.Time) (*DailyReport, error) {
	from, to := dayRange{From: day, To: day}.bounds()
	rep := &DailyReport{Date: day.Format(dateFmt), NewResumeCandidates: []DayCandidate{}, PendingCandidates: []DayCandidate{}, NoShowCandidates: []DayCandidate{}}

	// resumes entered
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent)}, rangeConds("c.created_at", from, to, &a)...)...)
	if err := r.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+pipelineOnly+`) FROM candidates c WHERE `+where, a.vals...).
		Scan(&rep.NewResumes, &rep.NewPipeline); err != nil {
		return nil, fmt.Errorf("daily new resumes: %w", err)
	}
	rep.NewPool = rep.NewResumes - rep.NewPipeline
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.name, c.phone, j.title, c.ai_match_score, NULLIF(btrim(c.source), '')
		FROM candidates c LEFT JOIN job_vacancies j ON j.id = c.job_id
		WHERE `+where+` ORDER BY c.created_at DESC, c.id DESC LIMIT `+fmt.Sprint(maxDayList+1), a.vals...)
	if err != nil {
		return nil, fmt.Errorf("daily new resume list: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d DayCandidate
		if err := rows.Scan(&d.CandidateID, &d.Name, &d.Phone, &d.JobTitle, &d.AIScore, &d.Source); err != nil {
			return nil, err
		}
		rep.NewResumeCandidates = append(rep.NewResumeCandidates, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(rep.NewResumeCandidates) > maxDayList {
		rep.NewResumeCandidates, rep.NewResumeTruncated = rep.NewResumeCandidates[:maxDayList], true
	}

	// interviews booked for the day
	var ia rqArgs
	iwhere := and(append([]string{candScope(ctx, &ia, scopeEvent)}, rangeConds("i.appointment_time", from, to, &ia)...)...)
	irows, err := r.pool.Query(ctx, `
		SELECT i.result, count(*) FROM interviews i JOIN candidates c ON c.id = i.candidate_id
		WHERE `+iwhere+` GROUP BY i.result`, ia.vals...)
	if err != nil {
		return nil, fmt.Errorf("daily interviews: %w", err)
	}
	defer irows.Close()
	for irows.Next() {
		var res string
		var n int
		if err := irows.Scan(&res, &n); err != nil {
			return nil, err
		}
		switch res {
		case "通过":
			rep.PassedCount = n
		case "未通过":
			rep.FailedCount = n
		case "爽约":
			rep.NoShowCount = n
		case "待面试":
			rep.PendingCount = n
		}
	}
	if err := irows.Err(); err != nil {
		return nil, err
	}
	irows.Close()
	rep.InterviewsHeld = rep.PassedCount + rep.FailedCount + rep.NoShowCount

	if rep.PendingCandidates, rep.PendingTruncated, err = r.recruitDayInterviews(ctx, from, to, "待面试"); err != nil {
		return nil, err
	}
	if rep.NoShowCandidates, rep.NoShowTruncated, err = r.recruitDayInterviews(ctx, from, to, "爽约"); err != nil {
		return nil, err
	}
	return rep, nil
}

// recruitDayInterviews lists the interviews of the day with one result, earliest first, at most maxDayList.
// event.
func (r *Repository) recruitDayInterviews(ctx context.Context, from, to *time.Time, result string) ([]DayCandidate, bool, error) {
	var a rqArgs
	resP := a.add(result)
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "i.result = " + resP}, rangeConds("i.appointment_time", from, to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.name, c.phone, j.title, i.interviewer_name, i.round_number, i.appointment_time, i.meeting_link
		FROM interviews i JOIN candidates c ON c.id = i.candidate_id LEFT JOIN job_vacancies j ON j.id = c.job_id
		WHERE `+where+` ORDER BY i.appointment_time, i.id LIMIT `+fmt.Sprint(maxDayList+1), a.vals...)
	if err != nil {
		return nil, false, fmt.Errorf("day interviews: %w", err)
	}
	defer rows.Close()
	out := []DayCandidate{}
	for rows.Next() {
		var d DayCandidate
		var at time.Time
		if err := rows.Scan(&d.CandidateID, &d.Name, &d.Phone, &d.JobTitle, &d.Interviewer, &d.Round, &at, &d.MeetingLink); err != nil {
			return nil, false, err
		}
		at = at.UTC() // pgx hands back the server's zone; the API speaks UTC
		d.AppointmentTime = &at
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(out) > maxDayList {
		return out[:maxDayList], true, nil
	}
	return out, false, nil
}

// ---------------------------------------------------------------- the weekly and monthly reports

// recruitIntakeCounts is the resumes entered in [from, to): all, and those in the pipeline now.
// event: a resume entered is a thing that happened, the talent pool included.
func (r *Repository) recruitIntakeCounts(ctx context.Context, from, to time.Time) (total, pipeline int, err error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent)}, rangeConds("c.created_at", &from, &to, &a)...)...)
	err = r.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+pipelineOnly+`) FROM candidates c WHERE `+where, a.vals...).Scan(&total, &pipeline)
	if err != nil {
		err = fmt.Errorf("intake counts: %w", err)
	}
	return
}

// recruitTrend is the resumes entered per Beijing day of [from, to), split into pipeline and pool.
// event.
func (r *Repository) recruitTrend(ctx context.Context, firstDay time.Time, days int) ([]TrendDay, error) {
	r0, r1 := dayRange{From: firstDay, To: addDays(firstDay, days-1)}.bounds()
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent)}, rangeConds("c.created_at", r0, r1, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT `+bjDay("c.created_at")+`, count(*), count(*) FILTER (WHERE `+pipelineOnly+`)
		FROM candidates c WHERE `+where+` GROUP BY 1`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("resume trend: %w", err)
	}
	defer rows.Close()
	type pair struct{ all, pipe int }
	byDay := map[string]pair{}
	for rows.Next() {
		var d time.Time
		var p pair
		if err := rows.Scan(&d, &p.all, &p.pipe); err != nil {
			return nil, err
		}
		byDay[d.Format(dateFmt)] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TrendDay, days)
	for i := range out {
		d := addDays(firstDay, i).Format(dateFmt)
		p := byDay[d]
		out[i] = TrendDay{Date: d, Count: p.all, Pipeline: p.pipe, Pool: p.all - p.pipe}
	}
	return out, nil
}

// recruitRoundBreakdown counts the interviews of [from, to) whose result is recorded (the pending ones are not done
// yet; the undecided ones are, as in rims) by round, 4 and above together.
// event.
func (r *Repository) recruitRoundBreakdown(ctx context.Context, from, to time.Time) (InterviewBreakdown, error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "i.result <> '待面试'"}, rangeConds("i.appointment_time", &from, &to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT LEAST(i.round_number, 4), count(*) FROM interviews i JOIN candidates c ON c.id = i.candidate_id
		WHERE `+where+` GROUP BY 1`, a.vals...)
	if err != nil {
		return InterviewBreakdown{}, fmt.Errorf("round breakdown: %w", err)
	}
	defer rows.Close()
	var b InterviewBreakdown
	for rows.Next() {
		var round, n int
		if err := rows.Scan(&round, &n); err != nil {
			return b, err
		}
		switch round {
		case 1:
			b.Round1 = n
		case 2:
			b.Round2 = n
		case 3:
			b.Round3 = n
		default:
			b.Round4Plus = n
		}
	}
	return b, rows.Err()
}

// recruitEventCounts are the event figures the signals compare, for [from, to).
// event.
func (r *Repository) recruitEventCounts(ctx context.Context, from, to time.Time) (eventCounts, error) {
	var c eventCounts
	var err error
	if c.Intake, _, err = r.recruitIntakeCounts(ctx, from, to); err != nil {
		return c, err
	}
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent)}, rangeConds("i.appointment_time", &from, &to, &a)...)...)
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE i.result = '通过'), count(*) FILTER (WHERE i.result = '未通过'), count(*) FILTER (WHERE i.result = '爽约')
		FROM interviews i JOIN candidates c ON c.id = i.candidate_id WHERE `+where, a.vals...).Scan(&c.IvPass, &c.IvFail, &c.IvNoShow); err != nil {
		return c, fmt.Errorf("interview counts: %w", err)
	}
	var oa rqArgs
	owhere := and(append([]string{candScope(ctx, &oa, scopeEvent), "o.status IN ('已接受', '已拒绝')"}, rangeConds(offerDecidedAt, &from, &to, &oa)...)...)
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE o.status = '已接受'), count(*) FILTER (WHERE o.status = '已拒绝')
		FROM offers o JOIN candidates c ON c.id = o.candidate_id WHERE `+owhere, oa.vals...).Scan(&c.OfferAccepted, &c.OfferDeclined); err != nil {
		return c, fmt.Errorf("offer counts: %w", err)
	}
	return c, nil
}

// offerDecidedAt is when an offer was answered: the candidate's own decision time through the link, else the time
// HR marked it (a decided offer cannot be edited any more, so its updated_at is that time).
const offerDecidedAt = "COALESCE(o.candidate_decided_at, o.updated_at)"

// recruitOnboardedInRange counts the candidates whose last move to 已入职 is in [from, to) and who are onboarded
// now (a later reversal drops them: rims' definition of "hired this month").
// event: the hire is a thing that happened, whether the person stands in the pipeline or the pool today.
func (r *Repository) recruitOnboardedInRange(ctx context.Context, from, to time.Time) (n int, err error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "c.current_status = '已入职'"}, rangeConds("oa.at", &from, &to, &a)...)...)
	err = r.pool.QueryRow(ctx, `SELECT count(*) FROM candidates c `+lastOnboardedAt+` WHERE `+where, a.vals...).Scan(&n)
	if err != nil {
		err = fmt.Errorf("onboarded in range: %w", err)
	}
	return
}

// recruitJobCycles is, per vacancy, the people onboarded in [from, to) and their average days from entry to the
// last move to 已入职 (Beijing calendar days, at least 1 each, as rims). Grouped by the vacancy, not by its title:
// two project teams can have a vacancy of the same name.
// event.
func (r *Repository) recruitJobCycles(ctx context.Context, from, to time.Time) ([]JobCycle, error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeEvent), "c.current_status = '已入职'"}, rangeConds("oa.at", &from, &to, &a)...)...)
	rows, err := r.pool.Query(ctx, `
		SELECT j.id, j.title, t.name, count(*), avg(GREATEST(`+bjDay("oa.at")+` - `+bjDay("c.created_at")+`, 1))::float8
		FROM candidates c JOIN job_vacancies j ON j.id = c.job_id JOIN recruit_project_teams t ON t.id = j.project_team_id `+lastOnboardedAt+`
		WHERE `+where+` GROUP BY j.id, j.title, t.name ORDER BY count(*) DESC, j.title, j.id`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("job cycles: %w", err)
	}
	defer rows.Close()
	out := []JobCycle{}
	for rows.Next() {
		var c JobCycle
		var avg float64
		if err := rows.Scan(&c.JobID, &c.JobTitle, &c.ProjectTeam, &c.OnboardedCount, &avg); err != nil {
			return nil, err
		}
		c.AvgDays = round1(avg)
		out = append(out, c)
	}
	return out, rows.Err()
}

// recruitProfiles reads the expected salary and the years of experience of the candidates entered in [from, to).
// stock: a profile of the people being worked on; resumes in the talent pool have no vacancy their salary or
// years were checked against.
func (r *Repository) recruitProfiles(ctx context.Context, from, to time.Time) (salary []string, years []*int, err error) {
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeStock)}, rangeConds("c.created_at", &from, &to, &a)...)...)
	rows, err := r.pool.Query(ctx, `SELECT c.expected_salary, c.years_of_experience FROM candidates c WHERE `+where, a.vals...)
	if err != nil {
		return nil, nil, fmt.Errorf("profiles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		var y *int
		if err := rows.Scan(&s, &y); err != nil {
			return nil, nil, err
		}
		salary, years = append(salary, s), append(years, y)
	}
	return salary, years, rows.Err()
}

// ---------------------------------------------------------------- the list behind a funnel bar

// recruitFunnelCandidates lists the people of one funnel level (or those lost on the way to it) among the
// candidates entered in [from, to), newest first, with the total. It takes its condition from funnelCondition, the
// same as the funnel's counts.
// stock: like the funnel.
func (r *Repository) recruitFunnelCandidates(ctx context.Context, stage string, loss bool, from, to *time.Time, page, pageSize int) (*FunnelCandidatePage, error) {
	out := &FunnelCandidatePage{Items: []FunnelCandidate{}, Page: page, PageSize: pageSize}
	cond, none := funnelCondition(stage, loss)
	if none {
		return out, nil
	}
	var a rqArgs
	where := and(append([]string{candScope(ctx, &a, scopeStock), "(" + cond + ")"}, rangeConds("c.created_at", from, to, &a)...)...)
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM candidates c WHERE `+where, a.vals...).Scan(&out.Total); err != nil {
		return nil, fmt.Errorf("funnel candidates count: %w", err)
	}
	limit, offset := a.add(pageSize), a.add((page-1)*pageSize)
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.name, c.phone, c.current_status, j.title, COALESCE(c.base_city, ''), c.district_code
		FROM candidates c LEFT JOIN job_vacancies j ON j.id = c.job_id
		WHERE `+where+` ORDER BY c.created_at DESC, c.id DESC LIMIT `+limit+` OFFSET `+offset, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("funnel candidates: %w", err)
	}
	defer rows.Close()
	codes := []*string{}
	for rows.Next() {
		var f FunnelCandidate
		var code *string // the code is not part of the answer: it only says how to word the Base地
		if err := rows.Scan(&f.CandidateID, &f.Name, &f.Phone, &f.CurrentStatus, &f.JobTitle, &f.BaseCity, &code); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, f)
		codes = append(codes, code)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.loadFunnelDistricts(ctx, out.Items, codes); err != nil {
		return nil, err
	}
	return out, nil
}

// loadFunnelDistricts fills DistrictName and DistrictNameEn on the rows of the list with one query, through the
// district package, so the report words a stored code the way every other screen does ("浙江 / 杭州" for a city,
// "香港" for a province, and "Zhejiang / Hangzhou" / "Hong Kong" in English). codes is the dictionary code of each
// row of items, in the same order; a row without one is left alone.
func (r *Repository) loadFunnelDistricts(ctx context.Context, items []FunnelCandidate, codes []*string) error {
	present := make([]string, 0, len(codes))
	for _, c := range codes {
		if c != nil {
			present = append(present, *c)
		}
	}
	if len(present) == 0 {
		return nil
	}
	names, err := district.NamesOf(ctx, r.pool, present)
	if err != nil {
		return fmt.Errorf("funnel candidates district names: %w", err)
	}
	for i, c := range codes {
		if c == nil {
			continue
		}
		if name, ok := names[*c]; ok {
			items[i].DistrictName = name.Zh
			items[i].DistrictNameEn = name.En
		}
	}
	return nil
}
