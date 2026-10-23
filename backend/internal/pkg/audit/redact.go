package audit

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	redacted        = "[redacted]"
	maxQueryValue   = 100
	maxQueryParams  = 20
	maxQueryLen     = 1000
	maxPathLen      = 500
	maxDetailString = 200
	maxDetailsBytes = 4096
)

// clean makes s safe for a PostgreSQL text column (valid UTF-8, no NUL) and at most max characters long.
func clean(s string, max int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	if strings.ContainsRune(s, 0) {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

// words splits a parameter name into lower-case words: employee_id -> [employee id], msgSignature -> [msg signature].
func words(key string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	var prev rune
	for _, r := range key {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
		prev = r
	}
	flush()
	return out
}

var secretWords = map[string]bool{
	"token": true, "secret": true, "pwd": true, "code": true, "sig": true, "signature": true, "nonce": true,
	"echostr": true, "state": true, "authorization": true, "auth": true, "key": true, "credential": true,
	"credentials": true, "apikey": true, "msgsignature": true, "cookie": true, "jwt": true, "otp": true,
}

// isSecretKey: parameter names whose value must never be stored. Matching is by whole word, so "assignee_id" and
// "keyword" (a search box the audit trail is meant to keep) are not caught by "sig" and "key".
func isSecretKey(key string) bool {
	for _, w := range words(key) {
		if secretWords[w] || strings.HasPrefix(w, "passw") {
			return true
		}
	}
	return false
}

// maskKind says how a personal value is masked: "phone", "email", "idcard" or "".
func maskKind(key string) string {
	for _, w := range words(key) {
		switch w {
		case "phone", "mobile", "tel", "telephone":
			return "phone"
		case "email", "mail":
			return "email"
		case "idcard", "idnumber":
			return "idcard"
		}
	}
	k := strings.ToLower(key)
	if strings.Contains(k, "id_card") || strings.Contains(k, "idcard") {
		return "idcard"
	}
	return ""
}

var digitRun = regexp.MustCompile(`\d{7,}`)

// sepPhone is a mainland mobile number typed with separators (138-0000-1111, 138 0000 1111, +86 138.0000.1111,
// (138)0000-1111): NormalizePhone strips them, so a search by such a number is a search by phone.
var sepPhone = regexp.MustCompile(`(?:\+?86[ .-]?)?\(?1[3-9]\d\)?[ .-]?\d{4}[ .-]?\d{4}`)

// MaskNumbers masks long digit runs (phone numbers, ID card numbers, bank accounts): 13812345678 -> 138****5678,
// and a mobile number written with separators the same way.
func MaskNumbers(s string) string {
	// unbroken runs first, so that the pattern below never cuts into a long number
	s = digitRun.ReplaceAllStringFunc(s, func(m string) string {
		if len(m) >= 11 {
			return m[:3] + "****" + m[len(m)-4:]
		}
		return m[:1] + "***" + m[len(m)-2:]
	})
	return sepPhone.ReplaceAllStringFunc(s, func(m string) string {
		var d []byte
		for i := 0; i < len(m); i++ {
			if m[i] >= '0' && m[i] <= '9' {
				d = append(d, m[i])
			}
		}
		d = d[len(d)-11:]
		return string(d[:3]) + "****" + string(d[7:])
	})
}

func maskValue(kind, v string) string {
	if v == "" {
		return v
	}
	switch kind {
	case "email":
		if at := strings.LastIndex(v, "@"); at > 0 {
			r := []rune(v[:at])
			return string(r[:1]) + "***" + v[at:]
		}
		return "***"
	case "phone", "idcard":
		if m := MaskNumbers(v); m != v {
			return m
		}
		r := []rune(v)
		if len(r) <= 4 {
			return "****"
		}
		return string(r[:3]) + "****" + string(r[len(r)-2:])
	}
	return v
}

// RedactQuery returns a query string that is safe to store: secrets replaced, personal values masked, long values
// cut, at most 20 parameters and 1000 characters. Keys are sorted so equal queries compare equal.
func RedactQuery(raw string) string {
	if raw == "" {
		return ""
	}
	vals, _ := url.ParseQuery(raw) // a malformed pair is dropped, the rest is kept
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	n := 0
	for _, k := range keys {
		for _, v := range vals[k] {
			if n >= maxQueryParams {
				break
			}
			switch {
			case isSecretKey(k):
				v = redacted
			case maskKind(k) != "":
				v = maskValue(maskKind(k), v)
			default:
				v = MaskNumbers(v)
			}
			if b.Len() > 0 {
				b.WriteByte('&')
			}
			b.WriteString(url.QueryEscape(clean(k, 50)))
			b.WriteByte('=')
			b.WriteString(url.QueryEscape(clean(v, maxQueryValue)))
			n++
		}
	}
	return clean(b.String(), maxQueryLen)
}

// RedactPath rebuilds the concrete path from the route pattern. The values of secret parameters (an activation
// link's :token) are replaced. It also returns the first parameter's value (the resource id), "" when that is secret.
func RedactPath(route string, params gin.Params) (path, resourceID string) {
	segs := strings.Split(route, "/")
	first := true
	for i, s := range segs {
		if !isParam(s) {
			continue
		}
		name := s[1:]
		val, _ := params.Get(name)
		if strings.HasPrefix(s, "*") {
			val = strings.TrimPrefix(val, "/")
		}
		if isSecretKey(name) {
			val = redacted
		}
		if first {
			first = false
			if val != redacted {
				resourceID = clean(val, 100)
			}
		}
		segs[i] = clean(val, 100)
	}
	return clean(strings.Join(segs, "/"), maxPathLen), resourceID
}

var secretDetailParts = []string{"password", "passwd", "token", "secret", "authorization", "signature", "credential",
	"assertion", "resume", "content", "text", "body", "avatar", "id_card", "idcard", "base64", "cookie"}

func isSecretDetailKey(k string) bool {
	l := strings.ToLower(k)
	for _, p := range secretDetailParts {
		if strings.Contains(l, p) {
			return true
		}
	}
	return false
}

// sanitizeValue keeps basic values only: strings (cut to 200), booleans, numbers, string slices.
func sanitizeValue(v any) (any, bool) {
	switch x := v.(type) {
	case nil:
		return nil, true
	case string:
		return MaskNumbers(clean(x, maxDetailString)), true
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return x, true
	case []string:
		out := make([]string, 0, len(x))
		for i, s := range x {
			if i >= 20 {
				break
			}
			out = append(out, MaskNumbers(clean(s, maxDetailString)))
		}
		return out, true
	}
	return nil, false
}

// RedactDetails returns the details safe to store, or {"truncated":true} when they exceed 4 KB.
func RedactDetails(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		k = clean(k, 50)
		if isSecretDetailKey(k) {
			out[k] = redacted
			continue
		}
		if sv, ok := sanitizeValue(v); ok {
			out[k] = sv
		}
	}
	if raw, err := json.Marshal(out); err != nil || len(raw) > maxDetailsBytes {
		return map[string]any{"truncated": true}
	}
	return out
}
