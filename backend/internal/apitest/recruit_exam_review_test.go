//go:build integration

package apitest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func review(t *testing.T, env *testutil.Env, who testutil.Identity, cid, eid int, body any) *testutil.Resp {
	t.Helper()
	return env.Do(t, who, "PUT", epath(cid, "/"+itoa(eid)+"/review"), body)
}

func q(got int, comment string) map[string]any { return map[string]any{"got": got, "comment": comment} }

// Without a grader HR's scores are the grading: once every short answer and code question has one, the exam is graded
// (by hand).
func TestExamReviewGradesByHand(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())

	r := review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"3": q(25, "思路清楚")}})
	want(t, r, 200)
	v := r.Map(t)
	if v["status"] != "submitted" || v["total_score"] != nil || v["grade_result"] != nil {
		t.Errorf("one question of two: still submitted, no score yet: %v", v["status"])
	}
	rv := v["review"].(map[string]any)
	if rv["by"] != "t-rec-a" || rv["at"] == nil || rv["questions"].(map[string]any)["3"].(map[string]any)["got"] != float64(25) {
		t.Errorf("review %v", rv)
	}
	if len(events(t, env, cid)) != 1 {
		t.Error("no grading event yet")
	}

	r = review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"4": q(30, "")}})
	want(t, r, 200)
	v = r.Map(t)
	if v["status"] != "graded" || v["total_score"] != float64(95) || v["ai_recommendation"] != "推荐进面" || v["grader"] != "manual" {
		t.Fatalf("40 by code + 25 + 30: %v", v)
	}
	if examStr(t, env, eid, "graded_by_user_id") != "t-rec-a" || examStr(t, env, eid, "graded_at") == "" {
		t.Error("graded by HR")
	}
	g := storedGrade(t, env, eid)
	if g.Grader != "manual" || g.TotalScore != 95 || len(g.PerQuestion) != 4 {
		t.Errorf("grade_result %+v", g)
	}
	for _, p := range g.PerQuestion {
		if p.ID == 3 && (p.AIGot != nil || p.Got != 25 || !p.Overridden || p.ReviewComment != "思路清楚") {
			t.Errorf("question 3 %+v", p)
		}
	}
	ev := events(t, env, cid)
	if len(ev) != 2 || ev[1][0] != "笔试已判卷" || ev[1][1] != "笔试判卷完成：95 分 · 推荐进面" || ev[1][4] != "t-rec-a" {
		t.Errorf("timeline %v", ev)
	}
}

func TestExamReviewOverridesAGradedExamAndKeepsTheGradersWords(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved")["total_score"] != float64(100) {
		t.Fatal("graded 100")
	}
	before := len(events(t, env, cid))

	r := review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"3": q(10, "要点只说了一半"), "1": q(0, "题目有歧义")}})
	want(t, r, 200)
	g := storedGrade(t, env, eid)
	if g.TotalScore != 60 || examStr(t, env, eid, "total_score") != "60" || g.Recommendation != "谨慎" || examStr(t, env, eid, "ai_recommendation") != "谨慎" {
		t.Fatalf("100 - 20 (q3) - 20 (q1) = 60, below the 70 bar: %+v", g)
	}
	for _, p := range g.PerQuestion {
		switch p.ID {
		case 3:
			if p.AIGot == nil || *p.AIGot != 30 || p.Got != 10 || !p.Overridden || p.Comment != "回答完整" || p.ReviewComment != "要点只说了一半" {
				t.Errorf("question 3 keeps what the grader said next to HR's: %+v", p)
			}
		case 1:
			if p.AIGot == nil || *p.AIGot != 20 || p.Got != 0 || !p.Overridden {
				t.Errorf("a choice question can be overridden too: %+v", p)
			}
		}
	}
	if g.OverallComment != "整体表现良好" || len(g.InterviewFollowups) != 2 {
		t.Error("the grader's words stay")
	}
	if d := g.DimensionScores["简历真实性核验"]; d["got"] != 10 || d["full"] != 30 {
		t.Errorf("dimensions %v", g.DimensionScores)
	}
	if len(events(t, env, cid)) != before {
		t.Error("a review of a graded exam is no new grading event")
	}

	// HR's own recommendation wins, the system's stays visible
	want(t, review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{}, "recommendation": "推荐进面"}), 200)
	g = storedGrade(t, env, eid)
	if g.Recommendation != "推荐进面" || g.RecommendationBy != "hr" || g.SystemRecommendation != "谨慎" || examStr(t, env, eid, "ai_recommendation") != "推荐进面" {
		t.Errorf("%+v", g)
	}
	// an empty recommendation hands it back to the thresholds
	want(t, review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{}, "recommendation": ""}), 200)
	if g = storedGrade(t, env, eid); g.Recommendation != "谨慎" || g.RecommendationBy != "system" {
		t.Errorf("%+v", g)
	}
	// null revokes an override
	want(t, review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"3": nil, "1": nil}}), 200)
	if g = storedGrade(t, env, eid); g.TotalScore != 100 || g.Recommendation != "推荐进面" {
		t.Errorf("without overrides it is the grader's again: %+v", g)
	}
	for _, p := range g.PerQuestion {
		if p.Overridden {
			t.Errorf("question %d is still overridden", p.ID)
		}
	}

	// grading again keeps HR's scores and applies them to the new result
	want(t, review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"4": q(5, "代码有误")}}), 200)
	_, evs = grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved")["total_score"] != float64(75) {
		t.Fatalf("a new grading: %v", firstEvent(evs, "saved"))
	}
	g = storedGrade(t, env, eid)
	for _, p := range g.PerQuestion {
		if p.ID == 4 && (p.Got != 5 || !p.Overridden || p.AIGot == nil || *p.AIGot != 30) {
			t.Errorf("HR's override survives a new grading: %+v", p)
		}
	}
	if rv := examStr(t, env, eid, "review"); !strings.Contains(rv, "代码有误") {
		t.Errorf("review %s", rv)
	}
}

