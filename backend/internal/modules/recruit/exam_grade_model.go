package recruit

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// What a grading is, and how it becomes the result stored in written_exams.grade_result. The shape of the result is
// rims' ({total_score, dimension_scores, per_question, overall_comment, strengths, weaknesses, recommendation,
// interview_followups}) so that what reads it is the same, with additions: who graded, the model's own opinion kept
// for comparison, the score the grader gave next to the score in force (after HR's review), and the system's
// recommendation next to HR's.

// ExamPointResult is how one scoring point fared with the point-by-point grader.
type ExamPointResult struct {
	Point         string    `json:"point"`
	Level         int       `json:"level"` // 0 not mentioned, 1 vague, 2 clearly right
	Confidence    float64   `json:"confidence"`
	Probabilities []float64 `json:"probabilities"`
}

// ExamQuestionScore is what a grader says about one short-answer or code question.
type ExamQuestionScore struct {
	Got         int
	Comment     string
	NeedsReview bool
	Points      []ExamPointResult
	// Injection is the probability that the answer addresses the grader (point-by-point grader only).
	Injection float64
}

// ExamGrading is the outcome of a grader: a score per short-answer or code question and the words around them.
// Totals, dimensions and the recommendation are not its business: the code adds them up.
type ExamGrading struct {
	Questions           map[int]ExamQuestionScore
	Overall             string
	Strengths           []string
	Weaknesses          []string
	Followups           []string
	ModelRecommendation string
	ModelTotal          *int
	Grader              string // llm / typesafe / code
	Model               string
}

// ExamGradeInput is what a grader reads. The candidate's name is there for masking only.
type ExamGradeInput struct {
	Paper         ExamPaper
	Answers       map[string]any
	JobTitle      string
	JD            string
	CandidateName string
	Objective     objectiveResult
	Config        ExamConfig
	EnvModel      string
}

// ExamGradeProgress are the optional callbacks of a streamed grading; with Delta set the grading streams.
type ExamGradeProgress struct {
	Calling func(model string)
	Delta   func(text string, total int)
	Parsing func(chars int)
}

// ExamGrader grades the short answers and the code questions of an exam. The model behind it is an implementation
// detail: the generation model (LLMExamGrader) or TypeSafe's point-by-point judgement (TypeSafeExamGrader). An error
// is the failure of the step (see failureCode): no score is ever invented.
type ExamGrader interface {
	Grade(ctx context.Context, in ExamGradeInput, prog ExamGradeProgress) (*ExamGrading, error)
}

// ---------------------------------------------------------------- the stored result

type examQuestionGrade struct {
	ID            int    `json:"id"`
	Got           int    `json:"got"`    // in force: HR's override, else the grader's
	AIGot         *int   `json:"ai_got"` // what the grader (or the code, for a choice) gave; null when nobody scored it
	Full          int    `json:"full"`
	Comment       string `json:"comment"`
	ReviewComment string `json:"review_comment,omitempty"`
	Overridden    bool   `json:"overridden,omitempty"`
	NeedsReview   bool   `json:"needs_review,omitempty"`
}

type examGradeResult struct {
	TotalScore           int                 `json:"total_score"`
	DimensionScores      map[string]dimScore `json:"dimension_scores"`
	PerQuestion          []examQuestionGrade `json:"per_question"`
	OverallComment       string              `json:"overall_comment"`
	Strengths            []string            `json:"strengths"`
	Weaknesses           []string            `json:"weaknesses"`
	Recommendation       string              `json:"recommendation"`
	RecommendationBy     string              `json:"recommendation_by"`     // system / hr
	SystemRecommendation string              `json:"system_recommendation"` // what the thresholds say, whatever HR chose
	InterviewFollowups   []string            `json:"interview_followups"`
	Grader               string              `json:"grader"`
	Model                string              `json:"model,omitempty"`
	ModelRecommendation  string              `json:"model_recommendation,omitempty"`
	ModelTotalScore      *int                `json:"model_total_score,omitempty"`
	// Shadow is what the point-by-point grader said, kept for evaluation; only an administrator is shown it.
	Shadow json.RawMessage `json:"shadow,omitempty"`
}

