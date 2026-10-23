package recruit

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What the model's answer to "make an exam" becomes before anything is stored. rims' _normalize_exam_questions only
// filled in what was missing (a wrong type became a short answer without scoring points, the model's total was
// trusted); the checks here refuse a question that cannot be graded and make the paper worth exactly 100 points.

const (
	examMaxQuestions     = 30  // the sum of the counts HR can ask for, and the most a paper keeps
	examMaxDurationMin   = 480 // the longest limit, in minutes
	examMinOptions       = 2
	examMaxOptions       = 6
	examMaxPointsPerQ    = 12
	examMaxPointRunes    = 500
	examMaxLanguageRunes = 32
)

var (
	optionPrefix   = regexp.MustCompile(`^[A-Fa-f]\s*[\.\)、．:：]`)
	letterListRe   = regexp.MustCompile(`^[A-Fa-f](?:[\s,，、;；]*[A-Fa-f])*$`)
	pointNumbering = regexp.MustCompile(`^\s*(?:\d{1,2}\s*[\.、．\)）]|[（(]\d{1,2}[）)]|[①-⑩]|[-*•·])\s*`)
	inlineNumber   = regexp.MustCompile(`(?:^|[\s：:，,])(\d{1,2}\s*[\.、．\)）])`)
)

// optionLetters are the letters a choice can be labelled with.
const optionLetters = "ABCDEF"

func isQuestionType(t string) bool {
	return t == QSingle || t == QMultiple || t == QShort || t == QCode
}

// normalizeExamPaper builds the paper from the model's JSON object. Questions that cannot be used are dropped; the
// caller treats a paper with no question as the model having returned nothing.
func normalizeExamPaper(data map[string]any) ExamPaper {
	raw, _ := data["questions"].([]any)
	var qs []ExamQuestion
	var weights []int
	for _, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			continue
		}
		typ := strings.TrimSpace(anyString(m["type"]))
		stem := strings.TrimSpace(anyString(m["question"]))
		if !isQuestionType(typ) || stem == "" {
			continue
		}
		q := ExamQuestion{Type: typ, Dimension: examDimension(anyString(m["dimension"])), Question: stem}
		switch typ {
		case QSingle, QMultiple:
			opts := cleanOptions(m["options"])
			if len(opts) < examMinOptions || len(opts) > examMaxOptions {
				continue
			}
			letters := parseLetters(m["answer"], len(opts))
			if len(letters) == 0 || (typ == QSingle && len(letters) != 1) {
				continue
			}
			q.Options = opts
			if typ == QSingle {
				q.Answer = letters[0]
			} else {
				q.Answer = letters
			}
		default:
			pts := splitScoringPoints(m["scoring_points"])
			if len(pts) == 0 {
				continue
			}
			q.ScoringPoints = pts
			if typ == QCode {
				q.Language = strings.ToLower(truncateRunes(strings.TrimSpace(anyString(m["language"])), examMaxLanguageRunes))
				if q.Language == "" {
					q.Language = "text"
				}
			}
		}
		qs = append(qs, q)
		weights = append(weights, anyInt(m["score"]))
		if len(qs) == examMaxQuestions {
			break
		}
	}
	scores := distributeExamScore(weights, examTotal)
	for i := range qs {
		qs[i].ID = i + 1
		qs[i].Score = scores[i]
	}
	return ExamPaper{
		Version:         examVersion,
		DurationMinutes: min(max(anyInt(data["duration_minutes"]), 0), examMaxDurationMin),
		TotalScore:      examTotal,
		Questions:       qs,
	}
}

// examDimension keeps one of the four dimensions; anything else is filed under the core skills (rims).
func examDimension(s string) string {
	s = strings.TrimSpace(s)
	for _, d := range examDimensions {
		if s == d {
			return d
		}
	}
	return DimCore
}

// cleanOptions reads the options and labels each with its letter when the model did not ("A. ...").
func cleanOptions(v any) []string {
	list, _ := v.([]any)
	var out []string
	for i, o := range list {
		s := strings.TrimSpace(anyString(o))
		if s == "" {
			return nil // an empty option makes the question unanswerable
		}
		if i < len(optionLetters) && !optionPrefix.MatchString(s) {
			s = string(optionLetters[i]) + ". " + s
		}
		out = append(out, s)
	}
	return out
}

