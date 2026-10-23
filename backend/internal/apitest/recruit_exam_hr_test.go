//go:build integration

package apitest

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestExamListShowsWhatHRNeedsAndNoLink(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	d := seedDraftExam(t, env, cid, 0)
	s, token := seedSentExam(t, env, cid, 600)

	r := env.Do(t, recA, "GET", epath(cid, ""), nil)
	want(t, r, 200)
	var list []map[string]any
	r.Decode(t, &list)
	if len(list) != 2 || int(list[0]["id"].(float64)) != s || int(list[1]["id"].(float64)) != d {
		t.Fatalf("newest first: %v", list)
	}
	if list[0]["display_state"] != "sent" || list[1]["display_state"] != "draft" || list[0]["has_link"] != true || list[1]["has_link"] != false {
		t.Errorf("states: %v %v", list[0]["display_state"], list[1]["display_state"])
	}
	if list[0]["time_limit_seconds"].(float64) != 600 || list[0]["job_title"] != "后端工程师" {
		t.Errorf("view %v", list[0])
	}
	// HR sees the reference answers and the points; the token and its hash are nowhere
	body := string(r.Body)
	for _, want := range []string{"SECRET-STEM-1", "SECRET-POINT-A", `"answer":"A"`} {
		if !strings.Contains(body, want) {
			t.Errorf("HR should see %q", want)
		}
	}
	if strings.Contains(body, token) || strings.Contains(body, hex.EncodeToString(sha256Of(token))) {
		t.Error("the token or its hash is in the list")
	}
	for _, k := range jsonKeys(t, r.Body) {
		if strings.Contains(k, "token_hash") || k == "access_token" || k == "token" {
			t.Errorf("the list carries the key %q", k)
		}
	}
	// the derived states
	env.Exec(t, `UPDATE written_exams SET token_expiry = now() - interval '1 hour' WHERE id = $1`, s)
	r = env.Do(t, recA, "GET", epath(cid, ""), nil)
	r.Decode(t, &list)
	if list[0]["display_state"] != "expired" {
		t.Errorf("a link that ran out before the start: %v", list[0]["display_state"])
	}
	env.Exec(t, `UPDATE written_exams SET token_expiry = now() + interval '1 day', started_at = now(), deadline_at = now() + interval '5 minutes' WHERE id = $1`, s)
	r = env.Do(t, recA, "GET", epath(cid, ""), nil)
	r.Decode(t, &list)
	if list[0]["display_state"] != "in_progress" {
		t.Errorf("a started exam: %v", list[0]["display_state"])
	}
}

func sha256Of(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

func TestExamSendGivesANewLinkEveryTimeAndStoresOnlyItsHash(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := seedDraftExam(t, env, cid, 0)

	r := env.Do(t, recA, "POST", epath(cid, "/"+itoa(eid)+"/send"), nil)
	want(t, r, 200)
	m := r.Map(t)
	token := tokenOfLink(t, m["link"].(string))
	if len(token) != 43 {
		t.Fatalf("token %q", token)
	}
	if len(m) != 2 || m["expiry"] == nil {
		t.Errorf("the answer is the link and its expiry: %v", m)
	}
	// the database holds the SHA-256 and nothing else of it
	if got := examStr(t, env, eid, "encode(access_token_hash, 'hex')"); got != hex.EncodeToString(sha256Of(token)) {
		t.Errorf("stored hash %s", got)
	}
	var row string
	if err := env.Pool.QueryRow(t.Context(), `SELECT to_jsonb(w)::text FROM written_exams w WHERE id = $1`, eid).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, token) {
		t.Fatal("the plaintext token is in the row")
	}
	if examStr(t, env, eid, "status") != "sent" || examStr(t, env, eid, "sent_at") == "" {
		t.Error("the exam is sent")
	}
	days := env.QueryInt(t, `SELECT round(extract(epoch FROM token_expiry - now()) / 86400)::int FROM written_exams WHERE id = $1`, eid)
	if days != 7 {
		t.Errorf("a link lasts 7 days by default, got %d", days)
	}
	ev := events(t, env, cid)
	if len(ev) != 1 || ev[0][0] != "笔试链接已发送" || ev[0][1] != "笔试链接已生成（中级，4 题）" || ev[0][4] != "t-rec-a" {
		t.Errorf("timeline %v", ev)
	}
	// the first link works
	want(t, examPub(t, env, "GET", token, "", nil), 200)

	// sending again: a new link, the old one is dead
	token2 := sendExam(t, env, cid, eid)
	if token2 == token {
		t.Fatal("a new link every time")
	}
	wantErr(t, examPub(t, env, "GET", token, "", nil), 404, "RECRUIT_EXAM_LINK_INVALID")
	want(t, examPub(t, env, "GET", token2, "", nil), 200)
	if len(events(t, env, cid)) != 2 {
		t.Error("every new link is written to the timeline")
	}
}

