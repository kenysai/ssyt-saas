package recruit

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// The answers a candidate sends are checked at the door and refused when they do not fit the paper; rims accepted
// anything and cut the JSON to 12000 characters when grading, so the answers of the last questions were lost without
// a word.

const (
	examMaxShortRunes   = 4000
	examMaxCodeRunes    = 8000
	examMaxAnswersBytes = 240000 // the table refuses more than 262144 bytes of answers: this stays well below
	examLinkBodyLimit   = 256 << 10
	examSmallBodyLimit  = 8 << 10
)

// cleanExamAnswers checks answers (by question id) against the paper and returns what is stored: a letter for a
// single choice, a sorted list of letters for a multiple choice, the text for a short answer or a piece of code. An
// empty answer is left out. Anything that does not fit is RECRUIT_FIELD_INVALID / RECRUIT_FIELD_TOO_LONG on
// "answers".
func cleanExamAnswers(p ExamPaper, in map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for key, v := range in {
		id, err := strconv.Atoi(key)
		q, ok := p.find(id)
		if err != nil || !ok || strconv.Itoa(id) != key {
			return nil, invalid("answers", "作答中含有不属于这套试卷的题目")
		}
		clean, err := cleanExamAnswer(q, v)
		if err != nil {
			return nil, err
		}
		if clean != nil {
			out[key] = clean
		}
	}
	if b, err := json.Marshal(out); err != nil || len(b) > examMaxAnswersBytes {
		return nil, tooLong("answers", examMaxAnswersBytes, "答案内容过长")
	}
	return out, nil
}

func cleanExamAnswer(q ExamQuestion, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch q.Type {
	case QSingle:
		s, ok := v.(string)
		if !ok {
			return nil, invalid("answers", "单选题的答案必须是一个选项字母")
		}
		if s == "" {
			return nil, nil
		}
		if !validLetter(s, len(q.Options)) {
			return nil, invalid("answers", "答案不在选项范围内")
		}
		return s, nil
	case QMultiple:
		list, ok := v.([]any)
		if !ok {
			return nil, invalid("answers", "多选题的答案必须是选项字母的列表")
		}
		seen := map[string]bool{}
		var letters []string
		for _, e := range list {
			s, ok := e.(string)
			if !ok || !validLetter(s, len(q.Options)) {
				return nil, invalid("answers", "答案不在选项范围内")
			}
			if !seen[s] {
				seen[s] = true
				letters = append(letters, s)
			}
		}
		if len(letters) == 0 {
			return nil, nil
		}
		sort.Strings(letters)
		return letters, nil
	default:
		s, ok := v.(string)
		if !ok {
			return nil, invalid("answers", "答案必须是文字")
		}
		if strings.ContainsRune(s, 0) {
			return nil, invalid("answers", "内容含有无法保存的字符")
		}
		limit := examMaxShortRunes
		if q.Type == QCode {
			limit = examMaxCodeRunes
		}
		if runeLen(s) > limit {
			return nil, tooLong("answers", limit, "答案内容过长")
		}
		if strings.TrimSpace(s) == "" {
			return nil, nil
		}
		return s, nil
	}
}

// validLetter says whether s is one of the first n option letters.
func validLetter(s string, n int) bool {
	return len(s) == 1 && strings.Contains(optionLetters[:min(n, len(optionLetters))], s)
}