func TestExamReviewValidation(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	bad := func(name string, body map[string]any, status int, code, field string) {
		t.Helper()
		r := review(t, env, recA, cid, eid, body)
		wantErr(t, r, status, code)
		if field != "" && errDetails(t, r)["field"] != field {
			t.Errorf("%s: details %v", name, errDetails(t, r))
		}
	}
	bad("below 0", map[string]any{"questions": map[string]any{"3": q(-1, "")}}, 400, "RECRUIT_FIELD_INVALID", "got")
	bad("above the full score", map[string]any{"questions": map[string]any{"3": q(31, "")}}, 400, "RECRUIT_FIELD_INVALID", "got")
	bad("no score", map[string]any{"questions": map[string]any{"3": map[string]any{"comment": "x"}}}, 400, "RECRUIT_FIELD_INVALID", "got")
	bad("a question that is not in the paper", map[string]any{"questions": map[string]any{"9": q(1, "")}}, 400, "RECRUIT_FIELD_INVALID", "questions")
	bad("a key that is no number", map[string]any{"questions": map[string]any{"three": q(1, "")}}, 400, "RECRUIT_FIELD_INVALID", "questions")
	bad("a comment over 2000", map[string]any{"questions": map[string]any{"3": q(1, strings.Repeat("评", 2001))}}, 400, "RECRUIT_FIELD_TOO_LONG", "comment")
	bad("a comment with NUL", map[string]any{"questions": map[string]any{"3": q(1, "a\x00b")}}, 400, "RECRUIT_FIELD_INVALID", "comment")
	bad("an unknown recommendation", map[string]any{"questions": map[string]any{}, "recommendation": "录用"}, 400, "RECRUIT_FIELD_INVALID", "recommendation")
	if r := review(t, env, recA, cid, eid, `{"questions": {"3": {"got": 1.5}}}`); r.Status != 400 {
		t.Errorf("a score that is not a whole number: %s", r)
	}
	if r := review(t, env, recA, cid, eid, `{"questions": []}`); r.Status != 400 {
		t.Errorf("questions that is not an object: %s", r)
	}
	if examStr(t, env, eid, "review") != "{}" {
		t.Errorf("a refused review stores nothing: %s", examStr(t, env, eid, "review"))
	}
	want(t, review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"3": q(30, strings.Repeat("评", 2000)), "4": q(0, "")}}), 200)

	// only a submitted or graded exam can be reviewed
	d := seedDraftExam(t, env, cid, 0)
	s, _ := seedSentExam(t, env, cid, 0)
	for _, id := range []int{d, s} {
		wantErr(t, review(t, env, recA, cid, id, map[string]any{"questions": map[string]any{}}), 409, "RECRUIT_EXAM_REVIEW_STATE")
	}
}

// HR's score given before a grading is applied to the new result (and is read again under the lock when it is stored).
func TestExamGradeAppliesAnEarlierReview(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	want(t, review(t, env, recA, cid, eid, map[string]any{"questions": map[string]any{"3": q(0, "没有回答要点")}}), 200)
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved")["total_score"] != float64(70) {
		t.Errorf("the model gave q3 30 and HR 0: 100 - 30 = 70, got %v", firstEvent(evs, "saved"))
	}
}

func TestExamViewForAnAdminShowsTheShadowOnlyToThem(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := submittedExam(t, env, cid, fullAnswers())
	_, evs := grade(t, env, recA, cid, eid)
	if firstEvent(evs, "saved") == nil {
		t.Fatal("graded")
	}
	// plant a shadow record as the TypeSafe grader would leave it
	env.Exec(t, `UPDATE written_exams SET grade_result = jsonb_set(grade_result, '{shadow}', '{"grader":"typesafe","questions":[]}') WHERE id = $1`, eid)
	for who, hidden := range map[string]bool{"recA": true, "admin": false} {
		id := recA
		if who == "admin" {
			id = testutil.Admin
		}
		r := env.Do(t, id, "GET", epath(cid, ""), nil)
		var list []map[string]json.RawMessage
		r.Decode(t, &list)
		if has := strings.Contains(string(list[0]["grade_result"]), `"shadow"`); has == hidden {
			t.Errorf("%s: shadow visible = %v", who, has)
		}
	}
}
