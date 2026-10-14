package recruit

import (
	"regexp"
	"strings"
)

// PlaceholderPhone is stored when a resume has no recognisable phone number. Placeholders are never
// compared for duplicates (the unique index skips them).
const PlaceholderPhone = "未识别"

var nonDigit = regexp.MustCompile(`\D`)

// NormalizePhone reduces the ways a phone number is written to its digits, so one person is not entered twice
// as "138-0000-0000" and "+86 13800000000". It strips everything but digits, drops a ".0" tail (a number
// column read from Excel), the 86 / 0086 country code (only when an 11-digit number remains), and the leading 0
// of a 12-digit number. It returns "" when nothing usable is left.
func NormalizePhone(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimSuffix(s, ".0")
	digits := nonDigit.ReplaceAllString(s, "")
	switch {
	case digits == "":
		return ""
	case strings.HasPrefix(digits, "0086") && len(digits) == 15:
		digits = digits[4:]
	case strings.HasPrefix(digits, "86") && len(digits) == 13:
		digits = digits[2:]
	case len(digits) == 12 && strings.HasPrefix(digits, "0"):
		digits = digits[1:]
	}
	return digits
}

// IsPlaceholderPhone reports whether s is the "no phone" placeholder.
func IsPlaceholderPhone(s string) bool { return strings.TrimSpace(s) == PlaceholderPhone }

// storedPhone is the value a phone input is stored as: the placeholder as it is, otherwise the normalised
// digits, at most 32 of them. ok is false when the input has no usable number.
func storedPhone(input string) (string, bool) {
	if IsPlaceholderPhone(input) {
		return PlaceholderPhone, true
	}
	p := NormalizePhone(input)
	if p == "" || len(p) > 32 {
		return "", false
	}
	return p, true
}