func TestExamLinkLifetimeIsASetting(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := seedDraftExam(t, env, cid, 0)
	want(t, putSetting(env, t, full, "exam_token_ttl_days", "14"), 200)
	sendExam(t, env, cid, eid)
	if days := env.QueryInt(t, `SELECT round(extract(epoch FROM token_expiry - now()) / 86400)::int FROM written_exams WHERE id = $1`, eid); days != 14 {
		t.Errorf("14 days, got %d", days)
	}
}

func TestExamSendRules(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)

	// submitted and graded exams cannot be sent
	eid, token := seedStartedExam(t, env, cid, 0)
	want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{}}), 200)
	wantErr(t, env.Do(t, recA, "POST", epath(cid, "/"+itoa(eid)+"/send"), nil), 409, "RECRUIT_EXAM_SEND_SUBMITTED")
	env.Exec(t, `UPDATE written_exams SET status = 'graded', graded_at = now(), total_score = 50, ai_recommendation = '谨慎', grader = 'llm' WHERE id = $1`, eid)
	wantErr(t, env.Do(t, recA, "POST", epath(cid, "/"+itoa(eid)+"/send"), nil), 409, "RECRUIT_EXAM_SEND_SUBMITTED")

	// an exam being answered: a new link only with force, the clock does not restart
	cid2 := examCandidate(t, env, 0)
	e2, t2 := seedStartedExam(t, env, cid2, 1800)
	started, deadline := examStr(t, env, e2, "started_at"), examStr(t, env, e2, "deadline_at")
	wantErr(t, env.Do(t, recA, "POST", epath(cid2, "/"+itoa(e2)+"/send"), nil), 409, "RECRUIT_EXAM_IN_PROGRESS")
	want(t, examPub(t, env, "GET", t2, "", nil), 200) // the candidate's link still works
	r := env.Do(t, recA, "POST", epath(cid2, "/"+itoa(e2)+"/send"), map[string]any{"force": true})
	want(t, r, 200)
	t3 := tokenOfLink(t, r.Map(t)["link"].(string))
	wantErr(t, examPub(t, env, "GET", t2, "", nil), 404, "RECRUIT_EXAM_LINK_INVALID")
	v := examPub(t, env, "GET", t3, "", nil)
	want(t, v, 200)
	if v.Map(t)["state"] != "in_progress" {
		t.Errorf("the new link continues the exam: %v", v.Map(t))
	}
	if examStr(t, env, e2, "started_at") != started || examStr(t, env, e2, "deadline_at") != deadline {
		t.Error("the clock does not restart")
	}

	// without a limit the deadline follows the new link's expiry
	cid3 := examCandidate(t, env, 0)
	e3, _ := seedStartedExam(t, env, cid3, 0)
	env.Exec(t, `UPDATE written_exams SET token_expiry = now() + interval '1 hour', deadline_at = now() + interval '1 hour' WHERE id = $1`, e3)
	want(t, env.Do(t, recA, "POST", epath(cid3, "/"+itoa(e3)+"/send"), map[string]any{"force": true}), 200)
	if examStr(t, env, e3, "deadline_at") != examStr(t, env, e3, "token_expiry") {
		t.Error("an exam without a limit has the link's expiry as its deadline")
	}
}

func TestExamSendClosesAnExamWhoseTimeRanOut(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, _ := seedStartedExam(t, env, cid, 600)
	env.Exec(t, `UPDATE written_exams SET deadline_at = now() - interval '5 minutes' WHERE id = $1`, eid)
	wantErr(t, env.Do(t, recA, "POST", epath(cid, "/"+itoa(eid)+"/send"), map[string]any{"force": true}), 409, "RECRUIT_EXAM_SEND_SUBMITTED")
	if examStr(t, env, eid, "status") != "submitted" || examStr(t, env, eid, "submit_kind") != "server_timeout" {
		t.Error("an exam that is overdue is handed in, not re-sent")
	}
}

