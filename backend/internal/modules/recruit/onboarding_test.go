package recruit

import (
	"reflect"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

func day(s string) *time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return &d
}

func ptr[T any](v T) *T { return &v }

func TestOnboardingRisk(t *testing.T) {
	today := *day("2026-10-21")
	cases := []struct {
		onboard *time.Time
		want    string
		days    int
	}{
		{nil, RiskNoDate, 0},
		{day("2026-10-20"), RiskOverdue, -1},
		{day("2026-01-01"), RiskOverdue, -293},
		{day("2026-10-21"), RiskWithin7, 0}, // today is not overdue
		{day("2026-10-28"), RiskWithin7, 7}, // a week from today is still within the week
		{day("2026-10-29"), RiskLater, 8},
		{day("2027-01-01"), RiskLater, 72},
	}
	for _, c := range cases {
		if got := onboardingRisk(c.onboard, today); got != c.want {
			t.Errorf("%v: %s, want %s", c.onboard, got, c.want)
		}
		if c.onboard != nil {
			if got := daysBetween(today, *c.onboard); got != c.days {
				t.Errorf("%v: %d days, want %d", c.onboard, got, c.days)
			}
		}
	}
}

// "Today" is the Beijing date: the risk of a person starting on the 21st changes at Beijing midnight (16:00 UTC), not
// at UTC midnight.
func TestOnboardingRiskAroundBeijingMidnight(t *testing.T) {
	start := day("2026-10-21")
	cases := []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 10, 21, 15, 59, 59, 0, time.UTC), RiskWithin7}, // 23:59:59 on the 21st in Beijing
		{time.Date(2026, 10, 21, 16, 0, 0, 0, time.UTC), RiskOverdue},   // 00:00 on the 22nd
		{time.Date(2026, 10, 20, 16, 0, 0, 0, time.UTC), RiskWithin7},   // 00:00 on the 21st: start day
		{time.Date(2026, 10, 20, 15, 59, 59, 0, time.UTC), RiskWithin7}, // still the 20th in Beijing, one day to go
	}
	for _, c := range cases {
		if got := onboardingRisk(start, bizdate.Today(c.now)); got != c.want {
			t.Errorf("at %v: %s, want %s", c.now, got, c.want)
		}
	}
}

func row(id int, name string, onboard, decided *time.Time) onboardingRow {
	return onboardingRow{OnboardingItem: OnboardingItem{CandidateID: id, Name: name, UpdatedAt: time.Date(2026, 10, id, 0, 0, 0, 0, time.UTC)},
		onboardDate: onboard, decidedAt: decided}
}

func ids(page *OnboardingPage) []int {
	out := []int{}
	for _, it := range page.Items {
		out = append(out, it.CandidateID)
	}
	return out
}

func sample() []onboardingRow {
	rows := []onboardingRow{
		row(1, "Alice", day("2026-10-25"), ptr(time.Date(2026, 10, 18, 17, 0, 0, 0, time.UTC))), // signed 01:00 on the 19th Beijing
		row(2, "Bob", nil, nil),
		row(3, "Carol", day("2026-10-10"), ptr(time.Date(2026, 10, 9, 3, 0, 0, 0, time.UTC))),
		row(4, "dave", day("2026-12-01"), nil),
		row(5, "Eve", nil, ptr(time.Date(2026, 10, 15, 3, 0, 0, 0, time.UTC))),
		row(6, "Frank", day("2026-10-21"), nil),
	}
	rows[0].JobTitle, rows[0].jobID, rows[0].ProjectTeamName, rows[0].teamID = ptr("Go Dev"), ptr(10), ptr("Team A"), ptr(100)
	rows[2].JobTitle, rows[2].jobID, rows[2].ProjectTeamName, rows[2].teamID = ptr("Java Dev"), ptr(11), ptr("Team A"), ptr(100)
	rows[3].JobTitle, rows[3].jobID, rows[3].ProjectTeamName, rows[3].teamID = ptr("Go Dev"), ptr(10), ptr("Team B"), ptr(101)
	return rows
}

var today = *day("2026-10-21")

func page(f OnboardingFilter) *OnboardingPage {
	if f.Page == 0 {
		f.Page = 1
	}
	if f.PageSize == 0 {
		f.PageSize = 20
	}
	if f.Sort == "" {
		f.Sort = defaultOnboardSort
	}
	return buildOnboardingPage(sample(), f, today)
}

func TestOnboardingFiguresIgnoreTheFilters(t *testing.T) {
	for _, f := range []OnboardingFilter{{}, {Risk: RiskLater}, {Keyword: "zzz"}, {JobID: 10}, {DateFrom: day("2030-01-01")}} {
		p := page(f)
		// Carol is overdue, Alice and Frank are within 7 days, Bob and Eve have no date, Dave is later
		if p.TotalCount != 6 || p.OverdueCount != 1 || p.Within7Count != 2 || p.PendingDateCount != 2 {
			t.Errorf("%+v: figures %d %d %d %d", f, p.TotalCount, p.OverdueCount, p.Within7Count, p.PendingDateCount)
		}
	}
	// the option lists come from all rows, once each, by name
	p := page(OnboardingFilter{Keyword: "alice"})
	if !reflect.DeepEqual(p.JobOptions, []OnboardingOption{{10, "Go Dev"}, {11, "Java Dev"}}) ||
		!reflect.DeepEqual(p.ProjectTeamOptions, []OnboardingOption{{100, "Team A"}, {101, "Team B"}}) {
		t.Errorf("options: %+v %+v", p.JobOptions, p.ProjectTeamOptions)
	}
}

