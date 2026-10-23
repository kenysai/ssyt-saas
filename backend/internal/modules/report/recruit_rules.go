package report

import "sort"

// The jobs that need attention, by rules over structured numbers (not by a model): each flag is a plain condition
// the user can read, and the flags a job has are shown, so nobody has to trust a score without knowing why. The
// thresholds are constants here; if they ever need tuning they become settings.
const (
	FlagNoActive       = "NO_ACTIVE_CANDIDATES" // open, and nobody between 待审 and 待入职
	FlagStalled        = "STALLED"              // at least 3 people in hand and 30% or more have not moved for stale_days
	FlagReviewBacklog  = "REVIEW_BACKLOG"       // at least 5 waiting for a first look, the oldest for more than 7 days
	FlagOfferWaiting   = "OFFER_WAITING_LONG"   // an offer that was sent and not answered for more than 5 days
	FlagOnboardOverdue = "ONBOARD_OVERDUE"      // somebody who accepted should have started already
	FlagFullButOpen    = "FULL_BUT_OPEN"        // open, and as many people hired as the headcount
)

const (
	stalledMinActive      = 3
	stalledMinSharePct    = 30
	backlogMinPending     = 5
	backlogOldestDays     = 7
	offerWaitingDays      = 5
	defaultStaleDays      = 14
	maxStaleDays          = 365
	attentionMaxInContext = 10 // jobs handed to the insight's context
)

// flagWeights decide the order of the jobs: the sum of the weights of the flags a job has.
var flagWeights = map[string]int{
	FlagOnboardOverdue: 3, FlagOfferWaiting: 3, FlagStalled: 2, FlagNoActive: 2, FlagReviewBacklog: 1, FlagFullButOpen: 1,
}

// jobFacts are the numbers of one vacancy the flags are worked out from; the candidate numbers are the request's
// scope's (a recruiter who sees only their own candidates gets the flags of those).
type jobFacts struct {
	Open                bool
	Headcount           int
	Active              int // candidates from 待审 to 待入职
	Stalled             int // of those, not updated for stale_days
	Pending             int // in 待审
	OldestPendingDays   int // age of the oldest 待审 candidate in days; -1 when there is none
	Onboarded           int
	OldestOfferWaitDays int // days since the oldest unanswered offer was sent; -1 when there is none
	OnboardOverdue      int // candidates in 待入职 whose offer's onboarding date is past
}

// attentionFlags returns the flags a job has, in a fixed order.
func attentionFlags(f jobFacts) []string {
	flags := []string{}
	if f.Open && f.Active == 0 {
		flags = append(flags, FlagNoActive)
	}
	if f.Active >= stalledMinActive && f.Stalled*100 >= stalledMinSharePct*f.Active {
		flags = append(flags, FlagStalled)
	}
	if f.Pending >= backlogMinPending && f.OldestPendingDays > backlogOldestDays {
		flags = append(flags, FlagReviewBacklog)
	}
	if f.OldestOfferWaitDays > offerWaitingDays {
		flags = append(flags, FlagOfferWaiting)
	}
	if f.OnboardOverdue > 0 {
		flags = append(flags, FlagOnboardOverdue)
	}
	if f.Open && f.Headcount > 0 && f.Onboarded >= f.Headcount {
		flags = append(flags, FlagFullButOpen)
	}
	return flags
}

func attentionScore(flags []string) int {
	n := 0
	for _, f := range flags {
		n += flagWeights[f]
	}
	return n
}

// sortByAttention puts the jobs with the highest score first (then the older vacancy, then the title, then the id).
func sortByAttention(rows []JobRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch {
		case a.AttentionScore != b.AttentionScore:
			return a.AttentionScore > b.AttentionScore
		case a.OpenDays != b.OpenDays:
			return a.OpenDays > b.OpenDays
		case a.Title != b.Title:
			return a.Title < b.Title
		}
		return a.JobID < b.JobID
	})
}
