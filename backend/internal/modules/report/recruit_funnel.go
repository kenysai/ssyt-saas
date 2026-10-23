package report

import "math"

// The recruitment funnel: four levels, each counting the people who EVER reached it (not those who stand there
// now), so that somebody who got an offer and then turned it down still counts at the offer level. The overview,
// the weekly and monthly reports, the project-team table and the candidate list behind a funnel bar all take their
// conditions from here, so that the numbers and the lists cannot drift apart (in rims the funnel and its list were
// written twice).

// The levels, in order. They are stable codes; the frontend words them.
const (
	StageIntake    = "intake"    // 简历入库
	StageInterview = "interview" // 进入面试
	StageOffer     = "offer"     // 待录用
	StageOnboarded = "onboarded" // 成功入职
)

var funnelStages = []string{StageIntake, StageInterview, StageOffer, StageOnboarded}

// The SQL conditions on a candidate aliased "c". They are literals of this file only.
const (
	// An interview record of any result, however the time compares with now: "待约面" is a queue, the person has
	// not been interviewed; a record is harder evidence than the status.
	reachedInterview = `EXISTS (SELECT 1 FROM interviews fi WHERE fi.candidate_id = c.id)`

	// The offer level: now at 待录用, 待入职 or 已入职, or once moved there by a status change or by accepting an offer
	// (accepting writes one 'Offer已接受' event and no 状态变更), or an offer was ever sent: sending an offer does not
	// require the candidate to be at 待录用, so somebody who got one from 面试中 and declined (and so became 淘汰) never
	// stood at 待录用 and would otherwise vanish from the funnel.
	reachedOffer = `(c.current_status IN ('待录用', '待入职', '已入职') OR EXISTS (SELECT 1 FROM candidate_timeline_events fe
		WHERE fe.candidate_id = c.id AND (
			(fe.event_type IN ('状态变更', 'Offer已接受') AND fe.to_value IN ('待录用', '待入职', '已入职'))
			OR fe.event_type = 'Offer已发出')))`

	reachedOnboarded = `(c.current_status = '已入职' OR EXISTS (SELECT 1 FROM candidate_timeline_events fo
		WHERE fo.candidate_id = c.id AND fo.event_type = '状态变更' AND fo.to_value = '已入职'))`
)

// funnelCondition is the SQL condition (on candidate "c") of the people who reached a level, or, with loss, of
// the people who were lost on the way to it: interview: no interview record; offer: interviewed but never at the
// offer level; onboarded: at the offer level but never onboarded. none is true for the one combination without
// people, the loss before the first level.
func funnelCondition(stage string, loss bool) (cond string, none bool) {
	switch stage {
	case StageIntake:
		return "TRUE", loss
	case StageInterview:
		if loss {
			return "NOT " + reachedInterview, false
		}
		return reachedInterview, false
	case StageOffer:
		if loss {
			return reachedInterview + " AND NOT " + reachedOffer, false
		}
		return reachedOffer, false
	case StageOnboarded:
		if loss {
			return reachedOffer + " AND NOT " + reachedOnboarded, false
		}
		return reachedOnboarded, false
	}
	return "FALSE", true
}

func validStage(s string) bool {
	for _, st := range funnelStages {
		if s == st {
			return true
		}
	}
	return false
}

// FunnelStage is one level of the funnel. Lost is what the previous level had more people than this one (never
// negative: somebody can be moved ahead by hand without passing a level), LostPct that as a share of the previous
// level, as rims shows it.
type FunnelStage struct {
	Stage   string  `json:"stage"`
	Count   int     `json:"count"`
	RatePct float64 `json:"rate_pct"`
	Lost    int     `json:"lost"`
	LostPct float64 `json:"lost_pct"`
}

func pct1(num, den int) float64 {
	if den <= 0 {
		return 0
	}
	return math.Round(float64(num)*1000/float64(den)) / 10
}

// funnelFromCounts builds the four levels from the four counts. With nobody at the first level every rate is 0.
func funnelFromCounts(total, interview, offer, onboarded int) []FunnelStage {
	counts := []int{total, interview, offer, onboarded}
	out := make([]FunnelStage, len(counts))
	for i, n := range counts {
		out[i] = FunnelStage{Stage: funnelStages[i], Count: n, RatePct: pct1(n, total)}
		if i > 0 {
			out[i].Lost = max(counts[i-1]-n, 0)
			out[i].LostPct = pct1(out[i].Lost, counts[i-1])
		}
	}
	return out
}