func TestExamDelete(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	other := examCandidate(t, env, 0)
	eid, token := seedSentExam(t, env, cid, 0)
	foreign := seedDraftExam(t, env, other, 0)

	wantErr(t, env.Do(t, recA, "DELETE", epath(cid, "/"+itoa(foreign)), nil), 404, "RECRUIT_EXAM_NOT_FOUND")
	if examCount(t, env) != 2 {
		t.Fatal("an exam of another candidate is not deleted through this one")
	}
	want(t, env.Do(t, recA, "DELETE", epath(cid, "/"+itoa(eid)), nil), 200)
	if examCount(t, env) != 1 {
		t.Error("the row is gone")
	}
	wantErr(t, examPub(t, env, "GET", token, "", nil), 404, "RECRUIT_EXAM_LINK_INVALID")
	wantErr(t, env.Do(t, recA, "DELETE", epath(cid, "/"+itoa(eid)), nil), 404, "RECRUIT_EXAM_NOT_FOUND")
}

func TestExamRoutesFollowTheCandidate(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid := seedDraftExam(t, env, cid, 0)
	sub := epath(cid, "/"+itoa(eid))
	reqs := []struct {
		method, path string
		body         any
		write        bool
	}{
		{"GET", epath(cid, ""), nil, false},
		{"POST", epath(cid, "/generate"), nil, true},
		{"POST", sub + "/send", nil, true},
		{"POST", sub + "/grade", nil, true},
		{"PUT", sub + "/review", map[string]any{"questions": map[string]any{}}, true},
		{"DELETE", sub, nil, true},
		{"POST", cpath(cid, "/interview-questions"), map[string]any{"question": "x"}, true},
		{"DELETE", cpath(cid, "/interview-questions/0"), map[string]any{"question": "x"}, true},
	}
	for _, q := range reqs {
		label := q.method + " " + q.path
		wantStatus := func(who testutil.Identity, status int) {
			t.Helper()
			if r := env.Do(t, who, q.method, q.path, q.body); r.Status != status {
				t.Errorf("%s as %v: want %d, got %s", label, who, status, r)
			}
		}
		wantStatus(testutil.Anonymous, 401)
		wantStatus(noPerm, 403)
		if q.write {
			wantStatus(recView, 403) // recruit:view only
		}
		// another recruiter does not see this one's candidate, so there is nothing: 404, whatever the route
		wantStatus(recB, 404)
	}
	if examCount(t, env) != 1 {
		t.Errorf("nothing of the refused requests happened: %d exams", examCount(t, env))
	}
	// a viewer reads
	want(t, env.Do(t, recView, "GET", epath(cid, ""), nil), 200)
	// a candidate in the recycle bin has no exams for anybody
	want(t, env.Do(t, recA, "DELETE", cpath(cid, ""), nil), 204)
	for _, q := range reqs {
		if r := env.Do(t, recA, q.method, q.path, q.body); r.Status != 404 {
			t.Errorf("%s %s for a candidate in the bin: want 404, got %s", q.method, q.path, r)
		}
	}
	// an exam that is not there
	cid2 := examCandidate(t, env, 0)
	for _, p := range []string{"/999999/send", "/999999/grade", "/999999/review"} {
		method := "POST"
		if strings.HasSuffix(p, "review") {
			method = "PUT"
		}
		wantErr(t, env.Do(t, recA, method, epath(cid2, p), map[string]any{"questions": map[string]any{}}), 404, "RECRUIT_EXAM_NOT_FOUND")
	}
	// an exam of another candidate through this candidate's path
	foreign := seedDraftExam(t, env, cid2, 0)
	cid3 := examCandidate(t, env, 0)
	wantErr(t, env.Do(t, recA, "POST", epath(cid3, "/"+itoa(foreign)+"/send"), nil), 404, "RECRUIT_EXAM_NOT_FOUND")
	if examStr(t, env, foreign, "status") != "draft" {
		t.Error("untouched")
	}
}

