package recruit

import (
	"sort"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

// The pending-onboarding overview: every candidate in the status 待入职 that the request may see, with the
// onboarding date of the latest accepted offer and how close it is. It is read whole and filtered, sorted and cut
// into pages here, as rims does: there are a few dozen people, not thousands.

// The risk of a candidate that has not started yet, by how far the onboarding date is from today (Beijing).
const (
	RiskNoDate   = "no-date" // the offer has no onboarding date (or there is no accepted offer): to be confirmed
	RiskOverdue  = "overdue"
	RiskWithin7  = "within7"
	RiskLater    = "later"
	RiskAll      = "all"
	maxOnboardPS = 200
)

var onboardingRisks = map[string]bool{RiskAll: true, RiskNoDate: true, RiskOverdue: true, RiskWithin7: true, RiskLater: true}

const (
	SortDateAsc         = "date_asc"
	SortDateDesc        = "date_desc"
	SortOfferSignedAsc  = "offer_signed_asc"
	SortOfferSignedDesc = "offer_signed_desc"
	SortUpdatedAsc      = "updated_asc"
	SortUpdatedDesc     = "updated_desc"
	onboardingDateFmt   = "2006-01-02"
	defaultOnboardSort  = SortDateAsc
)

var onboardingSorts = map[string]bool{SortDateAsc: true, SortDateDesc: true, SortOfferSignedAsc: true, SortOfferSignedDesc: true, SortUpdatedAsc: true, SortUpdatedDesc: true}

// OnboardingItem is one row of the overview.
type OnboardingItem struct {
	CandidateID      int          `json:"candidate_id"`
	Name             string       `json:"name"`
	JobTitle         *string      `json:"job_title"`
	ProjectTeamName  *string      `json:"project_team_name"`
	OfferStatus      *OfferStatus `json:"offer_status"` // the latest accepted offer's (null when there is none)
	OnboardDate      *string      `json:"onboard_date"` // YYYY-MM-DD
	DaysUntilOnboard *int         `json:"days_until_onboard"`
	Risk             string       `json:"risk"`
	// OfferSignedDate is the Beijing date the candidate signed the offer through the link; null when HR marked the
	// offer accepted for them (there is no signing time then). It is not the day the offer was sent.
	OfferSignedDate *string   `json:"offer_signed_date"`
	OwnerName       *string   `json:"owner_name"` // who entered the candidate
	UpdatedAt       time.Time `json:"updated_at"`
}

// OnboardingOption is an entry of a filter list.
type OnboardingOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// OnboardingPage is the answer: one page of the filtered rows, and the figures of the whole (unfiltered) overview.
type OnboardingPage struct {
	Items            []OnboardingItem `json:"items"`
	Total            int              `json:"total"` // after the filters
	Page             int              `json:"page"`
	PageSize         int              `json:"page_size"`
	TotalCount       int              `json:"total_count"` // before the filters
	OverdueCount     int              `json:"overdue_count"`
	Within7Count     int              `json:"within7_count"`
	PendingDateCount int              `json:"pending_date_count"`
	// The vacancies and project teams of the rows before the filters.
	JobOptions         []OnboardingOption `json:"job_options"`
	ProjectTeamOptions []OnboardingOption `json:"project_team_options"`
}

// OnboardingFilter is the query of the overview. Empty = no condition.
type OnboardingFilter struct {
	Keyword       string
	DateFrom      *time.Time // an onboarding date, at 00:00 UTC
	DateTo        *time.Time
	Risk          string
	JobID         int
	ProjectTeamID int
	Sort          string
	Page          int
	PageSize      int
}

// onboardingRow is a candidate as read from the database, before the risk is worked out.
type onboardingRow struct {
	OnboardingItem
	jobID, teamID *int
	onboardDate   *time.Time
	decidedAt     *time.Time
}

// onboardingRisk is how close an onboarding date is to today (both dates at 00:00 UTC): before today is overdue,
// within a week (today included) within7, later is later; no date is no-date.
func onboardingRisk(onboard *time.Time, today time.Time) string {
	if onboard == nil {
		return RiskNoDate
	}
	switch days := daysBetween(today, *onboard); {
	case days < 0:
		return RiskOverdue
	case days <= 7:
		return RiskWithin7
	default:
		return RiskLater
	}
}

// daysBetween is the number of calendar days from a to b (both dates at 00:00 UTC).
func daysBetween(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

// finish fills in what depends on today: the risk, the days left, and the date texts.
func (r *onboardingRow) finish(today time.Time) {
	r.Risk = onboardingRisk(r.onboardDate, today)
	r.OnboardDate, r.DaysUntilOnboard, r.OfferSignedDate = nil, nil, nil
	if r.onboardDate != nil {
		d := r.onboardDate.Format(onboardingDateFmt)
		n := daysBetween(today, *r.onboardDate)
		r.OnboardDate, r.DaysUntilOnboard = &d, &n
	}
	if r.decidedAt != nil {
		d := r.decidedAt.In(bizdate.Zone).Format(onboardingDateFmt)
		r.OfferSignedDate = &d
	}
}

// buildOnboardingPage works the rows into the page: the figures of the whole, then the filters, the order and
// the page.
func buildOnboardingPage(rows []onboardingRow, f OnboardingFilter, today time.Time) *OnboardingPage {
	for i := range rows {
		rows[i].finish(today)
	}
	out := &OnboardingPage{Page: f.Page, PageSize: f.PageSize, TotalCount: len(rows),
		Items: []OnboardingItem{}, JobOptions: []OnboardingOption{}, ProjectTeamOptions: []OnboardingOption{}}
	jobs, teams := map[int]string{}, map[int]string{}
	for _, r := range rows {
		switch r.Risk {
		case RiskOverdue:
			out.OverdueCount++
		case RiskWithin7:
			out.Within7Count++
		case RiskNoDate:
			out.PendingDateCount++
		}
		if r.jobID != nil && r.JobTitle != nil {
			jobs[*r.jobID] = *r.JobTitle
		}
		if r.teamID != nil && r.ProjectTeamName != nil {
			teams[*r.teamID] = *r.ProjectTeamName
		}
	}
	out.JobOptions, out.ProjectTeamOptions = options(jobs), options(teams)

	kept := filterOnboarding(rows, f)
	sortOnboarding(kept, f.Sort)
	out.Total = len(kept)
	from := (f.Page - 1) * f.PageSize
	if from < len(kept) {
		to := min(from+f.PageSize, len(kept))
		for _, r := range kept[from:to] {
			out.Items = append(out.Items, r.OnboardingItem)
		}
	}
	return out
}

func options(m map[int]string) []OnboardingOption {
	out := make([]OnboardingOption, 0, len(m))
	for id, name := range m {
		out = append(out, OnboardingOption{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// filterOnboarding keeps the rows that meet every condition of f. A date range leaves out the people who have no
// date.
func filterOnboarding(rows []onboardingRow, f OnboardingFilter) []onboardingRow {
	kw := strings.ToLower(strings.TrimSpace(f.Keyword))
	var out []onboardingRow
	for _, r := range rows {
		switch {
		case kw != "" && !strings.Contains(strings.ToLower(r.Name), kw) && !(r.JobTitle != nil && strings.Contains(strings.ToLower(*r.JobTitle), kw)):
		case f.DateFrom != nil && (r.onboardDate == nil || r.onboardDate.Before(*f.DateFrom)):
		case f.DateTo != nil && (r.onboardDate == nil || r.onboardDate.After(*f.DateTo)):
		case f.Risk != "" && f.Risk != RiskAll && r.Risk != f.Risk:
		case f.JobID > 0 && (r.jobID == nil || *r.jobID != f.JobID):
		case f.ProjectTeamID > 0 && (r.teamID == nil || *r.teamID != f.ProjectTeamID):
		default:
			out = append(out, r)
		}
	}
	return out
}

// sortOnboarding orders the rows. Rows without a date sort after the ones with a date, whichever way the dates run;
// equal rows keep the candidate id order so the pages are stable.
func sortOnboarding(rows []onboardingRow, by string) {
	// dateOf gives the time to compare and whether there is one
	dateOf := func(r onboardingRow) (time.Time, bool) {
		switch by {
		case SortOfferSignedAsc, SortOfferSignedDesc: // by the day (Beijing), like the column shows
			if r.OfferSignedDate == nil {
				return time.Time{}, false
			}
			d, err := time.Parse(onboardingDateFmt, *r.OfferSignedDate)
			return d, err == nil
		case SortUpdatedAsc, SortUpdatedDesc:
			return r.UpdatedAt, true
		}
		if r.onboardDate == nil {
			return time.Time{}, false
		}
		return *r.onboardDate, true
	}
	desc := by == SortDateDesc || by == SortOfferSignedDesc || by == SortUpdatedDesc
	sort.SliceStable(rows, func(i, j int) bool {
		a, aok := dateOf(rows[i])
		b, bok := dateOf(rows[j])
		switch {
		case aok != bok:
			return aok // no date last, in both directions
		case !aok: // neither has one
			return rows[i].CandidateID < rows[j].CandidateID
		case a.Equal(b):
			return rows[i].CandidateID < rows[j].CandidateID
		case desc:
			return a.After(b)
		default:
			return a.Before(b)
		}
	})
}
