package employment

import (
	"strings"
	"testing"
)

func TestEmployedOn(t *testing.T) {
	got := EmployedOn("e", "$1::date")
	for _, want := range []string{
		"e.deleted_at IS NULL",
		"(e.hire_date IS NULL OR e.hire_date <= $1::date)",
		"(e.resign_date IS NULL OR e.resign_date > $1::date)",
		"(e.status = 'active' OR (e.status = 'resigned' AND e.resign_date IS NOT NULL))",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("EmployedOn missing %q: %s", want, got)
		}
	}
}

func TestCondition(t *testing.T) {
	tests := []struct {
		state State
		want  []string
	}{
		{All, []string{"TRUE"}},
		{Current, []string{"e.hire_date <= business_today()", "e.resign_date > business_today()"}},
		{Upcoming, []string{"e.hire_date <= business_today()", "e.status = 'resigned'", "e.resign_date > business_today()"}},
		{Left, []string{"e.status = 'resigned'", "e.resign_date IS NULL OR e.resign_date <= business_today()"}},
	}
	for _, tt := range tests {
		got := Condition("e", tt.state)
		for _, want := range tt.want {
			if !strings.Contains(got, want) {
				t.Errorf("Condition(%q) missing %q: %s", tt.state, want, got)
			}
		}
	}
	if got := Condition("e", State("bogus")); got != "FALSE" {
		t.Errorf("unknown state = %q, want FALSE", got)
	}
}

func TestParseState(t *testing.T) {
	tests := []struct {
		in   string
		want State
		ok   bool
	}{
		{"", All, true},
		{"current", Current, true},
		{"upcoming", Upcoming, true},
		{"left", Left, true},
		{"all", All, true},
		{"resigned", "", false},
	}
	for _, tt := range tests {
		got, ok := ParseState(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ParseState(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
