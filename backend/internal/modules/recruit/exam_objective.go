package recruit

import (
	"slices"
	"sort"
	"strconv"
)

// The choice questions are graded by code, never by a model: the answer is the letters or it is not. A single choice
// is right when the letter is the reference one; a multiple choice only when the set of letters is exactly the
// reference set (no part marks: rims left "多选错一即按 0 或部分分酌情" to the model, which is a different grade
// every time). A question left unanswered is 0.

// answerLetters reads an answer as a sorted, repeat-free list of letters: a string for a single choice, a list of
// strings for a multiple choice (the stored form of both is JSON, so a list arrives as []any).
func answerLetters(v any) []string {
	var raw []string
	switch x := v.(type) {
	case string:
		raw = []string{x}
	case []string:
		raw = x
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
	seen := map[string]bool{}
	var out []string
	for _, s := range raw {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// gradeChoice is the score of a choice question: the full score or 0.
func gradeChoice(q ExamQuestion, answer any) int {
	want := answerLetters(q.Answer)
	got := answerLetters(answer)
	if len(want) == 0 || len(got) == 0 {
		return 0
	}
	if q.Type == QSingle && len(got) != 1 {
		return 0
	}
	if slices.Equal(want, got) {
		return q.Score
	}
	return 0
}

// objectiveResult is the code-graded part of an exam.
type objectiveResult struct {
	Got, Full  int
	ByQuestion map[int]int // question id -> score, choice questions only
}

// gradeObjective grades every choice question of the paper against the answers (keyed by the question id as text).
func gradeObjective(p ExamPaper, answers map[string]any) objectiveResult {
	r := objectiveResult{ByQuestion: map[int]int{}}
	for _, q := range p.Questions {
		if !q.IsChoice() {
			continue
		}
		got := gradeChoice(q, answers[strconv.Itoa(q.ID)])
		r.ByQuestion[q.ID] = got
		r.Got += got
		r.Full += q.Score
	}
	return r
}
