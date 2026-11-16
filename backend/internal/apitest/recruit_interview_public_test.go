//go:build integration

package apitest

import (
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func fbPath(token string) string { return "/api/interview-feedback/" + url.PathEscape(token) }

// feedbackLink gives the candidate an interview and its feedback link (made through the HR API), and returns the
// interview id and the token.
func feedbackLink(t *testing.T, env *testutil.Env, cid int) (iid int, token string) {
	t.Helper()
	iid = idOf(addInterview(t, env, recA, cid, nil))
	r := env.Do(t, recA, "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), nil)
	want(t, r, 200)
	return iid, r.Map(t)["token"].(string)
}

// clearFeedbackLimits forgets the rate-limit counters of the public feedback routes: every test calls the routes
// from the same address, far more often than a person would.
func clearFeedbackLimits(t *testing.T, env *testutil.Env) {
	t.Helper()
	keys, err := env.Redis.Keys(t.Context(), "ratelimit:interview-feedback-*").Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) > 0 {
		if err := env.Redis.Del(t.Context(), keys...).Err(); err != nil {
			t.Fatal(err)
		}
	}
}

// publicGet and publicPost call the public routes without a login, with the rate limit reset first; the rate
// limit test uses limitedGet and limitedPost, which count.
func publicGet(t *testing.T, env *testutil.Env, token string) *testutil.Resp {
	t.Helper()
	clearFeedbackLimits(t, env)
	return limitedGet(t, env, token)
}

func publicPost(t *testing.T, env *testutil.Env, token string, body any) *testutil.Resp {
	t.Helper()
	clearFeedbackLimits(t, env)
	return limitedPost(t, env, token, body)
}

func limitedGet(t *testing.T, env *testutil.Env, token string) *testutil.Resp {
	t.Helper()
	return env.Do(t, testutil.Anonymous, "GET", fbPath(token), nil)
}

func limitedPost(t *testing.T, env *testutil.Env, token string, body any) *testutil.Resp {
	t.Helper()
	return env.Do(t, testutil.Anonymous, "POST", fbPath(token), body)
}

// jsonKeys lists every object key anywhere in the data of an answer, sorted and without duplicates.
func jsonKeys(t *testing.T, body []byte) []string {
	t.Helper()
	var env struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	v := env.Data
	set := map[string]bool{}
	var walk func(any)
	walk = func(x any) {
		switch y := x.(type) {
		case map[string]any:
			for k, e := range y {
				set[k] = true
				walk(e)
			}
		case []any:
			for _, e := range y {
				walk(e)
			}
		}
	}
	walk(v)
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

const goodComment = "基础扎实，沟通顺畅，建议进入下一轮。"

func publicHeaders(t *testing.T, r *testutil.Resp) {
	t.Helper()
	for k, v := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex"} {
		if got := r.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q (%d)", k, got, v, r.Status)
		}
	}
}

// What the interviewer sees is the candidate's background and nothing that identifies or contacts the person.
func TestFeedbackViewShowsTheBackgroundOnly(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "A 项目组")
	job := env.Job(t, "后端工程师", team)
	cid := candidateIn(t, env, "张三", "面试中", job)
	env.Exec(t, `UPDATE candidates SET phone = '13800001111', email = 'secret.mail@example.com', expected_salary = '99k', age = 31,
		base_city = '上海', years_of_experience = 6, resume_text = 'RESUMETEXTSECRET',
		education = '{"highest_degree":"本科","history":[{"school":"某大学","degree":"本科"}]}',
		work_experience = '[{"company":"某公司","title":"工程师","period":"2019-2024","duties":"后端"}]',
		project_experience = '[{"name":"某项目","description":"描述"}]',
		ai_mandatory_check = '{"RISKSECRET":true}',
		ai_parsed_info = '{"total_score":88,"dimensions":{"技术":90},"core_advantages":["Go"],"interview_suggestions":"追问并发",
			"risk_warnings":["RISKSECRET"],"phone":"13800001111","email":"secret.mail@example.com","name":"张三"}',
		interview_question_bank = '[{"question":"讲讲 goroutine","source":"笔试","answer":"ANSWERSECRET","id":7},{"question":"  ","source":"x"}]'
		WHERE id = $1`, cid)
	_, tok := feedbackLink(t, env, cid)

	r := publicGet(t, env, tok)
	want(t, r, 200)
	publicHeaders(t, r)
	for _, secret := range []string{"13800001111", "secret.mail", "99k", "RESUMETEXTSECRET", "RISKSECRET", "ANSWERSECRET", "risk_warnings"} {
		if containsAny(r.Body, secret) {
			t.Errorf("the feedback page shows %q", secret)
		}
	}
	keys := jsonKeys(t, r.Body)
	for _, k := range keys {
		switch k {
		case "id", "candidate_id", "interview_id", "phone", "email", "expected_salary", "age", "resume_text", "created_by_user_id", "token", "district_code":
			t.Errorf("the feedback page carries the key %q", k)
		}
	}
	m := r.Map(t)
	top := make([]string, 0, len(m))
	for k := range m {
		top = append(top, k)
	}
	sort.Strings(top)
	wantTop := []string{"ai_evaluation", "already_submitted", "appointment_time", "base_city", "candidate_name", "district_name", "education", "expired",
		"interview_questions", "job_title", "project_team_name", "project_experience", "round_number", "submitted_at", "work_experience", "years_of_experience"}
	sort.Strings(wantTop)
	if !sameStrings(top, wantTop) {
		t.Errorf("the keys of the page:\n got %v\nwant %v", top, wantTop)
	}
	for k, v := range map[string]any{"candidate_name": "张三", "job_title": "后端工程师", "project_team_name": "A 项目组", "round_number": float64(1),
		"base_city": "上海", "years_of_experience": float64(6), "already_submitted": false, "submitted_at": nil, "expired": false} {
		if m[k] != v {
			t.Errorf("%s = %#v, want %#v", k, m[k], v)
		}
	}
	sameInstant(t, m["appointment_time"], apptUTC)
	ev := m["ai_evaluation"].(map[string]any)
	if len(ev) != 4 || ev["total_score"] != float64(88) || ev["interview_suggestions"] != "追问并发" || ev["core_advantages"].([]any)[0] != "Go" ||
		ev["dimensions"].(map[string]any)["技术"] != float64(90) {
		t.Errorf("ai_evaluation: %v", ev)
	}
	qs := m["interview_questions"].([]any)
	if len(qs) != 1 || len(qs[0].(map[string]any)) != 2 || qs[0].(map[string]any)["question"] != "讲讲 goroutine" || qs[0].(map[string]any)["source"] != "笔试" {
		t.Errorf("interview_questions are question and source only, blanks left out: %v", qs)
	}
	if m["education"].(map[string]any)["highest_degree"] != "本科" || len(m["work_experience"].([]any)) != 1 || len(m["project_experience"].([]any)) != 1 {
		t.Errorf("the background: %v", m)
	}

	// no evaluation: null, whether the column is empty or holds something without the conclusion keys
	for _, parsed := range []string{`{}`, `{"risk_warnings":["x"]}`, `[]`, `null`} {
		env.Exec(t, `UPDATE candidates SET ai_parsed_info = $2::jsonb WHERE id = $1`, cid, parsed)
		got := publicGet(t, env, tok).Map(t)
		if got["ai_evaluation"] != nil {
			t.Errorf("ai_parsed_info %s: ai_evaluation = %v, want null", parsed, got["ai_evaluation"])
		}
	}
	// a partial evaluation fills the rest with empty values
	env.Exec(t, `UPDATE candidates SET ai_parsed_info = '{"total_score":70}' WHERE id = $1`, cid)
	ev = publicGet(t, env, tok).Map(t)["ai_evaluation"].(map[string]any)
	if ev["total_score"] != float64(70) || len(ev["dimensions"].(map[string]any)) != 0 || len(ev["core_advantages"].([]any)) != 0 || ev["interview_suggestions"] != "" {
		t.Errorf("partial evaluation: %v", ev)
	}
	// the vacancy is the interview's own, else the candidate's current one
	env.Exec(t, `UPDATE interviews SET job_id = NULL WHERE candidate_id = $1`, cid)
	if got := publicGet(t, env, tok).Map(t)["job_title"]; got != "后端工程师" {
		t.Errorf("without a snapshot the candidate's vacancy is shown: %v", got)
	}
	env.Exec(t, `UPDATE candidates SET job_id = NULL WHERE id = $1`, cid)
	if got := publicGet(t, env, tok).Map(t); got["job_title"] != nil || got["project_team_name"] != nil {
		t.Errorf("no vacancy at all: %v", got)
	}
}

// The Base地 of the page is the dictionary's name when the candidate has a code, and the city that was typed when
// there is none: the code itself stays on the server (the page shows no id of anything).
func TestFeedbackViewWordsTheBaseCity(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "City", "面试中", 0)
	env.Exec(t, `UPDATE candidates SET district_code = '330100', base_city = NULL WHERE id = $1`, cid)
	_, tok := feedbackLink(t, env, cid)

	r := publicGet(t, env, tok)
	want(t, r, 200)
	if m := r.Map(t); m["district_name"] != "浙江 / 杭州" || m["base_city"] != "" {
		t.Errorf("a coded candidate: district_name = %v, base_city = %v", m["district_name"], m["base_city"])
	}
	// a province has no city under it to name
	env.Exec(t, `UPDATE candidates SET district_code = '810000' WHERE id = $1`, cid)
	if got := publicGet(t, env, tok).Map(t)["district_name"]; got != "香港" {
		t.Errorf("a province is named alone, got %v", got)
	}
	// the city that was typed is kept when there is no code
	env.Exec(t, `UPDATE candidates SET district_code = NULL, base_city = '伦敦' WHERE id = $1`, cid)
	if m := publicGet(t, env, tok).Map(t); m["base_city"] != "伦敦" || m["district_name"] != "" {
		t.Errorf("a typed city: %v", m)
	}
}

func TestFeedbackLinkStates(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "States", "面试中", 0)
	iid, tok := feedbackLink(t, env, cid)

	// nothing the caller can tell apart: unknown, malformed, an old-style token, injection attempts
	var bodies []string
	for _, bad := range []string{
		strings.Repeat("a", 43), strings.Repeat("a", 42), strings.Repeat("a", 44), "x", tok[:42], tok + "a",
		"' OR '1'='1", strings.Repeat("0123456789abcdef", 2), "..%2f..%2fetc", tok[:42] + "=", tok[:42] + "+",
	} {
		for _, r := range []*testutil.Resp{publicGet(t, env, bad), publicPost(t, env, bad, map[string]any{"technical_feedback": goodComment})} {
			wantErr(t, r, 404, "RECRUIT_FEEDBACK_LINK_INVALID")
			publicHeaders(t, r)
			bodies = append(bodies, string(r.Body))
		}
	}
	for _, b := range bodies {
		if b != bodies[0] {
			t.Fatalf("a bad link is always the same answer: %s vs %s", bodies[0], b)
		}
	}
	// the answer holds no hint about the link or the system
	noLeak(t, &testutil.Resp{Body: []byte(bodies[0])}, "SQLSTATE", "pgx", "interview", "candidate")

	// open: visible without any login, and a logged-in user without permissions is no different
	want(t, publicGet(t, env, tok), 200)
	want(t, env.Do(t, noPerm, "GET", fbPath(tok), nil), 200)

	// expired: 410, for the page and for a submission
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
	for _, r := range []*testutil.Resp{publicGet(t, env, tok), publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment})} {
		wantErr(t, r, 410, "RECRUIT_FEEDBACK_LINK_EXPIRED")
		publicHeaders(t, r)
	}
	if istr(t, env, iid, "feedback_submitted_at") != "" {
		t.Error("an expired link stored feedback")
	}
	// HR makes a new one: the old token is gone for good
	renewed := env.Do(t, recA, "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), nil).Map(t)["token"].(string)
	wantErr(t, publicGet(t, env, tok), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	want(t, publicGet(t, env, renewed), 200)

	// rotate while the link is valid: the old one stops working at once
	rotated := env.Do(t, recA, "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), map[string]any{"rotate": true}).Map(t)["token"].(string)
	wantErr(t, publicGet(t, env, renewed), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	wantErr(t, publicPost(t, env, renewed, map[string]any{"technical_feedback": goodComment}), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	want(t, publicGet(t, env, rotated), 200)

	// a candidate in the recycle bin: the link is as good as unknown, and works again when the candidate is restored
	want(t, env.Do(t, recA, "DELETE", cpath(cid, ""), nil), 204)
	wantErr(t, publicGet(t, env, rotated), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	wantErr(t, publicPost(t, env, rotated, map[string]any{"technical_feedback": goodComment}), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	if istr(t, env, iid, "feedback_submitted_at") != "" {
		t.Error("a trashed candidate's link stored feedback")
	}
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
	wantErr(t, publicGet(t, env, rotated), 404, "RECRUIT_FEEDBACK_LINK_INVALID") // still 404, not 410: trashed wins
	want(t, env.Do(t, recA, "POST", cpath(cid, "/restore"), nil), 200)
	wantErr(t, publicGet(t, env, rotated), 410, "RECRUIT_FEEDBACK_LINK_EXPIRED")

	// the token is what authorises: the candidate belongs to another recruiter and the link still works
	other := env.Candidate(t, "OfB", 0, "t-rec-b")
	oi := idOf(addInterview(t, env, testutil.Admin, other, nil))
	otok := env.Do(t, testutil.Admin, "POST", ipath(other, "/"+itoa(oi)+"/feedback-token"), nil).Map(t)["token"].(string)
	want(t, publicGet(t, env, otok), 200)
}

func TestFeedbackSubmit(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Sub", "面试中", 0)
	iid, tok := feedbackLink(t, env, cid)
	env.Exec(t, `UPDATE interviews SET technical_feedback = 'HR 先写的备注' WHERE id = $1`, iid)
	before := events(t, env, cid)

	r := publicPost(t, env, tok, map[string]any{
		"technical_rating": 4, "communication_rating": 3, "learning_rating": 5, "overall_recommendation": "通过",
		"technical_feedback": "  " + goodComment + " \n",
	})
	want(t, r, 200)
	publicHeaders(t, r)
	if m := r.Map(t); m["ok"] != true || m["message"] != "反馈已提交，感谢您的评价！" || len(m) != 2 {
		t.Errorf("answer: %v", m)
	}
	wantText := "【评分】技术 ★★★★☆ | 沟通 ★★★☆☆ | 学习 ★★★★★\n【总体建议】通过\n【详细评语】\n" + goodComment
	if got := istr(t, env, iid, "technical_feedback"); got != wantText {
		t.Errorf("stored text:\n got %q\nwant %q", got, wantText)
	}
	if istr(t, env, iid, "feedback_submitted_at") == "" || istr(t, env, iid, "result") != "待面试" || statusOf(t, env, cid) != "面试中" {
		t.Error("submitting marks the interview answered and changes neither its result nor the candidate's status")
	}
	got := events(t, env, cid)
	if len(got) != len(before)+1 {
		t.Fatalf("timeline: %v", got)
	}
	if last := got[len(got)-1]; last != [5]string{"面试官反馈已提交", "第 1 轮 · 王成龙 · 已通过反馈链接提交评价（建议：通过）", "", "", ""} {
		t.Errorf("the event (no operator): %v", last)
	}
	if env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1 AND operator_user_id IS NULL AND event_type = '面试官反馈已提交'`, cid) != 1 {
		t.Error("the operator of the event is NULL")
	}

	// the second answer is refused and changes nothing
	wantErr(t, publicPost(t, env, tok, map[string]any{"technical_feedback": "第二次提交的内容，不应该覆盖。"}), 409, "RECRUIT_FEEDBACK_ALREADY_SUBMITTED")
	if istr(t, env, iid, "technical_feedback") != wantText || len(events(t, env, cid)) != len(before)+1 {
		t.Error("a second submission changed something")
	}
	// the page of an answered link says only that
	r = publicGet(t, env, tok)
	want(t, r, 200)
	if keys := jsonKeys(t, r.Body); !sameStrings(keys, []string{"already_submitted", "submitted_at"}) || r.Map(t)["already_submitted"] != true || r.Map(t)["submitted_at"] == nil {
		t.Errorf("answered link: %s", r.Body)
	}
	if containsAny(r.Body, "Sub", "candidate_name") {
		t.Error("the answered page names the candidate")
	}
	// an answered link that expired is still an answered one, on the page and for a second submission
	// (the four combinations are in TestFeedbackAnsweredAndExpiredOrder)
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
	wantErr(t, publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment}), 409, "RECRUIT_FEEDBACK_ALREADY_SUBMITTED")

	// HR sees it on the interview, and a new link opens the interview for another answer
	list := decodeList(t, env.Do(t, recA, "GET", ipath(cid, ""), nil))
	if list[0]["feedback_submitted_at"] == nil || list[0]["technical_feedback"] != wantText {
		t.Errorf("the interview in the list: %v", list[0])
	}
	fresh := env.Do(t, recA, "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), nil).Map(t)["token"].(string)
	if fresh == tok || istr(t, env, iid, "feedback_submitted_at") != "" {
		t.Error("an answered link is replaced by a new one and the interview is open again")
	}
	want(t, publicPost(t, env, fresh, map[string]any{"technical_feedback": "只有评语，没有评分和总体建议。"}), 200)
	if got := istr(t, env, iid, "technical_feedback"); got != "【详细评语】\n只有评语，没有评分和总体建议。" {
		t.Errorf("a comment alone: %q", got)
	}
	last := events(t, env, cid)
	if c := last[len(last)-1][1]; c != "第 1 轮 · 王成龙 · 已通过反馈链接提交评价" {
		t.Errorf("no recommendation, no suggestion in the event: %q", c)
	}
}

func TestFeedbackSubmitValidation(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Val", "面试中", 0)
	iid, tok := feedbackLink(t, env, cid)
	before := len(events(t, env, cid))
	body := func(extra map[string]any) map[string]any {
		b := map[string]any{"technical_feedback": goodComment}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	post := func(b any) *testutil.Resp { return publicPost(t, env, tok, b) }
	field := func(f string) map[string]any { return map[string]any{"field": f} }

	wantErr(t, post(map[string]any{}), 400, "RECRUIT_FEEDBACK_TOO_SHORT")
	wantErr(t, post(body(map[string]any{"technical_feedback": strings.Repeat("字", 9)})), 400, "RECRUIT_FEEDBACK_TOO_SHORT")
	wantErr(t, post(body(map[string]any{"technical_feedback": "  " + strings.Repeat("字", 9) + "      "})), 400, "RECRUIT_FEEDBACK_TOO_SHORT")
	wantErr(t, post(body(map[string]any{"technical_feedback": strings.Repeat(" ", 20)})), 400, "RECRUIT_FEEDBACK_TOO_SHORT")
	wantCoded(t, post(body(map[string]any{"technical_feedback": strings.Repeat("字", 4001)})), 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "technical_feedback", "max": float64(4000)})
	for _, f := range []string{"technical_rating", "communication_rating", "learning_rating"} {
		for _, bad := range []int{0, 6, -1, 100} {
			wantCoded(t, post(body(map[string]any{f: bad})), 400, "RECRUIT_FIELD_INVALID", field(f))
		}
		wantCoded(t, post(body(map[string]any{f: "5"})), 400, "REQUEST_FIELD_INVALID", field(f))
		wantCoded(t, post(body(map[string]any{f: 3.5})), 400, "REQUEST_FIELD_INVALID", field(f))
	}
	for _, rec := range []string{"保留", "pass", "通过 ", "不通过"} {
		wantCoded(t, post(body(map[string]any{"overall_recommendation": rec})), 400, "RECRUIT_FIELD_INVALID", field("overall_recommendation"))
	}
	wantErr(t, post("{nope"), 400, "REQUEST_BODY_INVALID")
	wantErr(t, post(""), 400, "REQUEST_BODY_INVALID")
	big := body(map[string]any{"technical_feedback": strings.Repeat("a", 40<<10)})
	if r := post(big); r.Status != 400 {
		t.Errorf("a body over 32 KB is refused: %s", r)
	}
	if istr(t, env, iid, "feedback_submitted_at") != "" || istr(t, env, iid, "technical_feedback") != "" || len(events(t, env, cid)) != before {
		t.Error("a refused submission changed something")
	}

	// the boundaries that are accepted: 10 characters, 4000, every rating 1 and 5, each recommendation
	for i, b := range []map[string]any{
		body(map[string]any{"technical_feedback": strings.Repeat("字", 10)}),
		body(map[string]any{"technical_feedback": strings.Repeat("字", 4000), "technical_rating": 1, "communication_rating": 5, "learning_rating": 1}),
		body(map[string]any{"overall_recommendation": "未通过"}),
		body(map[string]any{"overall_recommendation": "待定", "technical_rating": nil}),
		body(map[string]any{"overall_recommendation": ""}),
	} {
		_, token := feedbackLink(t, env, cid)
		if r := publicPost(t, env, token, b); r.Status != 200 {
			t.Errorf("case %d should be accepted: %s", i, r)
		}
	}

	// the order of the checks: the link first (404, 410, 409), the input last
	bad := map[string]any{"technical_feedback": "短"}
	wantErr(t, publicPost(t, env, strings.Repeat("b", 43), bad), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
	wantErr(t, post(bad), 410, "RECRUIT_FEEDBACK_LINK_EXPIRED")
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() + interval '1 day', feedback_submitted_at = now() WHERE id = $1`, iid)
	wantErr(t, post(bad), 409, "RECRUIT_FEEDBACK_ALREADY_SUBMITTED")
}

// Two interviewers (or one double click) answering at the same moment: exactly one answer is stored. The test holds
// the interview row locked until every request has passed the early checks and is waiting to write, so that all of
// them really race for the one UPDATE (without the guard in its WHERE they would all win, one after the other).
func TestFeedbackSubmitTwiceAtOnce(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Race", "面试中", 0)
	iid, tok := feedbackLink(t, env, cid)
	clearFeedbackLimits(t, env)

	hold, err := env.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback(t.Context())
	if _, err := hold.Exec(t.Context(), `SELECT 1 FROM interviews WHERE id = $1 FOR UPDATE`, iid); err != nil {
		t.Fatal(err)
	}

	const n = 8
	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i] = limitedPost(t, env, tok, map[string]any{"technical_feedback": "并发提交的评语，编号 " + itoa(i) + "，内容足够长。"}).Status
		}(i)
	}
	waiting := func() int {
		return env.QueryInt(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			AND query ILIKE '%UPDATE interviews%'`)
	}
	for deadline := time.Now().Add(10 * time.Second); waiting() < n; {
		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d submissions are waiting for the interview", waiting(), n)
		}
		time.Sleep(10 * time.Millisecond) // polling for a condition, with a deadline
	}
	if err := hold.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	ok, conflict := 0, 0
	winner := -1
	for i, s := range statuses {
		switch s {
		case 200:
			ok++
			winner = i
		case 409:
			conflict++
		}
	}
	if ok != 1 || conflict != n-1 {
		t.Fatalf("one answer wins and the others are refused: %v", statuses)
	}
	if got := istr(t, env, iid, "technical_feedback"); got != "【详细评语】\n并发提交的评语，编号 "+itoa(winner)+"，内容足够长。" {
		t.Errorf("the stored text is the winner's: %q", got)
	}
	if c := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1 AND event_type = '面试官反馈已提交'`, cid); c != 1 {
		t.Errorf("one event, got %d", c)
	}
}

func TestFeedbackRateLimits(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Rate", "面试中", 0)
	_, tok := feedbackLink(t, env, cid)

	// the page: 20 a minute
	for i := 1; i <= 20; i++ {
		if r := limitedGet(t, env, tok); r.Status != 200 {
			t.Fatalf("view %d: %s", i, r)
		}
	}
	r := limitedGet(t, env, tok)
	wantErr(t, r, 429, "TOO_MANY_REQUESTS")
	publicHeaders(t, r)
	wantErr(t, limitedGet(t, env, strings.Repeat("c", 43)), 429, "TOO_MANY_REQUESTS") // for any token: it counts requests
	// the submissions have a counter of their own: 10 a minute
	for i := 1; i <= 10; i++ {
		if r := limitedPost(t, env, tok, map[string]any{"technical_feedback": "短"}); r.Status != 400 {
			t.Fatalf("submit %d: %s", i, r)
		}
	}
	r = limitedPost(t, env, tok, map[string]any{"technical_feedback": goodComment})
	wantErr(t, r, 429, "TOO_MANY_REQUESTS")
	publicHeaders(t, r)
	if env.QueryInt(t, `SELECT count(*) FROM interviews WHERE feedback_submitted_at IS NOT NULL`) != 0 {
		t.Error("a limited submission was stored")
	}
}

// The public submission is audited (who: nobody, which: the interview), the page read is not, and the token is
// nowhere in the log.
func TestFeedbackAudit(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Audited", "面试中", 0)
	env.Exec(t, `UPDATE candidates SET phone = '13800002222' WHERE id = $1`, cid)
	iid, tok := feedbackLink(t, env, cid)
	want(t, publicGet(t, env, tok), 200)
	want(t, publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment}), 200)
	wantErr(t, publicGet(t, env, strings.Repeat("d", 43)), 404, "RECRUIT_FEEDBACK_LINK_INVALID")

	posts := auditRows(t, env, "route = '/api/interview-feedback/:token' AND method = 'POST'")
	if len(posts) != 1 {
		t.Fatalf("one audit row for the submission, got %d", len(posts))
	}
	p := posts[0]
	if p.Category != "write" || p.Action != "submit_feedback" || p.Outcome != "success" || p.UserID != nil || p.ResourceID != nil ||
		!strings.HasSuffix(p.Path, "/interview-feedback/[redacted]") || p.Details["interview_id"] != float64(iid) {
		t.Errorf("the submission's audit row: %+v", p)
	}
	for _, r := range auditRows(t, env, "") {
		if containsAny([]byte(r.Text), tok, "13800002222", "Audited") {
			t.Errorf("the audit log holds the token or the candidate's data: %s %s", r.Route, r.Text)
		}
	}
	reads := auditRows(t, env, "route = '/api/interview-feedback/:token' AND method = 'GET'")
	if len(reads) != 1 || reads[0].Outcome != "failure" || reads[0].UserID != nil || !strings.HasSuffix(reads[0].Path, "/interview-feedback/[redacted]") {
		t.Errorf("a successful read of the page is not audited, a failed one is: %+v", reads)
	}
}

// An answered link says so, also after it expired (the page used to say "expired").
func TestFeedbackAnsweredLinkStaysAnsweredAfterExpiry(t *testing.T) {
	env := testutil.New(t)
	cid := candidateIn(t, env, "Answered", "面试中", 0)
	iid, tok := feedbackLink(t, env, cid)
	want(t, publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment}), 200)
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
	r := publicGet(t, env, tok)
	want(t, r, 200)
	if keys := jsonKeys(t, r.Body); !sameStrings(keys, []string{"already_submitted", "submitted_at"}) || r.Map(t)["already_submitted"] != true {
		t.Errorf("an answered, expired link: %s", r.Body)
	}
	if containsAny(r.Body, "Answered", "candidate_name") {
		t.Error("the answered page names the candidate")
	}
	// an unanswered link that expired is still expired
	cid2 := candidateIn(t, env, "Unanswered", "面试中", 0)
	iid2, tok2 := feedbackLink(t, env, cid2)
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid2)
	wantErr(t, publicGet(t, env, tok2), 410, "RECRUIT_FEEDBACK_LINK_EXPIRED")
}

