//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The exam routes join the over-long test (overlong_test.go) from here.
func init() {
	for route, why := range map[string]string{
		"POST /api/candidates/:id/exams/:eid/send":  "a boolean",
		"POST /api/candidates/:id/exams/:eid/grade": "no body",
		"POST /api/exam-link/:token/start":          "no body",
	} {
		noStringInput[route] = why
	}
}

// examOverlongCases are the exam routes with free text: HR's and the candidate's link.
func examOverlongCases(t *testing.T, env *testutil.Env) []writeCase {
	cand := examCandidate(t, env, 0)
	submitted := func() string {
		eid, token := seedStartedExam(t, env, cand, 600)
		want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{}}), 200)
		return epath(cand, "/"+itoa(eid))
	}
	started := func(suffix string) func() string {
		return func() string {
			_, token := seedStartedExam(t, env, examCandidate(t, env, 0), 600)
			clearExamLimits(t, env)
			return examLinkPath(token, suffix)
		}
	}
	return []writeCase{
		{route: "POST /api/candidates/:id/exams/generate", path: fixed(epath(cand, "/generate")), ok: 200, body: map[string]any{
			"difficulty": "中级", "single_choice": 1, "multiple_choice": 0, "short_answer": 1, "code": 0, "time_limit_minutes": 30}},
		{route: "PUT /api/candidates/:id/exams/:eid/review", path: func() string { return submitted() + "/review" }, ok: 200, body: map[string]any{
			"questions": map[string]any{"3": map[string]any{"got": 1, "comment": "评语"}}, "recommendation": "谨慎"}},
		{route: "POST /api/candidates/:id/interview-questions", path: fixed(cpath(cand, "/interview-questions")), ok: 200,
			body: map[string]any{"question": "请讲讲你的项目", "source": "笔试"}},
		{route: "PUT /api/exam-link/:token/answers", path: started("/answers"), ok: 200, body: map[string]any{"seq": 1, "answers": map[string]any{"3": "回答"}}},
		{route: "POST /api/exam-link/:token/submit", path: started("/submit"), ok: 200, body: map[string]any{"seq": 1, "answers": map[string]any{"3": "回答"}}},
	}
}
