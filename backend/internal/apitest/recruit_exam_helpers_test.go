//go:build integration

package apitest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// examResumeText is a resume with every kind of contact detail in it (the exam writer must never see them).
const (
	examPhone  = "13800138000"
	examEmail  = "examinee.secret@example.com"
	examWeChat = "wx_exam_secret"
	examIDCard = "11010519900307123X"
	examName   = "考生赵六"
)

func examResumeText() string {
	return "姓名：" + examName + "\n手机：138 0013 8000\n邮箱：" + examEmail + "\n微信：" + examWeChat + "\n身份证：" + examIDCard + "\n" +
		"求职意向：后端工程师\n工作经历：2018.03 - 至今 示例科技有限公司 高级后端工程师，负责订单系统的设计与开发，主导微服务拆分，使用 Go、Redis、MySQL。\n" +
		"项目经历：智能风控平台，设计规则引擎，实现毫秒级决策。\n教育经历：2010.09 - 2014.06 示例大学 计算机科学与技术 本科\n"
}

// examCandidate is a candidate of recA (on a vacancy, when job > 0) with a resume the exam can be made from.
func examCandidate(t *testing.T, env *testutil.Env, job int) int {
	t.Helper()
	cid := env.Candidate(t, examName, job, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET resume_text = $2 WHERE id = $1`, cid, examResumeText())
	return cid
}

func epath(cid int, suffix string) string { return "/api/candidates/" + itoa(cid) + "/exams" + suffix }

func examLinkPath(token, suffix string) string {
	return "/api/exam-link/" + url.PathEscape(token) + suffix
}

// knownPaper is a paper with known answers: 20 + 20 + 30 + 30 points.
//
//	1 single choice (A), 2 multiple choice (A, C), 3 short answer (2 points), 4 code (2 points)
func knownPaper() map[string]any {
	return map[string]any{"version": 1, "duration_minutes": 60, "total_score": 100, "questions": []any{
		map[string]any{"id": 1, "type": "single_choice", "dimension": "基础知识", "question": "SECRET-STEM-1", "options": []any{"A. 一", "B. 二", "C. 三", "D. 四"}, "answer": "A", "score": 20},
		map[string]any{"id": 2, "type": "multiple_choice", "dimension": "岗位核心技能", "question": "SECRET-STEM-2", "options": []any{"A. 一", "B. 二", "C. 三", "D. 四"}, "answer": []any{"A", "C"}, "score": 20},
		map[string]any{"id": 3, "type": "short_answer", "dimension": "简历真实性核验", "question": "SECRET-STEM-3", "scoring_points": []any{"SECRET-POINT-A", "SECRET-POINT-B"}, "score": 30},
		map[string]any{"id": 4, "type": "code", "dimension": "岗位核心技能", "question": "SECRET-STEM-4", "language": "python", "scoring_points": []any{"SECRET-POINT-C", "SECRET-POINT-D"}, "score": 30},
	}}
}

func newTokenPair(t *testing.T) (token string, hash []byte) {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:]
}

// seedDraftExam stores a draft with the known paper (a time limit in seconds, 0 = none).
func seedDraftExam(t *testing.T, env *testutil.Env, cid, limitSecs int) int {
	t.Helper()
	paper, _ := json.Marshal(knownPaper())
	return env.QueryInt(t, `INSERT INTO written_exams (candidate_id, job_title, difficulty, questions, time_limit_seconds, created_by_user_id)
		VALUES ($1, '后端工程师', '中级', $2, $3, 't-rec-a') RETURNING id`, cid, paper, limitSecs)
}

// seedSentExam stores a sent exam with the known paper and a link that is valid for 7 days, and returns its token.
func seedSentExam(t *testing.T, env *testutil.Env, cid, limitSecs int) (eid int, token string) {
	t.Helper()
	token, hash := newTokenPair(t)
	paper, _ := json.Marshal(knownPaper())
	eid = env.QueryInt(t, `INSERT INTO written_exams (candidate_id, job_title, status, difficulty, questions, time_limit_seconds, access_token_hash,
		token_expiry, sent_at, created_by_user_id) VALUES ($1, '后端工程师', 'sent', '中级', $2, $3, $4, now() + interval '7 days', now(), 't-rec-a') RETURNING id`,
		cid, paper, limitSecs, hash)
	return eid, token
}

// seedStartedExam is a sent exam whose candidate has started (through the API, so the clock is the server's).
func seedStartedExam(t *testing.T, env *testutil.Env, cid, limitSecs int) (eid int, token string) {
	t.Helper()
	eid, token = seedSentExam(t, env, cid, limitSecs)
	clearExamLimits(t, env)
	want(t, env.Do(t, testutil.Anonymous, "POST", examLinkPath(token, "/start"), map[string]any{}), 200)
	return eid, token
}

// clearExamLimits forgets the rate-limit counters of the public exam routes: every test calls them from the same
// address, far more often than a candidate would; the tests of the limits count.
func clearExamLimits(t *testing.T, env *testutil.Env) {
	t.Helper()
	keys, err := env.Redis.Keys(t.Context(), "ratelimit:exam-*").Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) > 0 {
		if err := env.Redis.Del(t.Context(), keys...).Err(); err != nil {
			t.Fatal(err)
		}
	}
}

// examPub calls a public exam route without a login, with the limits reset first.
func examPub(t *testing.T, env *testutil.Env, method, token, suffix string, body any) *testutil.Resp {
	t.Helper()
	clearExamLimits(t, env)
	return env.Do(t, testutil.Anonymous, method, examLinkPath(token, suffix), body)
}

// examState reads columns of an exam row.
func examStr(t *testing.T, env *testutil.Env, eid int, col string) string {
	t.Helper()
	var s *string
	if err := env.Pool.QueryRow(t.Context(), "SELECT "+col+"::text FROM written_exams WHERE id = $1", eid).Scan(&s); err != nil {
		t.Fatalf("read %s of exam %d: %v", col, eid, err)
	}
	if s == nil {
		return ""
	}
	return *s
}

func examCount(t *testing.T, env *testutil.Env) int {
	t.Helper()
	return env.QueryInt(t, `SELECT count(*) FROM written_exams`)
}

// tokenOfLink is the token of "/public/exam/<token>".
func tokenOfLink(t *testing.T, link string) string {
	t.Helper()
	if !strings.HasPrefix(link, "/public/exam/") {
		t.Fatalf("unexpected link %q", link)
	}
	return strings.TrimPrefix(link, "/public/exam/")
}

// sendExam gives the exam a link as recA and returns its token.
func sendExam(t *testing.T, env *testutil.Env, cid, eid int) string {
	t.Helper()
	r := env.Do(t, recA, "POST", epath(cid, "/"+itoa(eid)+"/send"), nil)
	want(t, r, 200)
	return tokenOfLink(t, r.Map(t)["link"].(string))
}

// answersOf is a full set of answers to the known paper.
func answersOf(single string, multiple []string, short, code string) map[string]any {
	a := map[string]any{}
	if single != "" {
		a["1"] = single
	}
	if multiple != nil {
		a["2"] = multiple
	}
	if short != "" {
		a["3"] = short
	}
	if code != "" {
		a["4"] = code
	}
	return a
}
