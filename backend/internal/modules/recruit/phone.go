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

var (
	mobileInText = regexp.MustCompile(`(?:^|[^0-9])(?:\+86|0086|86)?(1[3-9][0-9]{9})(?:[^0-9]|$)`)
)

// ExtractMobileFromText finds the first mainland mobile number in a resume's raw text, or "". It is the cheap
// way to know whose resume it is before (or when) the cleaning model does not say: for the duplicate check
// before an expensive AI call, and as the fallback when cleaning fails. It reads "138-0000-0000" and
// "138 0000 0000" as one number, accepts a +86 / 0086 / 86 prefix, and never takes a piece of a longer run of
// digits (an ID number, an order number). A wrong hit costs nothing: the number the cleaning model reports is
// checked again afterwards.
func ExtractMobileFromText(text string) string {
	if text == "" {
		return ""
	}
	// the joined text first (the number as it is usually written, in groups); if that finds nothing, the text
	// as it is, since joining can also glue a stray digit to a number ("共 3 13800000000")
	if m := mobileInText.FindStringSubmatch(joinDigitGroups(text)); m != nil {
		return m[1]
	}
	if m := mobileInText.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// joinDigitGroups removes a space or hyphen that sits between two digits ("138-0000-0000" -> "13800000000").
// Every such separator goes, not only the first of a run: "1-3-8" has two.
func joinDigitGroups(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	rs := []rune(s)
	for i, r := range rs {
		if (r == ' ' || r == '-' || r == '\t') && i > 0 && i+1 < len(rs) && isDigit(rs[i-1]) && isDigit(rs[i+1]) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }
