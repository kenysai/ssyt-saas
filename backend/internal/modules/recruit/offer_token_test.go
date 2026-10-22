package recruit

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestNewOfferToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		token, hash, err := newOfferToken()
		if err != nil {
			t.Fatal(err)
		}
		if len(token) != offerTokenLen || !validOfferToken(token) {
			t.Fatalf("token %q", token)
		}
		raw, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || len(raw) != offerTokenBytes {
			t.Fatalf("a token is 32 random bytes in base64url: %v %d", err, len(raw))
		}
		want := sha256.Sum256([]byte(token))
		if !bytes.Equal(hash, want[:]) || len(hash) != 32 || !bytes.Equal(hash, hashOfferToken(token)) {
			t.Fatal("the hash is not sha256(token)")
		}
		if seen[token] {
			t.Fatal("a token repeated")
		}
		seen[token] = true
	}
}

func TestValidOfferToken(t *testing.T) {
	good := strings.Repeat("a", 43)
	for _, s := range []string{good, strings.Repeat("A_-", 14) + "x", strings.Repeat("0", 43)} {
		if !validOfferToken(s) {
			t.Errorf("%q must be accepted", s)
		}
	}
	for name, s := range map[string]string{
		"empty": "", "short": strings.Repeat("a", 42), "long": strings.Repeat("a", 44), "padding": strings.Repeat("a", 42) + "=",
		"plus": strings.Repeat("a", 42) + "+", "slash": strings.Repeat("a", 42) + "/", "space": strings.Repeat("a", 42) + " ",
		"newline": strings.Repeat("a", 42) + "\n", "unicode": strings.Repeat("a", 42) + "字", "an old rims uuid": strings.Repeat("f", 32),
		"path traversal": "../" + strings.Repeat("a", 40),
	} {
		if validOfferToken(s) {
			t.Errorf("%s (%q) must be refused", name, s)
		}
	}
}

func TestPhoneHelpers(t *testing.T) {
	cases := []struct {
		phone  string
		mobile bool
		mask   string
		mid    string
	}{
		{"13812345678", true, "138****5678", "1234"},
		{"19900001111", true, "199****1111", "0000"},
		{"1381234567", false, "", ""},   // ten digits
		{"138123456789", false, "", ""}, // twelve
		{"未识别", false, "", ""},
		{"", false, "", ""},
		{"1381234567a", false, "", ""},
		{"+8613812345678", false, "", ""},
		{"１３８１２３４５６７８", false, "", ""}, // full-width digits
	}
	for _, c := range cases {
		if got := isElevenDigits(c.phone); got != c.mobile {
			t.Errorf("isElevenDigits(%q) = %v", c.phone, got)
		}
		if got := maskPhone(c.phone); got != c.mask {
			t.Errorf("maskPhone(%q) = %q", c.phone, got)
		}
		if got := middle4(c.phone); got != c.mid {
			t.Errorf("middle4(%q) = %q", c.phone, got)
		}
	}
}

func TestPhoneMatches(t *testing.T) {
	if !phoneMatches("13812345678", "1234") {
		t.Error("the middle four digits must match")
	}
	for _, typed := range []string{"1235", "5678", "138", "", "12345", "1234 ", "0000"} {
		if phoneMatches("13812345678", typed) {
			t.Errorf("%q must not match", typed)
		}
	}
	// a phone that cannot be verified against matches nothing, not even the empty string
	for _, phone := range []string{"未识别", "", "1234567"} {
		for _, typed := range []string{"", "1234", "未识"} {
			if phoneMatches(phone, typed) {
				t.Errorf("phone %q typed %q must not match", phone, typed)
			}
		}
	}
}

func TestValidPhone4(t *testing.T) {
	for _, s := range []string{"1234", "0000", "9999"} {
		if !validPhone4(s) {
			t.Errorf("%q", s)
		}
	}
	for _, s := range []string{"", "123", "12345", "12a4", "１２３４", " 123", "12 4", "-123"} {
		if validPhone4(s) {
			t.Errorf("%q must be refused", s)
		}
	}
}

func TestMaxPhoneAttemptsSQLMatchesTheConstant(t *testing.T) {
	if maxPhoneAttemptsSQL != "5" || maxPhoneAttempts != 5 {
		t.Fatalf("the limit is spelled twice and must agree with chk_offers_attempts_cap (5): %d / %s", maxPhoneAttempts, maxPhoneAttemptsSQL)
	}
}