// parseLetters reads a reference answer ("A", ["A","C"], "A,C", "AC"): upper-case, without repeats, in order; nil
// when it names a letter that is not among the n options or is not a list of letters at all.
func parseLetters(v any, n int) []string {
	var raw []string
	switch x := v.(type) {
	case string:
		raw = append(raw, x)
	case []any:
		for _, e := range x {
			s, ok := e.(string)
			if !ok {
				return nil
			}
			raw = append(raw, s)
		}
	default:
		return nil
	}
	seen := map[byte]bool{}
	for _, s := range raw {
		s = strings.TrimSpace(s)
		var letters string
		switch {
		case letterListRe.MatchString(s):
			letters = s
		case optionPrefix.MatchString(s): // "A. the text of the option"
			letters = s[:1]
		default:
			return nil
		}
		for i := 0; i < len(letters); i++ {
			c := letters[i]
			if c >= 'a' && c <= 'f' {
				c -= 'a' - 'A'
			}
			if c < 'A' || c > 'F' {
				continue // a separator
			}
			if int(c-'A') >= n {
				return nil
			}
			seen[c] = true
		}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, string(c))
	}
	sort.Strings(out)
	return out
}

// splitScoringPoints reads the scoring points: a list of strings, or (rims' format, and what an administrator's own
// prompt may still ask for) one text split at line breaks, semicolons and numbering. A text that does not split is
// one point.
func splitScoringPoints(v any) []string {
	var parts []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if s := strings.TrimSpace(anyString(e)); s != "" {
				parts = append(parts, s)
			}
		}
	case string:
		parts = splitPointText(x)
	}
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(pointNumbering.ReplaceAllString(p, ""))
		if p == "" {
			continue
		}
		out = append(out, truncateRunes(p, examMaxPointRunes))
		if len(out) == examMaxPointsPerQ {
			break
		}
	}
	return out
}

func splitPointText(s string) []string {
	var parts []string
	for _, line := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' || r == ';' || r == '；' }) {
		if idx := inlineNumber.FindAllStringSubmatchIndex(line, -1); len(idx) >= 2 {
			if head := strings.TrimSpace(line[:idx[0][2]]); head != "" {
				parts = append(parts, head)
			}
			for i, loc := range idx {
				end := len(line)
				if i+1 < len(idx) {
					end = idx[i+1][2]
				}
				parts = append(parts, line[loc[2]:end])
			}
			continue
		}
		parts = append(parts, line)
	}
	if len(parts) == 0 {
		if t := strings.TrimSpace(s); t != "" {
			return []string{t}
		}
	}
	return parts
}

// examMaxWeight caps a weight the model gave a question: a made-up one must not overflow the arithmetic.
const examMaxWeight = 1000

// distributeExamScore shares total over the questions in proportion to the weights the model gave them (the
// largest-remainder method, so the sum is exactly total). A weight that is not positive counts as the average of
// the others (all equal when none is given); every question keeps at least one point.
func distributeExamScore(weights []int, total int) []int {
	n := len(weights)
	if n == 0 {
		return nil
	}
	sum, pos := 0, 0
	for _, w := range weights {
		w = min(w, examMaxWeight)
		if w > 0 {
			sum += w
			pos++
		}
	}
	fallback := 1
	if pos > 0 {
		fallback = max(1, int(math.Round(float64(sum)/float64(pos))))
	}
	w := make([]int, n)
	W := 0
	for i, x := range weights {
		x = min(x, examMaxWeight)
		if x <= 0 {
			x = fallback
		}
		w[i] = x
		W += x
	}
	out := make([]int, n)
	type rem struct{ i, r int }
	rems := make([]rem, n)
	given := 0
	for i := range w {
		out[i] = w[i] * total / W
		rems[i] = rem{i, w[i] * total % W}
		given += out[i]
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].r > rems[b].r })
	for k := 0; given < total && k < n; k++ {
		out[rems[k].i]++
		given++
	}
	// a tiny weight can leave a question with nothing: take a point from the richest
	for i := range out {
		if out[i] > 0 {
			continue
		}
		richest := 0
		for j := range out {
			if out[j] > out[richest] {
				richest = j
			}
		}
		if out[richest] <= 1 {
			break // more questions than points: cannot happen with 30 questions and 100 points
		}
		out[richest]--
		out[i]++
	}
	return out
}

// anyString reads a JSON value as text ("" for anything that is not a string).
func anyString(v any) string {
	s, _ := v.(string)
	return s
}

// anyInt reads a JSON number (or a numeric string) as a whole number; 0 when it is neither.
func anyInt(v any) int {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0
		}
		return int(math.Round(x))
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return int(math.Round(f))
	}
	return 0
}

// runeLen is the number of characters of s.
func runeLen(s string) int { return utf8.RuneCountInString(s) }
