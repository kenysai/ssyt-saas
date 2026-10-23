package report

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/recruit"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
)

// RecruitDeps are what the recruitment reports need besides the database: the recruitment service (the pending
// onboarding overview, so the dashboard shows the same four numbers as its page), the AI settings and the
// generation client of the insight.
type RecruitDeps struct {
	Recruit  *recruit.Service
	Settings *recruit.SettingsStore
	AI       InsightAI
	Log      *zap.Logger
}

// RecruitReports builds the recruitment reports: the dashboard, the efficiency table, the daily, weekly and monthly
// reports, the analysis tab and the AI insight. Every figure goes through the request's recruitment scope and the
// stock/event rules (recruit_sql.go); the answers are cached for a short time per scope (recruit_cache.go).
type RecruitReports struct {
	repo  *Repository
	deps  RecruitDeps
	cache *recruitCache
	now   func() time.Time
	ins   *insightService
}

func newRecruitReports(repo *Repository, deps RecruitDeps) *RecruitReports {
	if deps.Log == nil {
		deps.Log = zap.NewNop()
	}
	rr := &RecruitReports{repo: repo, deps: deps, cache: newRecruitCache(), now: time.Now}
	rr.ins = newInsightService(rr)
	return rr
}

// cachedAs returns the report named name, from the cache when it holds a live copy for this scope. The parameters
// are the normalised query of the request; fresh recomputes it. The computation runs detached from the request's
// cancellation (another request may be waiting for it) but keeps its values, the scope included.
func cachedAs[T any](rr *RecruitReports, ctx context.Context, name string, ttl time.Duration, params map[string]string, fresh bool,
	compute func(ctx context.Context) (*T, error)) (*T, error) {
	owner, ok := datascope.OwnerFrom(ctx)
	key := cacheKey(name, params, scopeFingerprint(owner, ok))
	v, err := rr.cache.do(key, ttl, fresh, func() (any, error) {
		res, err := compute(context.WithoutCancel(ctx))
		if err != nil || res == nil {
			return nil, err
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*T), nil
}

// today is the Beijing calendar day now.
func (rr *RecruitReports) today() time.Time { return bizdate.Today(rr.now()) }

func rangeParams(r dayRange) map[string]string {
	p := map[string]string{}
	if !r.From.IsZero() {
		p["date_from"] = r.From.Format(dateFmt)
	}
	if !r.To.IsZero() {
		p["date_to"] = r.To.Format(dateFmt)
	}
	return p
}

// Overview is the dashboard. The date range limits the funnel and the team table only (the figures at the top are
// "now" figures).
func (rr *RecruitReports) Overview(ctx context.Context, rng dayRange, fresh bool) (*Overview, error) {
	return cachedAs(rr, ctx, "overview", ttlOverview, rangeParams(rng), fresh, func(ctx context.Context) (*Overview, error) {
		now := rr.now()
		from, to := rng.bounds()
		ov := &Overview{}
		counts, recent, err := rr.repo.recruitStatusCounts(ctx, now.AddDate(0, 0, -30))
		if err != nil {
			return nil, err
		}
		for _, st := range statusWords {
			ov.StatusDistribution = append(ov.StatusDistribution, StatusCount{Status: st, Count: counts[st]})
		}
		ov.KPI.RecentResumes30d = recent
		ov.KPI.InterviewingCandidates = counts["面试中"]
		ov.KPI.TotalOnboarded = counts["已入职"]
		if ov.KPI.OpenJobs, err = rr.repo.recruitOpenJobs(ctx); err != nil {
			return nil, err
		}
		if ov.KPI.PendingInterviewSlots, err = rr.repo.recruitPendingSlots(ctx, now); err != nil {
			return nil, err
		}
		if ov.KPI.OffersAwaitingDecision, err = rr.repo.recruitOffersAwaiting(ctx); err != nil {
			return nil, err
		}
		// the same four numbers as the pending-onboarding page
		page, err := rr.deps.Recruit.OnboardingOverview(ctx, &recruit.OnboardingFilter{Page: 1, PageSize: 1})
		if err != nil {
			return nil, err
		}
		ov.KPI.Onboarding = OnboardingKPI{Overdue: page.OverdueCount, Within7: page.Within7Count, NoDate: page.PendingDateCount, Total: page.TotalCount}
		if ov.Funnel, err = rr.repo.recruitFunnel(ctx, from, to); err != nil {
			return nil, err
		}
		if ov.TeamPerformance, err = rr.repo.recruitTeamPerf(ctx, from, to); err != nil {
			return nil, err
		}
		return ov, nil
	})
}

// HRPerformance is the efficiency table of the last `days` days.
func (rr *RecruitReports) HRPerformance(ctx context.Context, days, staleDays int, fresh bool) (*HRPerformance, error) {
	params := map[string]string{"days": itoa(days), "stale_days": itoa(staleDays)}
	return cachedAs(rr, ctx, "hr-performance", ttlHRPerf, params, fresh, func(ctx context.Context) (*HRPerformance, error) {
		return rr.repo.recruitHRPerformance(ctx, rr.now(), days, staleDays)
	})
}

// Daily is the report of one Beijing day.
func (rr *RecruitReports) Daily(ctx context.Context, day time.Time, fresh bool) (*DailyReport, error) {
	return cachedAs(rr, ctx, "daily", ttlDaily, map[string]string{"day": day.Format(dateFmt)}, fresh, func(ctx context.Context) (*DailyReport, error) {
		return rr.repo.recruitDaily(ctx, day)
	})
}

// signalsFor compares [from, to) with the eight periods of the same length before it, as `periods` steps back by
// the given function (a week is 7 days, a month a calendar month).
func (rr *RecruitReports) signalsFor(ctx context.Context, from, to, baseFrom time.Time) ([]Signal, error) {
	cur, err := rr.repo.recruitEventCounts(ctx, from, to)
	if err != nil {
		return nil, err
	}
	base, err := rr.repo.recruitEventCounts(ctx, baseFrom, from)
	if err != nil {
		return nil, err
	}
	sigs := detectSignals(cur, base)
	if to.After(rr.now()) { // the period is not over: its intake so far is no drop against whole periods
		kept := sigs[:0]
		for _, s := range sigs {
			if s.Code != SignalIntakeDrop {
				kept = append(kept, s)
			}
		}
		sigs = kept
	}
	return sigs, nil
}

// Weekly is the report of the week (Monday to Sunday) the given day is in.
func (rr *RecruitReports) Weekly(ctx context.Context, anyDay time.Time, fresh bool) (*WeeklyReport, error) {
	ws := mondayOf(anyDay)
	return cachedAs(rr, ctx, "weekly", ttlWeekly, map[string]string{"week_start": ws.Format(dateFmt)}, fresh, func(ctx context.Context) (*WeeklyReport, error) {
		return rr.buildWeekly(ctx, ws)
	})
}

func (rr *RecruitReports) buildWeekly(ctx context.Context, ws time.Time) (*WeeklyReport, error) {
	we := addDays(ws, 6)
	from, to := dayStart(ws), dayStart(addDays(ws, 7))
	rep := &WeeklyReport{WeekStart: ws.Format(dateFmt), WeekEnd: we.Format(dateFmt)}
	var err error
	if rep.TotalNewResumes, rep.TotalNewPipeline, err = rr.repo.recruitIntakeCounts(ctx, from, to); err != nil {
		return nil, err
	}
	rep.TotalNewPool = rep.TotalNewResumes - rep.TotalNewPipeline
	if rep.Funnel, err = rr.repo.recruitFunnel(ctx, &from, &to); err != nil {
		return nil, err
	}
	if rep.TeamPerformance, err = rr.repo.recruitTeamPerf(ctx, &from, &to); err != nil {
		return nil, err
	}
	if rep.DailyResumesTrend, err = rr.repo.recruitTrend(ctx, ws, 7); err != nil {
		return nil, err
	}
	if rep.InterviewBreakdown, err = rr.repo.recruitRoundBreakdown(ctx, from, to); err != nil {
		return nil, err
	}
	if rep.Signals, err = rr.signalsFor(ctx, from, to, dayStart(addDays(ws, -7*signalBaselinePeri))); err != nil {
		return nil, err
	}
	return rep, nil
}

// Monthly is the report of the month that starts on first.
func (rr *RecruitReports) Monthly(ctx context.Context, first time.Time, fresh bool) (*MonthlyReport, error) {
	return cachedAs(rr, ctx, "monthly", ttlMonthly, map[string]string{"month": first.Format(monthFmt)}, fresh, func(ctx context.Context) (*MonthlyReport, error) {
		return rr.buildMonthly(ctx, first)
	})
}

func (rr *RecruitReports) buildMonthly(ctx context.Context, first time.Time) (*MonthlyReport, error) {
	from, to := dayStart(first), dayStart(first.AddDate(0, 1, 0))
	rep := &MonthlyReport{Month: first.Format(monthFmt)}
	var err error
	if rep.TotalNewResumes, rep.TotalNewPipeline, err = rr.repo.recruitIntakeCounts(ctx, from, to); err != nil {
		return nil, err
	}
	rep.TotalNewPool = rep.TotalNewResumes - rep.TotalNewPipeline
	if rep.TotalOnboarded, err = rr.repo.recruitOnboardedInRange(ctx, from, to); err != nil {
		return nil, err
	}
	if rep.AvgCycleDaysByJob, err = rr.repo.recruitJobCycles(ctx, from, to); err != nil {
		return nil, err
	}
	salaries, years, err := rr.repo.recruitProfiles(ctx, from, to)
	if err != nil {
		return nil, err
	}
	salaryCount, expCount := map[string]int{}, map[string]int{}
	for i := range salaries {
		salaryCount[salaryBucket(salaries[i])]++
		expCount[experienceBucket(years[i])]++
	}
	for _, b := range salaryOrder {
		rep.SalaryDistribution = append(rep.SalaryDistribution, BucketCount{Bucket: b, Count: salaryCount[b]})
	}
	for _, b := range experienceOrder {
		rep.ExperienceDistribution = append(rep.ExperienceDistribution, BucketCount{Bucket: b, Count: expCount[b]})
	}
	if rep.TeamPerformance, err = rr.repo.recruitTeamPerf(ctx, &from, &to); err != nil {
		return nil, err
	}
	if rep.Signals, err = rr.signalsFor(ctx, from, to, dayStart(first.AddDate(0, -signalBaselinePeri, 0))); err != nil {
		return nil, err
	}
	return rep, nil
}

// FunnelCandidates lists the people behind one funnel bar.
func (rr *RecruitReports) FunnelCandidates(ctx context.Context, stage string, loss bool, rng dayRange, page, pageSize int, fresh bool) (*FunnelCandidatePage, error) {
	params := rangeParams(rng)
	params["stage"], params["page"], params["page_size"] = stage, itoa(page), itoa(pageSize)
	if loss {
		params["loss"] = "1"
	}
	return cachedAs(rr, ctx, "funnel-candidates", ttlFunnelCds, params, fresh, func(ctx context.Context) (*FunnelCandidatePage, error) {
		from, to := rng.bounds()
		return rr.repo.recruitFunnelCandidates(ctx, stage, loss, from, to, page, pageSize)
	})
}

// analysisParams is the cache key of the analysis tab's reports.
func analysisParams(rng dayRange, extra ...string) map[string]string {
	p := rangeParams(rng)
	for i := 0; i+1 < len(extra); i += 2 {
		p[extra[i]] = extra[i+1]
	}
	return p
}

func analysisBounds(rng dayRange) (from, to time.Time) {
	f, t := rng.bounds()
	return *f, *t // the analysis windows are always closed
}

func (rr *RecruitReports) TimeToHire(ctx context.Context, rng dayRange, groupBy string, fresh bool) (*TimeToHire, error) {
	return cachedAs(rr, ctx, "time-to-hire", ttlAnalysis, analysisParams(rng, "group_by", groupBy), fresh, func(ctx context.Context) (*TimeToHire, error) {
		from, to := analysisBounds(rng)
		return rr.repo.recruitTimeToHire(ctx, from, to, groupBy)
	})
}

func (rr *RecruitReports) Interviews(ctx context.Context, rng dayRange, groupBy string, fresh bool) (*InterviewAnalysis, error) {
	return cachedAs(rr, ctx, "interviews", ttlAnalysis, analysisParams(rng, "group_by", groupBy), fresh, func(ctx context.Context) (*InterviewAnalysis, error) {
		from, to := analysisBounds(rng)
		return rr.repo.recruitInterviewAnalysis(ctx, from, to, groupBy)
	})
}

func (rr *RecruitReports) Offers(ctx context.Context, rng dayRange, groupBy string, fresh bool) (*OfferAnalysis, error) {
	return cachedAs(rr, ctx, "offers", ttlAnalysis, analysisParams(rng, "group_by", groupBy), fresh, func(ctx context.Context) (*OfferAnalysis, error) {
		from, to := analysisBounds(rng)
		return rr.repo.recruitOfferAnalysis(ctx, from, to, groupBy)
	})
}

func (rr *RecruitReports) Sources(ctx context.Context, rng dayRange, fresh bool) (*SourceAnalysis, error) {
	return cachedAs(rr, ctx, "sources", ttlAnalysis, analysisParams(rng), fresh, func(ctx context.Context) (*SourceAnalysis, error) {
		from, to := analysisBounds(rng)
		return rr.repo.recruitSources(ctx, from, to)
	})
}

// Jobs is the job view: status is a vacancy status or "all", teamID 0 means every team.
func (rr *RecruitReports) Jobs(ctx context.Context, rng dayRange, status string, teamID, staleDays int, fresh bool) (*JobAnalysis, error) {
	params := analysisParams(rng, "status", status, "project_team_id", itoa(teamID), "stale_days", itoa(staleDays))
	return cachedAs(rr, ctx, "jobs", ttlAnalysis, params, fresh, func(ctx context.Context) (*JobAnalysis, error) {
		from, to := analysisBounds(rng)
		rows, err := rr.repo.recruitJobs(ctx, status, teamID, from, to, rr.now(), staleDays, rr.today())
		if err != nil {
			return nil, err
		}
		return &JobAnalysis{StaleDays: staleDays, Rows: rows}, nil
	})
}
