package exam

import (
	"strings"
	"testing"
)

func TestNormalizeQuestionSet(t *testing.T) {
	raw := &questionSetRaw{
		DurationMinutes: 60,
		TotalScore:      0, // should be derived from question scores
		Questions: []struct {
			ID            int      `json:"id"`
			Type          string   `json:"type"`
			Dimension     string   `json:"dimension"`
			Question      string   `json:"question"`
			Options       []string `json:"options"`
			Answer        any      `json:"answer"`
			ScoringPoints string   `json:"scoring_points"`
			Language      string   `json:"language"`
			Score         int      `json:"score"`
		}{
			{ID: 0, Type: "single_choice", Question: "What is Go?", Options: []string{"A. lang", "B. animal"}, Answer: "A", Score: 10},
			{ID: 2, Type: "bogus_type", Question: "Explain concurrency", Score: 20},
			{ID: 3, Type: "code", Question: "", Score: 5}, // empty question text should be dropped
		},
	}

	qs := normalizeQuestionSet(raw)

	if len(qs.Questions) != 2 {
		t.Fatalf("len(Questions) = %d, want 2 (empty-question entry should be dropped)", len(qs.Questions))
	}
	if qs.Questions[0].ID != 1 {
		t.Errorf("Questions[0].ID = %d, want 1 (defaulted from position)", qs.Questions[0].ID)
	}
	if qs.Questions[1].Type != QuestionShortAnswer {
		t.Errorf("Questions[1].Type = %q, want %q (invalid type falls back to short_answer)", qs.Questions[1].Type, QuestionShortAnswer)
	}
	if qs.Questions[1].Dimension != "岗位核心技能" {
		t.Errorf("Questions[1].Dimension = %q, want default 岗位核心技能", qs.Questions[1].Dimension)
	}
	if qs.TotalScore != 30 {
		t.Errorf("TotalScore = %d, want 30 (sum of question scores)", qs.TotalScore)
	}
}

func TestNormalizeQuestionSetDefaultsTotalScoreTo100WhenNoQuestions(t *testing.T) {
	qs := normalizeQuestionSet(&questionSetRaw{})
	if qs.TotalScore != 100 {
		t.Errorf("TotalScore = %d, want 100 default", qs.TotalScore)
	}
}

func TestStripAnswers(t *testing.T) {
	qs := &QuestionSet{
		TotalScore: 100,
		Questions: []Question{
			{ID: 1, Type: QuestionSingleChoice, Question: "q1", Options: []string{"A", "B"}, Answer: "A", Score: 10},
			{ID: 2, Type: QuestionCode, Question: "q2", Language: "python", ScoringPoints: "secret rubric", Score: 20},
		},
	}

	public := stripAnswers(qs)

	if len(public.Questions) != 2 {
		t.Fatalf("len(Questions) = %d, want 2", len(public.Questions))
	}
	// Options should survive (candidate needs to see choices)
	if len(public.Questions[0].Options) != 2 {
		t.Errorf("Questions[0].Options lost, want 2 options preserved")
	}
	// Language should survive (candidate needs to know code language)
	if public.Questions[1].Language != "python" {
		t.Errorf("Questions[1].Language = %q, want %q", public.Questions[1].Language, "python")
	}
}

func TestNormalizeRecommendation(t *testing.T) {
	tests := []struct{ in, want string }{
		{"推荐进面", "推荐进面"},
		{"谨慎", "谨慎"},
		{"不建议", "不建议"},
		{"maybe", "谨慎"}, // invalid falls back to caution
		{"", "谨慎"},
	}
	for _, tt := range tests {
		if got := normalizeRecommendation(tt.in); got != tt.want {
			t.Errorf("normalizeRecommendation(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBuildCandidateContext(t *testing.T) {
	title := "高级工程师"
	company := "字节跳动"
	exp := 5
	c := &candidateInfo{CurrentTitle: &title, CurrentCompany: &company, Experience: &exp}

	got := buildCandidateContext(c)

	if !strings.Contains(got, "高级工程师") || !strings.Contains(got, "字节跳动") {
		t.Errorf("buildCandidateContext() = %q, want it to mention title and company", got)
	}
	if !strings.Contains(got, "5年") {
		t.Errorf("buildCandidateContext() = %q, want it to mention experience", got)
	}
}

func TestBuildCandidateContextEmpty(t *testing.T) {
	got := buildCandidateContext(&candidateInfo{})
	if got != "" {
		t.Errorf("buildCandidateContext(empty) = %q, want empty string", got)
	}
}

func TestExtractJSONObjectExam(t *testing.T) {
	tests := []struct{ name, input, want string }{
		{"plain", `{"a":1}`, `{"a":1}`},
		{"fenced", "```json\n{\"a\":1}\n```", `{"a":1}`},
		{"no json", "nothing here", "nothing here"},
	}
	for _, tt := range tests {
		if got := strings.TrimSpace(extractJSONObject(tt.input)); got != tt.want {
			t.Errorf("%s: extractJSONObject(%q) = %q, want %q", tt.name, tt.input, got, tt.want)
		}
	}
}
