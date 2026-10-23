package recruit

import (
	"bytes"
	"strings"
	"testing"
)

func TestExamTokenShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		tok, hash, err := newExamToken()
		if err != nil {
			t.Fatal(err)
		}
		if len(tok) != 43 {
			t.Fatalf("token %q has %d characters, want 43", tok, len(tok))
		}
		if !validExamToken(tok) {
			t.Fatalf("a token must have the shape it is checked against: %q", tok)
		}
		if strings.ContainsAny(tok, "+/=") {
			t.Fatalf("token %q is not base64url without padding", tok)
		}
		if len(hash) != 32 {
			t.Fatalf("the stored hash is %d bytes, want 32", len(hash))
		}
		if !bytes.Equal(hash, hashExamToken(tok)) {
			t.Fatal("the hash returned with a token is not the hash of the token")
		}
		if bytes.Contains(hash, []byte(tok)) {
			t.Fatal("the hash must not contain the token")
		}
		if seen[tok] {
			t.Fatalf("token %q was made twice", tok)
		}
		seen[tok] = true
	}
}

func TestValidExamToken(t *testing.T) {
	ok := strings.Repeat("a", 43)
	cases := []struct {
		in   string
		want bool
	}{
		{ok, true},
		{strings.Repeat("A-_9", 10) + "abc", true},
		{"", false},
		{strings.Repeat("a", 42), false},
		{strings.Repeat("a", 44), false},
		{strings.Repeat("a", 42) + "+", false},
		{strings.Repeat("a", 42) + "/", false},
		{strings.Repeat("a", 42) + "=", false},
		{strings.Repeat("a", 42) + " ", false},
		{strings.Repeat("a", 42) + "\n", false},
		{strings.Repeat("a", 31) + "0123456789ab", true}, // hex-like but 43 long
		{"%2e%2e/" + strings.Repeat("a", 36), false},
		{strings.Repeat("é", 43), false},
	}
	for _, c := range cases {
		if got := validExamToken(c.in); got != c.want {
			t.Errorf("validExamToken(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