func TestExamDepartmentScopeIsFollowed(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	seedDraftExam(t, env, cid, 0)
	// a recruiter whose scope is a department sees the candidates of that department's people only; this one has none
	r := env.Do(t, recDept, "GET", epath(cid, ""), nil)
	wantErr(t, r, 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	want(t, env.Do(t, full, "GET", epath(cid, ""), nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", epath(cid, ""), nil), 200)
}

// ---------------------------------------------------------------- the interview questions

func TestInterviewQuestionsAddAndRemove(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	env.Exec(t, `UPDATE candidates SET interview_question_bank = '[{"question":"已有的题","source":"笔试","id":7,"answer":"EXTRA"}]' WHERE id = $1`, cid)

	r := env.Do(t, recA, "POST", cpath(cid, "/interview-questions"), map[string]any{"question": "  讲讲 goroutine 调度  ", "source": "笔试追问"})
	want(t, r, 200)
	list := r.Map(t)["interview_question_bank"].([]any)
	if len(list) != 2 || list[1].(map[string]any)["question"] != "讲讲 goroutine 调度" || list[1].(map[string]any)["source"] != "笔试追问" {
		t.Fatalf("list %v", list)
	}
	// the same question again: added once
	r = env.Do(t, recA, "POST", cpath(cid, "/interview-questions"), map[string]any{"question": "讲讲 goroutine 调度", "source": "别处"})
	want(t, r, 200)
	if got := r.Map(t)["interview_question_bank"].([]any); len(got) != 2 {
		t.Errorf("duplicates are not added: %v", got)
	}
	// the interviewer's feedback page shows it (M3), without the extra fields of the first entry
	_, tok := feedbackLink(t, env, cid)
	page := publicGet(t, env, tok)
	want(t, page, 200)
	if !strings.Contains(string(page.Body), "讲讲 goroutine 调度") || strings.Contains(string(page.Body), "EXTRA") {
		t.Errorf("the feedback page: %s", page.Body)
	}

	// removing: the index and the question must agree
	wantErr(t, env.Do(t, recA, "DELETE", cpath(cid, "/interview-questions/0"), map[string]any{"question": "讲讲 goroutine 调度"}), 409, "RECRUIT_INTERVIEW_QUESTION_CHANGED")
	wantErr(t, env.Do(t, recA, "DELETE", cpath(cid, "/interview-questions/5"), map[string]any{"question": "讲讲 goroutine 调度"}), 409, "RECRUIT_INTERVIEW_QUESTION_CHANGED")
	r = env.Do(t, recA, "DELETE", cpath(cid, "/interview-questions/1"), map[string]any{"question": "讲讲 goroutine 调度"})
	want(t, r, 200)
	got := r.Map(t)["interview_question_bank"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["question"] != "已有的题" || got[0].(map[string]any)["answer"] != "EXTRA" {
		t.Errorf("the other entry stays as it was, extra fields included: %v", got)
	}
	// the stored list is the answer
	if s := cstr(t, env, cid, "interview_question_bank"); !strings.Contains(s, "EXTRA") || strings.Contains(s, "goroutine") {
		t.Errorf("stored %s", s)
	}
}

func TestInterviewQuestionsValidation(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	add := func(body any) *testutil.Resp {
		return env.Do(t, recA, "POST", cpath(cid, "/interview-questions"), body)
	}
	for name, body := range map[string]map[string]any{"empty": {"question": ""}, "blank": {"question": "   "}} {
		r := add(body)
		wantErr(t, r, 400, "RECRUIT_FIELD_INVALID")
		if errDetails(t, r)["field"] != "question" {
			t.Errorf("%s: %v", name, errDetails(t, r))
		}
	}
	r := add(map[string]any{"question": strings.Repeat("问", 2001)})
	wantErr(t, r, 400, "RECRUIT_FIELD_TOO_LONG")
	if errDetails(t, r)["max"] != float64(2000) {
		t.Errorf("%v", errDetails(t, r))
	}
	wantErr(t, add(map[string]any{"question": "x", "source": strings.Repeat("s", 65)}), 400, "RECRUIT_FIELD_TOO_LONG")
	wantErr(t, add(map[string]any{"question": "a\x00b"}), 400, "RECRUIT_FIELD_INVALID")
	want(t, add(map[string]any{"question": strings.Repeat("问", 2000), "source": strings.Repeat("s", 64)}), 200)
	wantErr(t, env.Do(t, recA, "DELETE", cpath(cid, "/interview-questions/0"), map[string]any{"question": ""}), 400, "RECRUIT_FIELD_INVALID")
	r = env.Do(t, recA, "DELETE", cpath(cid, "/interview-questions/-1"), map[string]any{"question": "x"})
	if r.Status != 400 {
		t.Errorf("a negative index: %s", r)
	}
	r = env.Do(t, recA, "DELETE", cpath(cid, "/interview-questions/abc"), map[string]any{"question": "x"})
	if r.Status != 400 {
		t.Errorf("an index that is not a number: %s", r)
	}
}