func TestOnboardingFilters(t *testing.T) {
	cases := []struct {
		name string
		f    OnboardingFilter
		want []int
	}{
		{"nothing", OnboardingFilter{}, []int{3, 6, 1, 4, 2, 5}},
		{"keyword in a name, any case", OnboardingFilter{Keyword: "DAV"}, []int{4}},
		{"keyword in a job title", OnboardingFilter{Keyword: "java"}, []int{3}},
		{"keyword with spaces", OnboardingFilter{Keyword: "  go dev "}, []int{1, 4}},
		{"keyword nobody has", OnboardingFilter{Keyword: "zzz"}, []int{}},
		{"overdue", OnboardingFilter{Risk: RiskOverdue}, []int{3}},
		{"within7", OnboardingFilter{Risk: RiskWithin7}, []int{6, 1}},
		{"later", OnboardingFilter{Risk: RiskLater}, []int{4}},
		{"no date", OnboardingFilter{Risk: RiskNoDate}, []int{2, 5}},
		{"all", OnboardingFilter{Risk: RiskAll}, []int{3, 6, 1, 4, 2, 5}},
		{"a vacancy", OnboardingFilter{JobID: 10}, []int{1, 4}},
		{"a team", OnboardingFilter{ProjectTeamID: 100}, []int{3, 1}},
		{"date from leaves out people without a date", OnboardingFilter{DateFrom: day("2026-10-21")}, []int{6, 1, 4}},
		{"date to leaves out people without a date", OnboardingFilter{DateTo: day("2026-10-25")}, []int{3, 6, 1}},
		{"a range, both ends included", OnboardingFilter{DateFrom: day("2026-10-21"), DateTo: day("2026-10-25")}, []int{6, 1}},
		{"combined", OnboardingFilter{JobID: 10, Risk: RiskLater}, []int{4}},
	}
	for _, c := range cases {
		if got := ids(page(c.f)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestOnboardingSorts(t *testing.T) {
	cases := []struct {
		sort string
		want []int
	}{
		{SortDateAsc, []int{3, 6, 1, 4, 2, 5}},         // no date last
		{SortDateDesc, []int{4, 1, 6, 3, 2, 5}},        // no date still last
		{SortOfferSignedAsc, []int{3, 5, 1, 2, 4, 6}},  // by the Beijing day of signing, none last
		{SortOfferSignedDesc, []int{1, 5, 3, 2, 4, 6}}, // none still last
		{SortUpdatedAsc, []int{1, 2, 3, 4, 5, 6}},
		{SortUpdatedDesc, []int{6, 5, 4, 3, 2, 1}},
	}
	for _, c := range cases {
		if got := ids(page(OnboardingFilter{Sort: c.sort})); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.sort, got, c.want)
		}
	}
}

func TestOnboardingDatesAreShownInBeijing(t *testing.T) {
	p := page(OnboardingFilter{})
	byID := map[int]OnboardingItem{}
	for _, it := range p.Items {
		byID[it.CandidateID] = it
	}
	// signed at 17:00 UTC on the 18th: the 19th in Beijing
	if got := byID[1].OfferSignedDate; got == nil || *got != "2026-10-19" {
		t.Errorf("offer date: %v", got)
	}
	if byID[1].OnboardDate == nil || *byID[1].OnboardDate != "2026-10-25" || *byID[1].DaysUntilOnboard != 4 || byID[1].Risk != RiskWithin7 {
		t.Errorf("alice: %+v", byID[1])
	}
	if byID[2].OnboardDate != nil || byID[2].DaysUntilOnboard != nil || byID[2].OfferSignedDate != nil || byID[2].Risk != RiskNoDate {
		t.Errorf("bob: %+v", byID[2])
	}
	if byID[3].DaysUntilOnboard == nil || *byID[3].DaysUntilOnboard != -11 {
		t.Errorf("carol is 11 days overdue: %+v", byID[3])
	}
}

func TestOnboardingPaging(t *testing.T) {
	p := page(OnboardingFilter{Page: 2, PageSize: 4})
	if p.Total != 6 || p.Page != 2 || p.PageSize != 4 || !reflect.DeepEqual(ids(p), []int{2, 5}) {
		t.Errorf("page 2 of 4: %+v %v", p, ids(p))
	}
	if p := page(OnboardingFilter{Page: 3, PageSize: 4}); len(p.Items) != 0 || p.Items == nil || p.Total != 6 {
		t.Errorf("a page past the end is empty, not null: %+v", p)
	}
	// nobody at all: empty lists, not null
	empty := buildOnboardingPage(nil, OnboardingFilter{Page: 1, PageSize: 20, Sort: SortDateAsc}, today)
	if empty.Items == nil || empty.JobOptions == nil || empty.ProjectTeamOptions == nil || empty.Total != 0 {
		t.Errorf("empty: %+v", empty)
	}
}