// Answered wins over expired, for the page and for a submission alike: answered or not x expired or not.
func TestFeedbackAnsweredAndExpiredOrder(t *testing.T) {
	env := testutil.New(t)
	for _, c := range []struct {
		name              string
		answered, expired bool
		getStatus         int
		getCode           string // "" for a 200
		postStatus        int
		postCode          string
	}{
		{"live, unanswered", false, false, 200, "", 200, ""},
		{"live, answered", true, false, 200, "", 409, "RECRUIT_FEEDBACK_ALREADY_SUBMITTED"},
		{"expired, unanswered", false, true, 410, "RECRUIT_FEEDBACK_LINK_EXPIRED", 410, "RECRUIT_FEEDBACK_LINK_EXPIRED"},
		{"expired, answered", true, true, 200, "", 409, "RECRUIT_FEEDBACK_ALREADY_SUBMITTED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cid := candidateIn(t, env, "Order "+c.name, "面试中", 0)
			iid, tok := feedbackLink(t, env, cid)
			if c.answered {
				want(t, publicPost(t, env, tok, map[string]any{"technical_feedback": goodComment}), 200)
			}
			if c.expired {
				env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
			}
			got := publicGet(t, env, tok)
			if c.getCode == "" {
				want(t, got, 200)
				if c.answered != (got.Map(t)["already_submitted"] == true) {
					t.Errorf("GET answered=%v: %s", c.answered, got.Body)
				}
			} else {
				wantErr(t, got, c.getStatus, c.getCode)
			}
			before := istr(t, env, iid, "technical_feedback")
			post := publicPost(t, env, tok, map[string]any{"technical_feedback": "第二份评语，内容足够长，不应被保存。"})
			if c.postCode == "" {
				want(t, post, 200)
			} else {
				wantErr(t, post, c.postStatus, c.postCode)
				if istr(t, env, iid, "technical_feedback") != before {
					t.Error("a refused submission changed the text")
				}
			}
		})
	}
	// a replaced token is unknown whatever the state of the interview
	cid := candidateIn(t, env, "Order old", "面试中", 0)
	iid, old := feedbackLink(t, env, cid)
	want(t, publicPost(t, env, old, map[string]any{"technical_feedback": goodComment}), 200)
	env.Exec(t, `UPDATE interviews SET feedback_token_expiry = now() - interval '1 second' WHERE id = $1`, iid)
	want(t, env.Do(t, recA, "POST", ipath(cid, "/"+itoa(iid)+"/feedback-token"), nil), 200)
	wantErr(t, publicGet(t, env, old), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
	wantErr(t, publicPost(t, env, old, map[string]any{"technical_feedback": goodComment}), 404, "RECRUIT_FEEDBACK_LINK_INVALID")
}
