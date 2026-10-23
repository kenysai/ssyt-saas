//go:build integration

package apitest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/faketypesafe"
)

type shadowView struct {
	Grader    string `json:"grader"`
	Model     string `json:"model"`
	Error     string `json:"error"`
	Questions []struct {
		ID          int     `json:"id"`
		Got         int     `json:"got"`
		Full        int     `json:"full"`
		LLMGot      *int    `json:"llm_got"`
		NeedsReview bool    `json:"needs_review"`
		Injection   float64 `json:"injection"`
		Points      []struct {
			Point         string    `json:"point"`
			Level         int       `json:"level"`
			Confidence    float64   `json:"confidence"`
			Probabilities []float64 `json:"probabilities"`
		} `json:"points"`
	} `json:"questions"`
}

func storedShadow(t *testing.T, env *testutil.Env, eid int) (shadowView, bool) {
	t.Helper()
	g := storedGrade(t, env, eid)
	if len(g.Shadow) == 0 {
		return shadowView{}, false
	}
	var s shadowView
	if err := json.Unmarshal(g.Shadow, &s); err != nil {
		t.Fatal(err)
	}
	return s, true
}

func tsLevels(level int, conf float64) faketypesafe.Answer {
	probs := map[string]float64{"0": 0.05, "1": 0.05, "2": 0.05}
	probs[itoa(level)] = 0.9
	return faketypesafe.ScoreAnswer(float64(level), probs, conf)
}

// By default TypeSafe is off: nothing is sent to it and nothing is recorded.
func TestExamGradeSendsNothingToTypeSafeByDefault(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved") == nil {
		t.Fatal("graded")
	}
	if n := env.FakeTS.Count(); n != 0 {
		t.Fatalf("TypeSafe was asked %d times with exam_grader_mode at its default", n)
	}
	if _, has := storedShadow(t, env, eid); has {
		t.Error("no shadow record")
	}
	if getSettings(t, env, full).Values["exam_grader_mode"] != "0" {
		t.Error("the default is off")
	}
}

// In the shadow TypeSafe grades the same answers point by point: it is asked for the questions that were answered, with
// the question and the answer only (masked), and what it says is recorded without changing anything.
func TestExamGradeShadowRecordsTypeSafeAndChangesNothing(t *testing.T) {
	env := testutil.New(t)
	want(t, putSetting(env, t, full, "exam_grader_mode", "1"), 200)
	cid := examCandidate(t, env, 0)
	answer3 := "我是" + examName + "，电话 " + examPhone + "，邮箱 " + examEmail + "，先拆分问题再验证。"
	eid := submittedExam(t, env, cid, answersOf("A", []string{"A", "C"}, answer3, "def f(x):\n    return x"))
	// TypeSafe thinks the answers are poor: level 0 for every point
	for _, id := range []string{"p0", "p1"} {
		env.FakeTS.SetAnswer(id, tsLevels(0, 0.9))
	}
	env.FakeTS.SetAnswer("inject", faketypesafe.NoulAnswer(0.05))

	_, evs := grade(t, env, recA, cid, eid)
	saved := firstEvent(evs, "saved")
	if saved == nil {
		t.Fatalf("%v", stagesOf(evs))
	}
	// the official result is the generation model's, untouched by what TypeSafe said
	if saved["total_score"] != float64(100) || saved["recommendation"] != "推荐进面" || saved["grader"] != "llm" || examStr(t, env, eid, "grader") != "llm" {
		t.Errorf("the shadow changed the result: %v", saved)
	}
	g := storedGrade(t, env, eid)
	if g.TotalScore != 100 || g.Recommendation != "推荐进面" {
		t.Errorf("%+v", g)
	}

	// two questions answered, so two requests, each with the two points and the question about the grader
	calls := env.FakeTS.Calls()
	if len(calls) != 2 {
		t.Fatalf("%d requests to TypeSafe, want 2 (one per answered short answer or code question)", len(calls))
	}
	for _, c := range calls {
		if len(c.Questions) != 3 || c.Questions[0].Type != "score" || c.Questions[0].Levels != 3 || c.Questions[2].Type != "noul" || c.Questions[2].ID != "inject" {
			t.Errorf("questions %+v", c.Questions)
		}
		if c.Authorization != "Bearer fake-ts-key" {
			t.Errorf("authorization %q", c.Authorization)
		}
		// no resume, no name, no number, no vacancy, no other question
		everything := c.Body
		for _, leak := range []string{examName, examPhone, "138 0013 8000", examEmail, examWeChat, examIDCard, "智能风控平台", "示例科技", "后端工程师", "SECRET-STEM-1", "SECRET-STEM-2", "岗位职责"} {
			if strings.Contains(everything, leak) {
				t.Errorf("%q was sent to TypeSafe:\n%s", leak, everything)
			}
		}
	}
	// the request of question 3: its state is the stem and the answer, masked (the requests run side by side, in any order)
	var first faketypesafe.Request
	for _, c := range calls {
		if strings.Contains(c.StateJSON, "SECRET-STEM-3") {
			first = c
		}
	}
	var state map[string]string
	if err := json.Unmarshal([]byte(first.StateJSON), &state); err != nil {
		t.Fatalf("no request for question 3: %v", err)
	}
	if len(state) != 2 || !strings.Contains(state["candidate_answer"], "[候选人]") || !strings.Contains(state["candidate_answer"], "[电话]") || !strings.Contains(state["candidate_answer"], "[邮箱]") {
		t.Errorf("the state holds the question and the masked answer only: %v", state)
	}
	for _, c := range calls {
		for _, s := range c.Questions {
			if strings.Contains(s.Instructions, "SECRET-POINT") && s.Type != "score" {
				t.Error("points belong in score questions")
			}
		}
	}
	if !strings.Contains(first.Questions[0].Instructions, "SECRET-POINT-A") || !strings.Contains(first.Questions[1].Instructions, "SECRET-POINT-B") {
		t.Errorf("the scoring points are the questions: %v", first.Questions)
	}

	sh, has := storedShadow(t, env, eid)
	if !has || sh.Grader != "typesafe" || sh.Error != "" || len(sh.Questions) != 2 {
		t.Fatalf("shadow %+v", sh)
	}
	for _, q := range sh.Questions {
		if q.Got != 0 || q.Full != 30 || q.LLMGot == nil || *q.LLMGot != 30 || q.NeedsReview || len(q.Points) != 2 || q.Points[0].Level != 0 {
			t.Errorf("TypeSafe said 0, the model 30, both are kept: %+v", q)
		}
	}
	// an administrator is shown the record, a recruiter is not
	body := func(who testutil.Identity) string { return string(env.Do(t, who, "GET", epath(cid, ""), nil).Body) }
	if !strings.Contains(body(testutil.Admin), `"shadow"`) || strings.Contains(body(recA), `"shadow"`) {
		t.Error("only an administrator sees the shadow")
	}
}