// examReview is HR's overrides (written_exams.review).
type examReview struct {
	By             string                 `json:"by,omitempty"`
	At             *time.Time             `json:"at,omitempty"`
	Questions      map[string]examReviewQ `json:"questions,omitempty"`
	Recommendation string                 `json:"recommendation,omitempty"`
}

type examReviewQ struct {
	Got     int    `json:"got"`
	Comment string `json:"comment,omitempty"`
}

func parseExamReview(raw []byte) examReview {
	var r examReview
	_ = json.Unmarshal(raw, &r) // a column that is '{}' or unreadable is no review
	return r
}

const (
	recBySystem = "system"
	recByHR     = "hr"
)

// assembleExamGrade builds the result of a grading: the choice questions as the code graded them, the others as the
// grader scored them, then totals, dimensions and the recommendation by code with HR's review applied.
func assembleExamGrade(g *ExamGrading, p ExamPaper, answers map[string]any, review examReview, hire, caution int) *examGradeResult {
	obj := gradeObjective(p, answers)
	res := &examGradeResult{
		DimensionScores: map[string]dimScore{}, PerQuestion: []examQuestionGrade{}, Strengths: []string{}, Weaknesses: []string{},
		InterviewFollowups: []string{}, OverallComment: g.Overall, Grader: g.Grader, Model: g.Model, ModelRecommendation: g.ModelRecommendation,
		ModelTotalScore: g.ModelTotal,
	}
	res.Strengths = append(res.Strengths, g.Strengths...)
	res.Weaknesses = append(res.Weaknesses, g.Weaknesses...)
	res.InterviewFollowups = append(res.InterviewFollowups, g.Followups...)
	for _, q := range p.Questions {
		e := examQuestionGrade{ID: q.ID, Full: q.Score}
		if q.IsChoice() {
			got := obj.ByQuestion[q.ID]
			e.AIGot = &got
		} else if s, ok := g.Questions[q.ID]; ok {
			got := min(max(s.Got, 0), q.Score)
			e.AIGot, e.Comment, e.NeedsReview = &got, s.Comment, s.NeedsReview
		}
		res.PerQuestion = append(res.PerQuestion, e)
	}
	recomputeExamGrade(res, p, review, hire, caution)
	return res
}

// recomputeExamGrade applies HR's review to a result and adds everything up again: the score in force per question
// (HR's override, else the grader's, else 0), the total and the dimensions, the system's recommendation and the one in
// force (HR's own when set). The grader's scores and comments are never touched.
func recomputeExamGrade(res *examGradeResult, p ExamPaper, review examReview, hire, caution int) {
	got := map[int]int{}
	for i := range res.PerQuestion {
		e := &res.PerQuestion[i]
		e.Got, e.Overridden, e.ReviewComment = 0, false, ""
		if e.AIGot != nil {
			e.Got = *e.AIGot
		}
		if o, ok := review.Questions[strconv.Itoa(e.ID)]; ok {
			e.Got, e.Overridden, e.ReviewComment = min(max(o.Got, 0), e.Full), true, o.Comment
		}
		got[e.ID] = e.Got
	}
	total, full, dims := examTotals(p, got)
	res.TotalScore, res.DimensionScores = total, dims
	res.SystemRecommendation = recommendationFor(total, full, hire, caution)
	res.Recommendation, res.RecommendationBy = res.SystemRecommendation, recBySystem
	if review.Recommendation != "" {
		res.Recommendation, res.RecommendationBy = review.Recommendation, recByHR
	}
}

// subjectiveScored says whether every short-answer and code question of the paper has a score in force: from the
// grader or from HR.
func subjectiveScored(res *examGradeResult, p ExamPaper, review examReview) bool {
	given := map[int]bool{}
	for _, e := range res.PerQuestion {
		given[e.ID] = e.AIGot != nil
	}
	for _, id := range subjectiveIDs(p) {
		if _, ok := review.Questions[strconv.Itoa(id)]; !ok && !given[id] {
			return false
		}
	}
	return true
}
