package recruit

import (
	"strings"
	"testing"
)

func TestNewFeedbackToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		tok, err := newFeedbackToken()
		if err != nil {
			t.Fatal(err)
		}
		if len(tok) != feedbackTokenLen || !feedbackTokenFormat.MatchString(tok) {
			t.Fatalf("token %q: want %d characters of A-Za-z0-9_-", tok, feedbackTokenLen)
		}
		if seen[tok] {
			t.Fatalf("token %q was generated twice", tok)
		}
		seen[tok] = true
	}
}

func TestFeedbackTokenFormat(t *testing.T) {
	ok := strings.Repeat("a", 43)
	if !feedbackTokenFormat.MatchString(ok) {
		t.Error("a 43-character token is well formed")
	}
	for _, bad := range []string{
		"", "short", strings.Repeat("a", 42), strings.Repeat("a", 44), strings.Repeat("a", 42) + "=", strings.Repeat("a", 42) + "+",
		strings.Repeat("a", 42) + "/", strings.Repeat("a", 42) + " ", strings.Repeat("a", 42) + "\n", strings.Repeat("a", 42) + "é",
		"x' OR '1'='1" + strings.Repeat("a", 31), strings.Repeat("0123456789abcdef", 2), // an old 32-character uuid hex
	} {
		if feedbackTokenFormat.MatchString(bad) {
			t.Errorf("%q must be refused", bad)
		}
	}
}
