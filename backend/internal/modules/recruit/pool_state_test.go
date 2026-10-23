package recruit

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// Only a candidate that is not waiting to join and has not joined may go to the pool.
func TestToPoolRefusesPendingOnboardingAndOnboarded(t *testing.T) {
	for _, s := range AllStatuses {
		_, err := ToPool(ScopePipeline, s, PoolInput{Reason: "later"})
		blocked := s == StatusPendingOnboard || s == StatusOnboarded
		if blocked != errors.Is(err, ErrPoolStatusBlocked) {
			t.Errorf("%s: blocked=%v, err=%v", s, blocked, err)
		}
		if !blocked && err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	// already in the pool is told first
	if _, err := ToPool(ScopePool, StatusOnboarded, PoolInput{}); !errors.Is(err, ErrAlreadyInPool) {
		t.Errorf("pool + onboarded: %v", err)
	}
}

func strp(s string) *string { return &s }

// edit parses a JSON body like the handler does.
func edit(t *testing.T, body string) PoolEditInput {
	t.Helper()
	var in PoolEditInput
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestEditPoolSentAbsentAndNull(t *testing.T) {
	cur := PoolFields{Reason: strp("薪资"), Direction: strp("前端"), Note: strp("n"), Tags: []string{"Go"}}

	// an absent field stays, a value replaces, null clears
	p, ch, err := EditPool(cur, edit(t, `{"direction": "后端", "note": null}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Reason == nil || *p.Reason != "薪资" || p.Direction == nil || *p.Direction != "后端" || p.Note != nil || len(p.Tags) != 1 {
		t.Errorf("patch: %+v", p)
	}
	if len(ch) != 2 || ch[0].Label != "储备方向" || ch[0].Old != "前端" || ch[0].New != "后端" || ch[1].Label != "储备备注" || ch[1].New != "" {
		t.Errorf("changes: %+v", ch)
	}

	// tags: null empties them, a list replaces them (trimmed, deduplicated, blanks dropped)
	p, ch, err = EditPool(cur, edit(t, `{"tags": null}`))
	if err != nil || len(p.Tags) != 0 || len(ch) != 1 || ch[0].Label != "储备标签" || ch[0].Old != "Go" || ch[0].New != "" {
		t.Errorf("tags null: %+v %+v %v", p, ch, err)
	}
	p, _, err = EditPool(cur, edit(t, `{"tags": [" K8s ", "Go", "K8s", ""]}`))
	if err != nil || strings.Join(p.Tags, ",") != "K8s,Go" {
		t.Errorf("tags cleaned: %v %v", p.Tags, err)
	}

	// an empty text is stored as NULL, not as ""
	p, _, err = EditPool(cur, edit(t, `{"reason": "  "}`))
	if err != nil || p.Reason != nil {
		t.Errorf("blank reason: %+v %v", p, err)
	}
}

func TestEditPoolNothingSentOrNothingChanged(t *testing.T) {
	cur := PoolFields{Reason: strp("薪资"), Tags: []string{"Go"}}
	if _, _, err := EditPool(cur, edit(t, `{}`)); !errors.Is(err, ErrPoolEditEmpty) {
		t.Errorf("empty body: %v", err)
	}
	// sending the stored values is allowed and changes nothing
	_, ch, err := EditPool(cur, edit(t, `{"reason": " 薪资 ", "tags": ["Go"], "direction": null}`))
	if err != nil || len(ch) != 0 {
		t.Errorf("no change: %+v %v", ch, err)
	}
}

func TestEditPoolLimits(t *testing.T) {
	cur := PoolFields{}
	n := func(c int) string { return strings.Repeat("字", c) }
	type c struct {
		name, body, field string
		ok                bool
	}
	many := make([]string, 21)
	for i := range many {
		many[i] = strings.Repeat("t", i+1)
	}
	manyJSON, _ := json.Marshal(map[string]any{"tags": many})
	for _, tc := range []c{
		{"reason 64", `{"reason":"` + n(64) + `"}`, "", true},
		{"reason 65", `{"reason":"` + n(65) + `"}`, "reason", false},
		{"direction 32", `{"direction":"` + n(32) + `"}`, "", true},
		{"direction 33", `{"direction":"` + n(33) + `"}`, "direction", false},
		{"note 2000", `{"note":"` + n(2000) + `"}`, "", true},
		{"note 2001", `{"note":"` + n(2001) + `"}`, "note", false},
		{"tag 32", `{"tags":["` + n(32) + `"]}`, "", true},
		{"tag 33", `{"tags":["` + n(33) + `"]}`, "tags", false},
		{"21 tags", string(manyJSON), "tags", false},
	} {
		_, _, err := EditPool(cur, edit(t, tc.body))
		var ve *ValidationError
		switch {
		case tc.ok && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case !tc.ok && (!errors.As(err, &ve) || ve.Field != tc.field):
			t.Errorf("%s: want a validation error on %s, got %v", tc.name, tc.field, err)
		}
	}
}

// A long old or new text does not fill the timeline: it is cut.
func TestEditPoolCutsLongValuesInTheEvent(t *testing.T) {
	_, ch, err := EditPool(PoolFields{Note: strp(strings.Repeat("旧", 500))}, edit(t, `{"note": "`+strings.Repeat("新", 300)+`"}`))
	if err != nil || len(ch) != 1 {
		t.Fatal(err)
	}
	if got := []rune(ch[0].Old); len(got) != maxEventValue+3 || !strings.HasSuffix(ch[0].Old, "...") {
		t.Errorf("old value: %d runes", len(got))
	}
	if !strings.HasSuffix(ch[0].New, "...") {
		t.Errorf("new value: %q", ch[0].New)
	}
}

// "This month" is the Beijing month: the first instant of May in Beijing is still April 30th, 16:00 in UTC.
func TestBusinessMonthIsBeijingMonth(t *testing.T) {
	utc := func(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, time.UTC) }
	cases := []struct {
		now      time.Time
		from, to time.Time
	}{
		{utc(2026, 5, 15, 3, 0), utc(2026, 4, 30, 16, 0), utc(2026, 5, 31, 16, 0)},
		// 15:59 UTC on April 30th is 23:59 on April 30th in Beijing: still April
		{utc(2026, 4, 30, 15, 59), utc(2026, 3, 31, 16, 0), utc(2026, 4, 30, 16, 0)},
		// 16:00 UTC is midnight in Beijing: May
		{utc(2026, 4, 30, 16, 0), utc(2026, 4, 30, 16, 0), utc(2026, 5, 31, 16, 0)},
		// December rolls into the next year
		{utc(2026, 12, 20, 0, 0), utc(2026, 11, 30, 16, 0), utc(2026, 12, 31, 16, 0)},
	}
	for _, c := range cases {
		from, to := businessMonth(c.now)
		if !from.Equal(c.from) || !to.Equal(c.to) {
			t.Errorf("%s: got %s .. %s, want %s .. %s", c.now, from.UTC(), to.UTC(), c.from, c.to)
		}
	}
}
