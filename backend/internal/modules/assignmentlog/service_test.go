package assignmentlog

import (
	"errors"
	"testing"
	"time"
)

func TestDayRangeUsesBeijingMidnights(t *testing.T) {
	from, to, err := dayRange("2024-03-01", "2024-03-31")
	if err != nil {
		t.Fatal(err)
	}
	// 2024-03-01 00:00 in Beijing is 2024-02-29 16:00 UTC; the range ends before 2024-04-01 00:00 Beijing
	if want := time.Date(2024, 2, 29, 16, 0, 0, 0, time.UTC); !from.Equal(want) {
		t.Fatalf("from %v, want %v", from.UTC(), want)
	}
	if want := time.Date(2024, 3, 31, 16, 0, 0, 0, time.UTC); !to.Equal(want) {
		t.Fatalf("to %v, want %v", to.UTC(), want)
	}
}

func TestDayRangeIsIndependentOfTheServerZone(t *testing.T) {
	saved := time.Local
	defer func() { time.Local = saved }()
	for _, zone := range []*time.Location{time.UTC, time.FixedZone("west", -8*3600), time.FixedZone("east", 12*3600)} {
		time.Local = zone
		from, to, err := dayRange("2024-03-01", "2024-03-01")
		if err != nil {
			t.Fatal(err)
		}
		if !from.Equal(time.Date(2024, 2, 29, 16, 0, 0, 0, time.UTC)) || to.Sub(*from) != 24*time.Hour {
			t.Fatalf("zone %v: %v - %v", zone, from.UTC(), to.UTC())
		}
	}
}

func TestDayRangeOpenEndsAndErrors(t *testing.T) {
	from, to, err := dayRange("", "")
	if err != nil || from != nil || to != nil {
		t.Fatalf("no dates is no range: %v %v %v", from, to, err)
	}
	if from, to, err = dayRange("2024-03-01", ""); err != nil || from == nil || to != nil {
		t.Fatalf("only a start: %v %v %v", from, to, err)
	}
	if from, to, err = dayRange("", "2024-03-01"); err != nil || from != nil || to == nil {
		t.Fatalf("only an end: %v %v %v", from, to, err)
	}
	for _, c := range [][2]string{{"2024/03/01", ""}, {"", "yesterday"}, {"2024-13-01", ""}} {
		if _, _, err := dayRange(c[0], c[1]); !errors.Is(err, ErrInvalidParam) {
			t.Errorf("%v: want ErrInvalidParam, got %v", c, err)
		}
	}
	if _, _, err := dayRange("2024-03-02", "2024-03-01"); !errors.Is(err, ErrDateOrder) {
		t.Errorf("an end before the start: want ErrDateOrder, got %v", err)
	}
}

func TestEscapeLike(t *testing.T) {
	for in, want := range map[string]string{
		"plain":   "plain",
		"100%":    `100\%`,
		"a_b":     `a\_b`,
		`back\sl`: `back\\sl`,
		`%_\`:     `\%\_\\`,
		"":        "",
	} {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeFilter(t *testing.T) {
	f, err := normalizeFilter(ListParams{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Sort != "occurred_at" || !f.Desc || f.Page != 1 || f.PageSize != 20 || f.HasRemark || f.Source != "" {
		t.Fatalf("defaults: %+v", f)
	}
	f, err = normalizeFilter(ListParams{Action: "join, leave", ProjectID: "5", HasRemark: "true", Source: "backfill",
		Sort: "effective_date", Order: "asc", Page: 3, PageSize: 5000, Project: "  alpha "})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Actions) != 2 || f.Actions[1] != ActionLeave || *f.ProjectID != 5 || !f.HasRemark || f.Source != "backfill" ||
		f.Sort != "effective_date" || f.Desc || f.Page != 3 || f.PageSize != 1000 || f.Project != "alpha" {
		t.Fatalf("parsed: %+v", f)
	}
	for _, bad := range []ListParams{
		{Action: "join,fly"}, {ProjectID: "abc"}, {EmployeeID: "0"}, {HasRemark: "maybe"}, {Source: "other"},
		{Sort: "id"}, {Order: "up"}, {StartDate: "x"},
	} {
		if _, err := normalizeFilter(bad); !errors.Is(err, ErrInvalidParam) {
			t.Errorf("%+v: want ErrInvalidParam, got %v", bad, err)
		}
	}
	if _, err := normalizeFilter(ListParams{StartDate: "2024-02-02", EndDate: "2024-02-01"}); !errors.Is(err, ErrDateOrder) {
		t.Errorf("an end before the start: want ErrDateOrder, got %v", err)
	}
}
