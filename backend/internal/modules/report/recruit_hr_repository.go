package report

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

// hrCounts are one recruiter's numbers as the queries find them.
type hrCounts struct {
	newResumes, newPipeline, newPool, cohortOnboarded int // event
	scheduled, passed, failed                         int // event
	offersSent, onboarded                             int // event
	active, pendingReview, stale                      int // stock
}

// recruitHRCounts reads every recruiter's numbers: the output of the window since `since` (event figures) and
// the load as of now (stock figures, with those in hand that have not been touched since staleCutoff counted as
// stalled). The keys are user ids.
//
// A candidate belongs to the person who entered it (created_by_user_id, which never changes), an interview to the
// person who recorded it, an offer to the person who sent it (the operator of its Offer已发出 event). Every one of
// them goes through its candidate and the request's scope, so a recruiter's own scope shows only their own
// numbers, and a department manager's only their department's.
func (r *Repository) recruitHRCounts(ctx context.Context, since, staleCutoff time.Time) (map[string]*hrCounts, error) {
	out := map[string]*hrCounts{}
	get := func(id string) *hrCounts {
		c := out[id]
		if c == nil {
			c = &hrCounts{}
			out[id] = c
		}
		return c
	}

	// resumes entered (event) and the load in hand (stock), by the person who entered them
	{
		var a rqArgs
		sinceP, staleP := a.add(since), a.add(staleCutoff)
		rows, err := r.pool.Query(ctx, `
			SELECT c.created_by_user_id,
			       count(*) FILTER (WHERE c.created_at >= `+sinceP+`),                                                            -- event
			       count(*) FILTER (WHERE c.created_at >= `+sinceP+` AND `+pipelineOnly+`),                                       -- event
			       count(*) FILTER (WHERE c.created_at >= `+sinceP+` AND c.current_status = '已入职'),                             -- event: the cohort
			       count(*) FILTER (WHERE c.current_status IN `+inHand+` AND `+pipelineOnly+`),                                   -- stock
			       count(*) FILTER (WHERE c.current_status = '待审' AND `+pipelineOnly+`),                                        -- stock
			       count(*) FILTER (WHERE c.current_status IN `+inHand+` AND c.updated_at < `+staleP+` AND `+pipelineOnly+`)      -- stock
			FROM candidates c
			WHERE `+and(candScope(ctx, &a, scopeEvent), "c.created_by_user_id IS NOT NULL")+`
			GROUP BY c.created_by_user_id`, a.vals...)
		if err != nil {
			return nil, fmt.Errorf("hr candidates: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var newAll, newPipe, cohort, active, pending, stale int
			if err := rows.Scan(&id, &newAll, &newPipe, &cohort, &active, &pending, &stale); err != nil {
				return nil, err
			}
			c := get(id)
			c.newResumes, c.newPipeline, c.newPool, c.cohortOnboarded = newAll, newPipe, newAll-newPipe, cohort
			c.active, c.pendingReview, c.stale = active, pending, stale
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}

	// interviews recorded in the window (event), by the person who recorded them
	{
		var a rqArgs
		where := and(append([]string{candScope(ctx, &a, scopeEvent), datascopeCond(ctx, "i.recorded_by_user_id", &a)}, rangeConds("i.created_at", &since, nil, &a)...)...)
		rows, err := r.pool.Query(ctx, `
			SELECT i.recorded_by_user_id, count(*), count(*) FILTER (WHERE i.result = '通过'), count(*) FILTER (WHERE i.result = '未通过')
			FROM interviews i JOIN candidates c ON c.id = i.candidate_id WHERE `+where+` GROUP BY i.recorded_by_user_id`, a.vals...)
		if err != nil {
			return nil, fmt.Errorf("hr interviews: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var n, pass, fail int
			if err := rows.Scan(&id, &n, &pass, &fail); err != nil {
				return nil, err
			}
			c := get(id)
			c.scheduled, c.passed, c.failed = n, pass, fail
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}

	// offers sent in the window (event): the Offer已发出 events, by who sent them. rims counted the offers created
	// in the window that are not drafts, which also counts an offer drafted long ago and sent now in the wrong
	// window, and one withdrawn from a draft that was never sent.
	{
		var a rqArgs
		where := and(append([]string{candScope(ctx, &a, scopeEvent), "e.event_type = 'Offer已发出'", "e.operator_user_id IS NOT NULL", datascopeCond(ctx, "e.operator_user_id", &a)},
			rangeConds("e.created_at", &since, nil, &a)...)...)
		rows, err := r.pool.Query(ctx, `
			SELECT e.operator_user_id, count(*) FROM candidate_timeline_events e JOIN candidates c ON c.id = e.candidate_id
			WHERE `+where+` GROUP BY e.operator_user_id`, a.vals...)
		if err != nil {
			return nil, fmt.Errorf("hr offers: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				return nil, err
			}
			get(id).offersSent = n
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}

	// people whose last move to 已入职 is in the window and who are onboarded now (event), by the person who entered
	// the candidate: the rule of the monthly report, so a hire that was reversed is not counted
	{
		var a rqArgs
		where := and(append([]string{candScope(ctx, &a, scopeEvent), "c.current_status = '已入职'", "c.created_by_user_id IS NOT NULL"},
			rangeConds("oa.at", &since, nil, &a)...)...)
		rows, err := r.pool.Query(ctx, `
			SELECT c.created_by_user_id, count(*) FROM candidates c `+lastOnboardedAt+`
			WHERE `+where+` GROUP BY c.created_by_user_id`, a.vals...)
		if err != nil {
			return nil, fmt.Errorf("hr onboarded: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				return nil, err
			}
			get(id).onboarded = n
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// hrUser is a row of the recruiters' list.
type hrUser struct{ id, name string }

// recruitHRRoster lists the people the table shows even when they did nothing: active users whose role may edit
// recruitment data, administrators left out. The list is limited by the request's scope like the numbers are: a
// recruiter who sees their own candidates sees only themselves, a department manager their department's people.
func (r *Repository) recruitHRRoster(ctx context.Context) ([]hrUser, error) {
	var a rqArgs
	where := and(
		"u.deleted_at IS NULL", "u.status = 'active'",
		`EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id JOIN permissions p ON p.id = rp.permission_id
			WHERE ur.user_id = u.id AND p.code = 'recruit:edit')`,
		`NOT EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND r.code = 'admin')`,
		datascopeCond(ctx, "u.id", &a),
	)
	rows, err := r.pool.Query(ctx, `SELECT u.id, u.name FROM users u WHERE `+where+` ORDER BY u.id`, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("hr roster: %w", err)
	}
	defer rows.Close()
	var out []hrUser
	for rows.Next() {
		var u hrUser
		if err := rows.Scan(&u.id, &u.name); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// datascopeCond limits a user id column to the request's recruitment scope: everybody for "all", the user for
// "own", the user and the people of their departments for "department", nobody without a scope (users are not
// candidates: no recycle bin, no pipeline).
func datascopeCond(ctx context.Context, col string, a *rqArgs) string {
	cond := datascope.OwnerCondition(ctx, col, a.add)
	if cond == "" {
		return "TRUE"
	}
	return cond
}

// recruitUserNames looks up the names of the given users (a user who left may be gone: the caller falls back to the
// id).
func (r *Repository) recruitUserNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("user names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// recruitHRPerformance assembles the efficiency table.
func (r *Repository) recruitHRPerformance(ctx context.Context, now time.Time, days, staleDays int) (*HRPerformance, error) {
	since := now.AddDate(0, 0, -days)
	counts, err := r.recruitHRCounts(ctx, since, now.AddDate(0, 0, -staleDays))
	if err != nil {
		return nil, err
	}
	roster, err := r.recruitHRRoster(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, u := range roster {
		names[u.id] = u.name
	}
	var missing []string
	ids := map[string]bool{}
	for _, u := range roster {
		ids[u.id] = true
	}
	for id := range counts {
		if !ids[id] {
			ids[id] = true
			missing = append(missing, id)
		}
	}
	found, err := r.recruitUserNames(ctx, missing)
	if err != nil {
		return nil, err
	}
	for _, id := range missing {
		if n, ok := found[id]; ok {
			names[id] = n
		} else {
			names[id] = id // an account that is gone: its candidates keep the id it entered them with
		}
	}

	res := &HRPerformance{Days: days, StaleDays: staleDays, Rows: []HRPerfRow{}}
	cohort := 0
	for id := range ids {
		c := counts[id]
		if c == nil {
			c = &hrCounts{}
		}
		row := HRPerfRow{
			UserID: id, UserName: names[id],
			NewResumes: c.newResumes, NewResumesPipeline: c.newPipeline, NewResumesPool: c.newPool,
			InterviewsScheduled: c.scheduled, InterviewsPassed: c.passed, InterviewsFailed: c.failed,
			InterviewPassRatePct: ratePtr(c.passed, c.passed+c.failed),
			OffersSent:           c.offersSent, Onboarded: c.onboarded,
			ResumeToOnboardRatePct: ratePtr(c.cohortOnboarded, c.newResumes),
			ActiveCandidates:       c.active, PendingReview: c.pendingReview, StaleCandidates: c.stale,
		}
		res.Rows = append(res.Rows, row)
		res.TeamNewResumes += c.newResumes
		res.TeamOnboarded += c.onboarded
		res.TeamStaleCandidates += c.stale
		cohort += c.cohortOnboarded
		if c.newResumes > 0 || c.scheduled > 0 || c.offersSent > 0 || c.onboarded > 0 {
			res.ActiveUserCount++
		}
	}
	res.TeamResumeToOnboardPct = ratePtr(cohort, res.TeamNewResumes)
	sort.SliceStable(res.Rows, func(i, j int) bool {
		a, b := res.Rows[i], res.Rows[j]
		switch {
		case a.NewResumes != b.NewResumes:
			return a.NewResumes > b.NewResumes
		case a.Onboarded != b.Onboarded:
			return a.Onboarded > b.Onboarded
		case a.UserName != b.UserName:
			return a.UserName < b.UserName
		}
		return a.UserID < b.UserID
	})
	return res, nil
}

// ratePtr is num/den as a percentage with one decimal, or nil when there is nobody to divide by.
func ratePtr(num, den int) *float64 {
	if den <= 0 {
		return nil
	}
	v := pct1(num, den)
	return &v
}
