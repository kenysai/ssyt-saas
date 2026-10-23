package typesafe

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Placeholders Mask writes in place of personal data.
const (
	MaskPhone  = "[电话]"
	MaskEmail  = "[邮箱]"
	MaskIDCard = "[证件号]"
	MaskName   = "[候选人]"
)

var (
	urlRe   = regexp.MustCompile(`(?i)\b(?:https?://|www\.)([^\s/?#<>"'）】)，。]+)(?:[/?#][^\s<>"'）】)，。]*)?`)
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)+`)
	// 18-digit resident ID: area code, birth date, sequence, check digit.
	idRe = regexp.MustCompile(`[1-9]\d{5}(?:18|19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]`)
	// Mainland mobile: optional +86 / 0086 / 86, then 1[3-9]x with an optional space or dash between 3-4-4 groups.
	phoneRe = regexp.MustCompile(`(?:(?:\+|00)?86[ \-]?)?1[3-9]\d[ \-]?\d{4}[ \-]?\d{4}`)
)

// foldWidth turns full-width digits and the full-width @ . + - and space of Chinese text into their ASCII
// forms, so that "１３８００００００００" is found like "13800000000". Everything else stays as it is.
func foldWidth(s string) string {
	if !containsFullWidth(s) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '０' && r <= '９':
			b.WriteRune('0' + (r - '０'))
		case r == '＠':
			b.WriteByte('@')
		case r == '＋':
			b.WriteByte('+')
		case r == '－' || r == '‐' || r == '–':
			b.WriteByte('-')
		case r == '．':
			b.WriteByte('.')
		case r == '　':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func containsFullWidth(s string) bool {
	for _, r := range s {
		if (r >= '０' && r <= '９') || r == '＠' || r == '＋' || r == '－' || r == '‐' || r == '–' || r == '．' || r == '　' {
			return true
		}
	}
	return false
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// replaceNotInDigits replaces the matches of re that are not stuck to a longer run of digits: 13800000000 inside
// 2013800000000123 (an order number, a timestamp) is not a phone number.
func replaceNotInDigits(s string, re *regexp.Regexp, repl string) string {
	var b strings.Builder
	pos := 0 // everything before pos is already copied
	from := 0
	for from <= len(s) {
		loc := re.FindStringIndex(s[from:])
		if loc == nil {
			break
		}
		start, end := from+loc[0], from+loc[1]
		before, _ := utf8.DecodeLastRuneInString(s[:start])
		after, _ := utf8.DecodeRuneInString(s[end:])
		if (start > 0 && isDigit(before)) || (end < len(s) && isDigit(after)) {
			from = start + 1 // look for another match that starts later
			continue
		}
		b.WriteString(s[pos:start])
		b.WriteString(repl)
		pos, from = end, end
		if end == start {
			from++
		}
	}
	b.WriteString(s[pos:])
	return b.String()
}

// Mask removes direct identifiers from text before it is sent to a third party: mainland mobile numbers (with
// +86 and separators) become [电话], e-mail addresses [邮箱], 18-digit ID numbers [证件号], every occurrence of
// each of names (2 characters or more) [候选人], and a URL is cut down to its host as "[链接 host]". Full-width
// digits and signs are folded to ASCII first.
//
// It reduces the exposure, it does not anonymise: companies, schools, cities and free-text details that identify
// a person stay, because the judgement needs them. Landline numbers, bank cards and old 15-digit IDs are not
// recognised.
func Mask(text string, names ...string) string {
	s := foldWidth(text)
	s = urlRe.ReplaceAllString(s, "[链接 $1]")
	s = emailRe.ReplaceAllString(s, MaskEmail)
	s = replaceNotInDigits(s, idRe, MaskIDCard)
	s = replaceNotInDigits(s, phoneRe, MaskPhone)
	return maskNames(s, names)
}

func maskNames(s string, names []string) string {
	var ns []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(foldWidth(n))
		if utf8.RuneCountInString(n) < 2 || seen[n] {
			continue
		}
		seen[n] = true
		ns = append(ns, n)
	}
	sort.Slice(ns, func(i, j int) bool { return len(ns[i]) > len(ns[j]) }) // "王小明" before "王小"
	for _, n := range ns {
		s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(n)).ReplaceAllString(s, MaskName)
	}
	return s
}
