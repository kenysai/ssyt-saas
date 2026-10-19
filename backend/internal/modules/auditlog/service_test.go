package auditlog

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func svc() *Service {
	s := NewService(nil, nil, Settings{})
	s.now = func() time.Time { return time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC) }
	return s
}

func TestParseFilterDefaults(t *testing.T) {
	f, err := svc().ParseFilter(RawFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if f.PageSize != 50 || !f.To.Equal(time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)) || f.To.Sub(f.From) != 7*24*time.Hour {
		t.Errorf("defaults: %+v", f)
	}
}

func TestParseFilterRangeRules(t *testing.T) {
	s := svc()
	bad := []struct {
		raw  RawFilter
		want error
	}{
		{RawFilter{From: "2026-10-10T00:00:00Z", To: "2026-10-09T00:00:00Z"}, ErrRangeOrder},
		{RawFilter{From: "2026-01-01T00:00:00Z", To: "2026-10-01T00:00:00Z"}, ErrRangeTooLong},
		{RawFilter{From: "2026-01-01T00:00:00Z"}, ErrRangeTooLong}, // to defaults to now: more than 92 days
		{RawFilter{From: "nope"}, ErrInvalidParam},
		{RawFilter{To: "nope"}, ErrInvalidParam},
	}
	for _, c := range bad {
		if _, err := s.ParseFilter(c.raw); !errors.Is(err, c.want) {
			t.Errorf("%+v: want %v, got %v", c.raw, c.want, err)
		}
	}
	if _, err := s.ParseFilter(RawFilter{From: "2026-07-16T12:00:00Z", To: "2026-10-16T12:00:00Z"}); err != nil {
		t.Errorf("exactly 92 days is allowed: %v", err)
	}
	if _, err := s.ParseFilter(RawFilter{From: "2026-07-16T11:59:59Z", To: "2026-10-16T12:00:00Z"}); err == nil {
		t.Error("one second over 92 days is not")
	}
	// offsets are normalised to UTC
	f, err := s.ParseFilter(RawFilter{From: "2026-10-16T08:00:00+08:00", To: "2026-10-16T12:00:00+08:00"})
	if err != nil || f.From.Hour() != 0 || f.To.Hour() != 4 {
		t.Errorf("offsets: %+v %v", f, err)
	}
}

func TestParseFilterValues(t *testing.T) {
	s := svc()
	for _, raw := range []RawFilter{{PageSize: "0"}, {PageSize: "101"}, {PageSize: "x"}, {Category: "nope"}, {Outcome: "nope"}, {IP: "1.2.3"},
		{User: strings.Repeat("u", 101)}, {Q: strings.Repeat("q", 101)}, {Cursor: "%%%"}, {Cursor: "YWJj"}} {
		if _, err := s.ParseFilter(raw); !errors.Is(err, ErrInvalidParam) {
			t.Errorf("%+v: want ErrInvalidParam, got %v", raw, err)
		}
	}
	f, err := s.ParseFilter(RawFilter{PageSize: "100", Category: "read", Outcome: "denied", IP: " 2001:0db8::1 ", User: "  bob ", Q: " x "})
	if err != nil || f.PageSize != 100 || f.IP != "2001:db8::1" || f.User != "bob" || f.Q != "x" {
		t.Errorf("%+v %v", f, err)
	}
	// 100 multibyte characters are fine: the limit counts characters
	if _, err := s.ParseFilter(RawFilter{Q: strings.Repeat("字", 100)}); err != nil {
		t.Errorf("100 characters: %v", err)
	}
}

func TestCursorRoundTrip(t *testing.T) {
	c := cursor{at: time.Date(2026, 10, 16, 1, 2, 3, 456789000, time.UTC), id: 987654321}
	got, err := decodeCursor(encodeCursor(c))
	if err != nil || !got.at.Equal(c.at) || got.id != c.id {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSafeCell(t *testing.T) {
	for in, want := range map[string]string{"=1+1": "'=1+1", "+x": "'+x", "-x": "'-x", "@x": "'@x", "\tx": "'\tx", "plain": "plain", "": "", "a=b": "a=b", "中文": "中文"} {
		if got := safeCell(in); got != want {
			t.Errorf("safeCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLikeEscape(t *testing.T) {
	if got := likeEscape(`50%_\x`); got != `50\%\_\\x` {
		t.Errorf("%q", got)
	}
}
