package recruit

import "sort"

// The score of an exam is added up by code: the choice questions as graded by code, the others as the grader or HR
// gave them, per question and per dimension. The model's own total (rims took int(result["total_score"]) as it
// was) is kept for comparison only. The recommendation is a function of the score and two thresholds.

const (
	defaultRecHirePct    = 70 // from this share of the points: 推荐进面. A starting value to be tuned on real exams.
	defaultRecCautionPct = 50 // from this share: 谨慎; below it: 不建议
)

// examThresholds are the two recommendation thresholds in percent of the points. Settings that contradict each other
// (the cautious one not below the hiring one) are both ignored.
func examThresholds(hire, caution int) (int, int) {
	if hire < 1 || hire > 100 || caution < 0 || caution >= hire {
		return defaultRecHirePct, defaultRecCautionPct
	}
	return hire, caution
}

// recommendationFor is the suggestion for a score: got of full points.
func recommendationFor(got, full, hirePct, cautionPct int) string {
	hirePct, cautionPct = examThresholds(hirePct, cautionPct)
	switch {
	case full <= 0:
		return RecReject
	case got*100 >= hirePct*full:
		return RecHire
	case got*100 >= cautionPct*full:
		return RecCaution
	}
	return RecReject
}

// dimScore is what one dimension earned.
type dimScore struct {
	Got  int `json:"got"`
	Full int `json:"full"`
}

// examTotals adds up the scores per question (id -> got) into the total and the scores per dimension. A question
// that has no score yet counts 0 of its full score.
func examTotals(p ExamPaper, got map[int]int) (total, full int, dims map[string]dimScore) {
	dims = map[string]dimScore{}
	for _, q := range p.Questions {
		g := min(max(got[q.ID], 0), q.Score)
		total += g
		full += q.Score
		d := dims[q.Dimension]
		d.Got += g
		d.Full += q.Score
		dims[q.Dimension] = d
	}
	return total, full, dims
}

// subjectiveIDs lists the ids of the questions a grader or HR scores (everything but the choice questions).
func subjectiveIDs(p ExamPaper) []int {
	var ids []int
	for _, q := range p.Questions {
		if !q.IsChoice() {
			ids = append(ids, q.ID)
		}
	}
	sort.Ints(ids)
	return ids
}