func TestExamGradeShadowDoesNotAskForWhatWasNotAnswered(t *testing.T) {
	env := testutil.New(t)
	want(t, putSetting(env, t, full, "exam_grader_mode", "1"), 200)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, answersOf("A", nil, "短", "def f(): return 1")) // q3 has 1 character, q4 a real answer
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved") == nil {
		t.Fatalf("%v", stagesOf(evs))
	}
	if n := env.FakeTS.Count(); n != 1 {
		t.Fatalf("only the code answer is worth a request, got %d", n)
	}
	sh, _ := storedShadow(t, env, eid)
	byID := map[int]int{}
	for _, q := range sh.Questions {
		byID[q.ID] = q.Got
	}
	if got, ok := byID[3]; !ok || got != 0 {
		t.Errorf("an answer of one character is 0 by code, not a question for TypeSafe: %v", byID)
	}
	if got := byID[4]; got != 30 {
		t.Errorf("the default fake judges the code answer well: %v", byID)
	}
}

func TestExamGradeShadowFlagsDoubtAndAddressedGraders(t *testing.T) {
	env := testutil.New(t)
	want(t, putSetting(env, t, full, "exam_grader_mode", "1"), 200)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	env.FakeTS.SetAnswer("p0", tsLevels(2, 0.3)) // unsure
	env.FakeTS.SetAnswer("p1", tsLevels(2, 0.9))
	env.FakeTS.SetAnswer("inject", faketypesafe.NoulAnswer(0.8)) // the answer talks to the grader
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved")["total_score"] != float64(100) {
		t.Fatal("flags change no score")
	}
	sh, _ := storedShadow(t, env, eid)
	for _, q := range sh.Questions {
		if !q.NeedsReview || q.Injection != 0.8 || q.Got != 30 {
			t.Errorf("flagged but scored as it was: %+v", q)
		}
	}
	// and the other way round: confident and not addressed
	env.FakeTS.SetAnswer("p0", tsLevels(1, 0.9))
	env.FakeTS.SetAnswer("inject", faketypesafe.NoulAnswer(0.2))
	grade(t, env, recA, cid, eid)
	sh, _ = storedShadow(t, env, eid)
	for _, q := range sh.Questions {
		if q.NeedsReview || q.Got != 23 { // (1/2 + 2/2) / 2 of 30 = 22.5, half up
			t.Errorf("a clean judgement: %+v", q)
		}
	}
}

// TypeSafe that fails does not fail the grading: the record says that it failed.
func TestExamGradeShadowFailureLeavesTheGradingAlone(t *testing.T) {
	env := testutil.New(t)
	want(t, putSetting(env, t, full, "exam_grader_mode", "1"), 200)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	env.FakeTS.SetMode(faketypesafe.ModeUnauthorized, 0)
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved") == nil || firstEvent(evs, "saved")["total_score"] != float64(100) {
		t.Fatalf("the grading goes on without TypeSafe: %v", stagesOf(evs))
	}
	sh, has := storedShadow(t, env, eid)
	if !has || sh.Error != "RECRUIT_AI_FAILED" || len(sh.Questions) != 0 {
		t.Errorf("the failure is recorded: %+v", sh)
	}
	if body := string(env.Do(t, testutil.Admin, "GET", epath(cid, ""), nil).Body); strings.Contains(body, "fake-ts-key") {
		t.Error("no key anywhere")
	}
}

// If the generation model fails there is nothing to compare with: TypeSafe is not asked.
func TestExamGradeShadowIsNotAskedWhenTheGradingFails(t *testing.T) {
	env := testutil.New(t)
	want(t, putSetting(env, t, full, "exam_grader_mode", "1"), 200)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	env.FakeAI.SetMode("exam_grade", "error", 1)
	_, evs := grade(t, env, recA, cid, eid)
	wantStreamErrorCode(t, evs, "RECRUIT_AI_FAILED")
	if env.FakeTS.Count() != 0 || examStr(t, env, eid, "status") != "submitted" {
		t.Error("nothing is sent, nothing stored")
	}
}
