package recruit

import (
	"testing"
	"time"
)

func TestExamDisplayState(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for _, c := range []struct {
		name    string
		status  ExamStatus
		started *time.Time
		expiry  *time.Time
		want    string
	}{
		{"a draft", ExamDraft, nil, nil, DisplayDraft},
		{"a sent exam whose link is valid", ExamSent, nil, &future, DisplaySent},
		{"a sent exam whose link ran out before the start", ExamSent, nil, &past, DisplayExpired},
		{"a started exam is in progress", ExamSent, &past, &future, DisplayInProgress},
		{"a started exam is in progress even when the link has run out since", ExamSent, &past, &past, DisplayInProgress},
		{"a submitted exam", ExamSubmitted, &past, &past, DisplaySubmitted},
		{"a graded exam", ExamGraded, &past, &past, DisplayGraded},
		{"a link that runs out this very second is still valid", ExamSent, nil, &now, DisplaySent},
	} {
		if got := examDisplayState(c.status, c.started, c.expiry, now); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
