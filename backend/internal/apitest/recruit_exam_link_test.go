//go:build integration

package apitest

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// keysAnywhere lists every object key anywhere in a JSON value.
func keysAnywhere(t *testing.T, body []byte) map[string]bool {
	t.Helper()
	var env struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	var walk func(any)
	walk = func(x any) {
		switch v := x.(type) {
		case map[string]any:
			for k, e := range v {
				set[k] = true
				walk(e)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(env.Data)
	return set
}

func TestExamLinkViewShowsNoQuestionAndStartsNoClock(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedSentExam(t, env, cid, 1800)

	r := examPub(t, env, "GET", token, "", nil)
	want(t, r, 200)
	publicHeaders(t, r)
	m := r.Map(t)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	wantKeys := []string{"candidate_name", "difficulty", "job_title", "question_count", "server_time", "state", "time_limit_seconds", "total_score"}
	if !sameStrings(keys, wantKeys) {
		t.Errorf("the keys of the page:\n got %v\nwant %v", keys, wantKeys)
	}
	if m["state"] != "ready" || m["candidate_name"] != examName || m["job_title"] != "后端工程师" || m["difficulty"] != "中级" ||
		m["question_count"] != float64(4) || m["total_score"] != float64(100) || m["time_limit_seconds"] != float64(1800) {
		t.Errorf("view %v", m)
	}
	if strings.Contains(string(r.Body), "SECRET") || strings.Contains(string(r.Body), "options") {
		t.Errorf("no question text before the start: %s", r.Body)
	}
	if examStr(t, env, eid, "started_at") != "" || examStr(t, env, eid, "deadline_at") != "" {
		t.Fatal("opening the link must not start the clock (a link preview or a virus scanner does it)")
	}
	// again and again: still nothing
	for i := 0; i < 3; i++ {
		want(t, examPub(t, env, "GET", token, "", nil), 200)
	}
	if examStr(t, env, eid, "started_at") != "" {
		t.Error("still not started")
	}
}

func TestExamLinkThatIsNotOneIsAlwaysTheSame404(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, token := seedSentExam(t, env, cid, 0)
	_, binned := seedSentExam(t, env, examCandidate(t, env, 0), 0)
	want(t, env.Do(t, recA, "DELETE", cpath(env.QueryInt(t, `SELECT candidate_id FROM written_exams WHERE id = (SELECT max(id) FROM written_exams)`), ""), nil), 204)
	unknown, _ := newTokenPair(t)
	var bodies []string
	for _, tok := range map[string]string{
		"unknown":                     unknown,
		"42 characters":               token[:42],
		"44 characters":               token + "a",
		"a plus sign":                 token[:42] + "+",
		"a slash is no segment":       strings.Replace(token, token[10:11], "%2F", 1),
		"the candidate is in the bin": binned,
		"an upper-case copy":          strings.ToUpper(token),
	} {
		r := examPub(t, env, "GET", tok, "", nil)
		wantErr(t, r, 404, "RECRUIT_EXAM_LINK_INVALID")
		publicHeaders(t, r)
		bodies = append(bodies, string(r.Body))
		for _, m := range []struct{ method, suffix string }{{"POST", "/start"}, {"PUT", "/answers"}, {"POST", "/submit"}} {
			wantErr(t, examPub(t, env, m.method, tok, m.suffix, map[string]any{"answers": map[string]any{}, "seq": 1}), 404, "RECRUIT_EXAM_LINK_INVALID")
		}
	}
	for _, b := range bodies {
		if b != bodies[0] {
			t.Errorf("the answer must not tell the cases apart:\n%s\n%s", bodies[0], b)
		}
	}
}

func TestExamLinkExpired(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedSentExam(t, env, cid, 0)
	env.Exec(t, `UPDATE written_exams SET token_expiry = now() - interval '1 second' WHERE id = $1`, eid)
	for _, m := range []struct{ method, suffix string }{{"GET", ""}, {"POST", "/start"}, {"PUT", "/answers"}, {"POST", "/submit"}} {
		r := examPub(t, env, m.method, token, m.suffix, map[string]any{"answers": map[string]any{}, "seq": 1})
		wantErr(t, r, 410, "RECRUIT_EXAM_LINK_EXPIRED")
		publicHeaders(t, r)
	}
	if examStr(t, env, eid, "started_at") != "" {
		t.Error("an expired link starts nothing")
	}
}

func TestExamLinkStartSetsTheServerClockOnce(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedSentExam(t, env, cid, 1800)

	r := examPub(t, env, "POST", token, "/start", map[string]any{})
	want(t, r, 200)
	publicHeaders(t, r)
	first := r.Map(t)
	if examStr(t, env, eid, "started_at") == "" {
		t.Fatal("started_at is set")
	}
	if got := env.QueryInt(t, `SELECT extract(epoch FROM deadline_at - started_at)::int FROM written_exams WHERE id = $1`, eid); got != 1800 {
		t.Errorf("the deadline is the start plus the limit, got %d seconds", got)
	}
	if first["save_seq"] != float64(0) || first["server_time"] == nil || first["deadline_at"] == nil {
		t.Errorf("start answer %v", first)
	}
	qs := first["questions"].([]any)
	if len(qs) != 4 || qs[0].(map[string]any)["question"] != "SECRET-STEM-1" || len(qs[0].(map[string]any)["options"].([]any)) != 4 || qs[3].(map[string]any)["language"] != "python" {
		t.Errorf("the questions: %v", qs)
	}
	// what grades is never sent
	body := string(r.Body)
	keys := keysAnywhere(t, r.Body)
	for _, forbidden := range []string{"answer", "scoring_points", "bank_id"} {
		if keys[forbidden] {
			t.Errorf("the key %q is in the start answer", forbidden)
		}
	}
	for k := range keys {
		if strings.Contains(k, "point") || strings.Contains(k, "reference") || strings.Contains(k, "token") {
			t.Errorf("the key %q is in the start answer", k)
		}
	}
	if strings.Contains(body, "SECRET-POINT") {
		t.Error("a scoring point reached the candidate")
	}
	// again: the same, the clock does not move (the stored instants are put a minute back so that a restart would show)
	env.Exec(t, `UPDATE written_exams SET started_at = now() - interval '1 minute', deadline_at = now() + interval '29 minutes' WHERE id = $1`, eid)
	started, deadline := examStr(t, env, eid, "started_at"), examStr(t, env, eid, "deadline_at")
	second := examPub(t, env, "POST", token, "/start", map[string]any{}).Map(t)
	if examStr(t, env, eid, "started_at") != started || examStr(t, env, eid, "deadline_at") != deadline || second["deadline_at"] == first["deadline_at"] {
		t.Error("start is idempotent: the clock does not restart, the deadline in the answer is the stored one")
	}
	// the page now says in progress, and still no question
	v := examPub(t, env, "GET", token, "", nil)
	if v.Map(t)["state"] != "in_progress" || v.Map(t)["deadline_at"] == nil || strings.Contains(string(v.Body), "SECRET") {
		t.Errorf("view after the start: %s", v.Body)
	}
	// start without a body at all
	want(t, env.Do(t, testutil.Anonymous, "POST", examLinkPath(token, "/start"), nil), 200)
}

func TestExamLinkWithoutALimitEndsWhereTheLinkEnds(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedSentExam(t, env, cid, 0)
	want(t, examPub(t, env, "POST", token, "/start", map[string]any{}), 200)
	if examStr(t, env, eid, "deadline_at") != examStr(t, env, eid, "token_expiry") {
		t.Errorf("no limit: the deadline is the link's expiry (%s vs %s)", examStr(t, env, eid, "deadline_at"), examStr(t, env, eid, "token_expiry"))
	}
}

func TestExamAutosave(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	save := func(seq int, answers map[string]any, extra map[string]any) *testutil.Resp {
		body := map[string]any{"answers": answers, "seq": seq}
		for k, v := range extra {
			body[k] = v
		}
		return examPub(t, env, "PUT", token, "/answers", body)
	}

	r := save(1, answersOf("B", []string{"C", "A"}, "第一版", ""), map[string]any{"switch_count": 2, "paste_count": 1, "fullscreen_exits": 1,
		"integrity": map[string]any{"pastes": []any{map[string]any{"q": 3, "len": 25}}, "switch_seconds": 7}})
	want(t, r, 200)
	m := r.Map(t)
	if m["accepted"] != true || m["saved_at"] == nil || m["deadline_at"] == nil {
		t.Errorf("save answer %v", m)
	}
	if examStr(t, env, eid, "status") != "sent" || examStr(t, env, eid, "save_seq") != "1" {
		t.Error("an autosave is not a submission")
	}
	if got := examStr(t, env, eid, "answers"); !strings.Contains(got, `"第一版"`) || !strings.Contains(got, `["A", "C"]`) {
		t.Errorf("stored answers (a multiple choice as sorted letters): %s", got)
	}
	if examStr(t, env, eid, "switch_count") != "2" || examStr(t, env, eid, "paste_count") != "1" || examStr(t, env, eid, "fullscreen_exits") != "1" {
		t.Error("counters stored")
	}

	// a later save wins
	want(t, save(3, answersOf("A", nil, "第三版", "print(1)"), map[string]any{"switch_count": 5}), 200)
	// a late, older one changes nothing (the network reordered them)
	r = save(2, answersOf("D", nil, "第二版", ""), map[string]any{"switch_count": 9})
	want(t, r, 200)
	if r.Map(t)["accepted"] != false {
		t.Errorf("an older save is not accepted: %v", r.Map(t))
	}
	if got := examStr(t, env, eid, "answers"); !strings.Contains(got, "第三版") || strings.Contains(got, "第二版") || examStr(t, env, eid, "save_seq") != "3" {
		t.Errorf("the older save must change nothing: %s", got)
	}
	// the same number twice is not newer either
	if save(3, answersOf("D", nil, "又一版", ""), nil).Map(t)["accepted"] != false {
		t.Error("the same number is not newer")
	}
	// counters never go down
	want(t, save(4, answersOf("A", nil, "第四版", ""), map[string]any{"switch_count": 1, "paste_count": 0}), 200)
	if examStr(t, env, eid, "switch_count") != "5" || examStr(t, env, eid, "paste_count") != "1" {
		t.Errorf("counters only grow: switches %s pastes %s", examStr(t, env, eid, "switch_count"), examStr(t, env, eid, "paste_count"))
	}
	// what was saved comes back after a refresh (start again)
	v := examPub(t, env, "POST", token, "/start", map[string]any{}).Map(t)
	if v["save_seq"] != float64(4) || v["answers"].(map[string]any)["3"] != "第四版" {
		t.Errorf("a refresh gets the saved answers: %v", v)
	}
	// an empty answer is no answer
	want(t, save(5, map[string]any{"1": "", "3": "   "}, nil), 200)
	if got := examStr(t, env, eid, "answers"); got != "{}" {
		t.Errorf("empty answers are left out: %s", got)
	}
}

func TestExamAutosaveRefusesWhatDoesNotFit(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, token := seedStartedExam(t, env, cid, 1800)
	save := func(body map[string]any) *testutil.Resp { return examPub(t, env, "PUT", token, "/answers", body) }
	bad := func(name string, body map[string]any, code, field string) {
		t.Helper()
		r := save(body)
		wantErr(t, r, 400, code)
		if errDetails(t, r)["field"] != field {
			t.Errorf("%s: details %v", name, errDetails(t, r))
		}
	}
	bad("a question that is not in the paper", map[string]any{"seq": 1, "answers": map[string]any{"9": "x"}}, "RECRUIT_FIELD_INVALID", "answers")
	bad("a letter outside the options", map[string]any{"seq": 1, "answers": map[string]any{"1": "E"}}, "RECRUIT_FIELD_INVALID", "answers")
	bad("a list for a single choice", map[string]any{"seq": 1, "answers": map[string]any{"1": []any{"A"}}}, "RECRUIT_FIELD_INVALID", "answers")
	bad("a text for a multiple choice", map[string]any{"seq": 1, "answers": map[string]any{"2": "A"}}, "RECRUIT_FIELD_INVALID", "answers")
	bad("a number as a text answer", map[string]any{"seq": 1, "answers": map[string]any{"3": 4}}, "RECRUIT_FIELD_INVALID", "answers")
	bad("a NUL character", map[string]any{"seq": 1, "answers": map[string]any{"3": "a\x00b"}}, "RECRUIT_FIELD_INVALID", "answers")
	bad("a short answer over 4000", map[string]any{"seq": 1, "answers": map[string]any{"3": strings.Repeat("字", 4001)}}, "RECRUIT_FIELD_TOO_LONG", "answers")
	bad("code over 8000", map[string]any{"seq": 1, "answers": map[string]any{"4": strings.Repeat("c", 8001)}}, "RECRUIT_FIELD_TOO_LONG", "answers")
	bad("no number", map[string]any{"answers": map[string]any{}}, "RECRUIT_FIELD_INVALID", "seq")
	bad("number 0", map[string]any{"seq": 0, "answers": map[string]any{}}, "RECRUIT_FIELD_INVALID", "seq")
	bad("a number over int4", map[string]any{"seq": 3000000000, "answers": map[string]any{}}, "RECRUIT_FIELD_INVALID", "seq")
	bad("a number over the cap", map[string]any{"seq": 1000001, "answers": map[string]any{}}, "RECRUIT_FIELD_INVALID", "seq")
	if r := examPub(t, env, "POST", token, "/submit", map[string]any{"seq": 3000000000, "answers": map[string]any{}}); r.Status != 400 {
		t.Errorf("a submit with a number over int4 is a 400: %s", r)
	}
	bad("negative counters", map[string]any{"seq": 1, "answers": map[string]any{}, "switch_count": -1}, "RECRUIT_FIELD_INVALID", "counters")
	bad("absurd counters", map[string]any{"seq": 1, "answers": map[string]any{}, "paste_count": 10001}, "RECRUIT_FIELD_INVALID", "counters")
	bad("too many paste records", map[string]any{"seq": 1, "answers": map[string]any{}, "integrity": map[string]any{"pastes": make([]map[string]any, 201)}}, "RECRUIT_FIELD_INVALID", "counters")
	// the body as a whole: over 256 KB is 413 with its own code
	big := save(map[string]any{"seq": 1, "answers": map[string]any{"3": strings.Repeat("字", 100000)}})
	wantErr(t, big, 413, "RECRUIT_EXAM_BODY_TOO_LARGE")
	publicHeaders(t, big)
	r := examPub(t, env, "PUT", token, "/answers", "not json")
	if r.Status != 400 {
		t.Errorf("a body that is not JSON: %s", r)
	}
	// nothing of it was stored
	if env.QueryInt(t, `SELECT save_seq FROM written_exams`) != 0 {
		t.Error("a refused save stores nothing")
	}
	// the limits themselves are allowed
	want(t, save(map[string]any{"seq": 1, "answers": map[string]any{"3": strings.Repeat("字", 4000), "4": strings.Repeat("c", 8000)}}), 200)
}

func TestExamAutosaveBeforeTheStartAndAfterTheEnd(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, token := seedSentExam(t, env, cid, 600)
	body := map[string]any{"answers": map[string]any{}, "seq": 1}
	wantErr(t, examPub(t, env, "PUT", token, "/answers", body), 409, "RECRUIT_EXAM_NOT_STARTED")
	wantErr(t, examPub(t, env, "POST", token, "/submit", body), 409, "RECRUIT_EXAM_NOT_STARTED")

	want(t, examPub(t, env, "POST", token, "/start", map[string]any{}), 200)
	want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{}}), 200)
	wantErr(t, examPub(t, env, "PUT", token, "/answers", body), 409, "RECRUIT_EXAM_ALREADY_SUBMITTED")
	wantErr(t, examPub(t, env, "POST", token, "/start", map[string]any{}), 409, "RECRUIT_EXAM_ALREADY_SUBMITTED")
	wantErr(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{}}), 409, "RECRUIT_EXAM_ALREADY_SUBMITTED")
	v := examPub(t, env, "GET", token, "", nil)
	want(t, v, 200)
	m := v.Map(t)
	if m["state"] != "submitted" || m["submitted_at"] == nil || m["candidate_name"] != nil || strings.Contains(string(v.Body), "SECRET") {
		t.Errorf("a submitted exam shows nothing but that: %v", m)
	}
}

func TestExamSubmit(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	long := strings.Repeat("复制粘贴来的答案", 20)
	r := examPub(t, env, "POST", token, "/submit", map[string]any{
		"answers": answersOf("A", []string{"C", "A"}, long, "def f(): pass"), "seq": 2, "auto_submitted": false,
		"switch_count": 3, "paste_count": 2, "fullscreen_exits": 1, "time_used_seconds": 4000,
		"integrity": map[string]any{"pastes": []any{map[string]any{"q": 3, "len": len([]rune(long))}, map[string]any{"q": 4, "len": 5}}, "switch_seconds": 12},
	})
	want(t, r, 200)
	publicHeaders(t, r)
	if m := r.Map(t); m["ok"] != true || m["message"] != "已交卷，感谢作答！" {
		t.Errorf("answer %v", m)
	}
	if examStr(t, env, eid, "status") != "submitted" || examStr(t, env, eid, "submit_kind") != "candidate" || examStr(t, env, eid, "auto_submitted") != "false" ||
		examStr(t, env, eid, "submitted_at") == "" {
		t.Error("submitted")
	}
	// the choice questions were graded by code in the same step: 20 + 20
	if examStr(t, env, eid, "objective_score") != "40" || examStr(t, env, eid, "objective_full") != "40" {
		t.Errorf("objective %s/%s", examStr(t, env, eid, "objective_score"), examStr(t, env, eid, "objective_full"))
	}
	if examStr(t, env, eid, "total_score") != "" || examStr(t, env, eid, "grade_result") != "" {
		t.Error("submitting grades nothing but the choices")
	}
	if got := examStr(t, env, eid, "answers"); !strings.Contains(got, `"def f(): pass"`) {
		t.Errorf("answers %s", got)
	}
	if examStr(t, env, eid, "switch_count") != "3" || examStr(t, env, eid, "paste_count") != "2" || examStr(t, env, eid, "fullscreen_exits") != "1" {
		t.Error("counters")
	}
	// the time is the server's; the browser's is kept next to it
	used := env.QueryInt(t, `SELECT time_used_seconds FROM written_exams WHERE id = $1`, eid)
	if used < 0 || used > 30 {
		t.Errorf("time used %d is the server's own measure, not the browser's 4000", used)
	}
	if !strings.Contains(examStr(t, env, eid, "integrity"), `"client_used": 4000`) {
		t.Errorf("integrity %s", examStr(t, env, eid, "integrity"))
	}
	var sig struct {
		Late  int                `json:"late_seconds"`
		Used  int                `json:"time_used_seconds"`
		Gap   *int               `json:"client_used_gap"`
		Ratio map[string]float64 `json:"paste_ratio"`
		Large []int              `json:"large_paste_questions"`
	}
	if err := json.Unmarshal([]byte(examStr(t, env, eid, "signals")), &sig); err != nil {
		t.Fatal(err)
	}
	if sig.Late != 0 || sig.Gap == nil || *sig.Gap < 3900 || sig.Ratio["3"] != 1 || len(sig.Large) != 1 || sig.Large[0] != 3 {
		t.Errorf("signals %+v: the long answer was pasted whole (question 3), the code answer only a little", sig)
	}
	ev := events(t, env, cid)
	if len(ev) != 1 || ev[0][0] != "笔试已交卷" || ev[0][1] != "候选人已通过笔试链接交卷" || ev[0][4] != "" {
		t.Errorf("timeline %v (no operator: the candidate did it)", ev)
	}
}

func TestExamSubmitKinds(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{}, "auto_submitted": true}), 200)
	if examStr(t, env, eid, "submit_kind") != "client_timeout" || examStr(t, env, eid, "auto_submitted") != "true" {
		t.Error("the browser's countdown ended")
	}
	if ev := events(t, env, cid); ev[0][1] != "候选人已通过笔试链接交卷（超时自动交卷）" {
		t.Errorf("timeline %v", ev)
	}

	// a little late (inside the minute of grace): taken, and the server says how late
	cid2 := examCandidate(t, env, 0)
	e2, t2 := seedStartedExam(t, env, cid2, 1800)
	env.Exec(t, `UPDATE written_exams SET deadline_at = now() - interval '30 seconds' WHERE id = $1`, e2)
	want(t, examPub(t, env, "POST", t2, "/submit", map[string]any{"answers": answersOf("A", nil, "", "")}), 200)
	if late := env.QueryInt(t, `SELECT late_seconds FROM written_exams WHERE id = $1`, e2); late < 29 || late > 40 {
		t.Errorf("late seconds %d", late)
	}
	if examStr(t, env, e2, "objective_score") != "20" {
		t.Error("a late exam inside the grace is graded as handed in")
	}
}

// A submission whose number is lower than a saved one is refused (it would overwrite newer answers with older ones).
func TestExamSubmitWithAStaleNumber(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	want(t, examPub(t, env, "PUT", token, "/answers", map[string]any{"seq": 5, "answers": answersOf("A", nil, "新", "")}), 200)
	r := examPub(t, env, "POST", token, "/submit", map[string]any{"seq": 3, "answers": answersOf("B", nil, "旧", "")})
	wantErr(t, r, 400, "RECRUIT_FIELD_INVALID")
	if errDetails(t, r)["field"] != "seq" || examStr(t, env, eid, "status") != "sent" || strings.Contains(examStr(t, env, eid, "answers"), "旧") {
		t.Error("the older answers were not stored")
	}
	want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"seq": 6, "answers": answersOf("A", nil, "最终", "")}), 200)
	if !strings.Contains(examStr(t, env, eid, "answers"), "最终") {
		t.Error("the final answers are stored")
	}
}

// Two submissions at once: exactly one is taken.
func TestExamSubmitIsAtomic(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	clearExamLimits(t, env)
	var wg sync.WaitGroup
	statuses := make([]int, 6)
	codes := make([]string, 6)
	start := make(chan struct{})
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			r := env.Do(t, testutil.Anonymous, "POST", examLinkPath(token, "/submit"), map[string]any{"answers": answersOf("A", nil, "第"+itoa(i)+"份", "")})
			statuses[i] = r.Status
			if r.Status != 200 {
				codes[i] = errCode(t, r)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	ok := 0
	for i, s := range statuses {
		switch s {
		case 200:
			ok++
		case 409:
			if codes[i] != "RECRUIT_EXAM_ALREADY_SUBMITTED" {
				t.Errorf("the others are refused as already submitted, got %s", codes[i])
			}
		default:
			t.Errorf("status %d (%s)", s, codes[i])
		}
	}
	if ok != 1 {
		t.Fatalf("exactly one submission is taken, got %d: %v", ok, statuses)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1 AND event_type = '笔试已交卷'`, cid); n != 1 {
		t.Errorf("one submission, one event; got %d", n)
	}
	if examStr(t, env, eid, "status") != "submitted" {
		t.Error("submitted")
	}
}

// After the deadline and a minute of grace the server does not take what the browser sends: it closes the exam with the
// answers saved last.
func TestExamServerEnforcesTheDeadline(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	want(t, examPub(t, env, "PUT", token, "/answers", map[string]any{"seq": 1, "answers": answersOf("A", []string{"A", "C"}, "保存过的答案", "")}), 200)
	env.Exec(t, `UPDATE written_exams SET deadline_at = now() - interval '2 minutes' WHERE id = $1`, eid)

	r := examPub(t, env, "POST", token, "/submit", map[string]any{"answers": answersOf("D", nil, "迟到的答案", "x"), "seq": 2})
	wantErr(t, r, 409, "RECRUIT_EXAM_TIME_UP")
	publicHeaders(t, r)
	if examStr(t, env, eid, "status") != "submitted" || examStr(t, env, eid, "submit_kind") != "server_timeout" || examStr(t, env, eid, "auto_submitted") != "true" {
		t.Fatal("the server closed the exam")
	}
	got := examStr(t, env, eid, "answers")
	if !strings.Contains(got, "保存过的答案") || strings.Contains(got, "迟到的答案") {
		t.Errorf("the answers saved last, not the late ones: %s", got)
	}
	if examStr(t, env, eid, "objective_score") != "40" {
		t.Errorf("graded with the saved answers: %s", examStr(t, env, eid, "objective_score"))
	}
	if used := env.QueryInt(t, `SELECT time_used_seconds FROM written_exams WHERE id = $1`, eid); used < 0 {
		t.Error("time used")
	}
	ev := events(t, env, cid)
	if len(ev) != 1 || ev[0][1] != "候选人已通过笔试链接交卷（系统按最后保存的答案交卷）" || ev[0][4] != "" {
		t.Errorf("timeline %v", ev)
	}
	// from now on it is a submitted exam
	wantErr(t, examPub(t, env, "POST", token, "/submit", map[string]any{"answers": map[string]any{}}), 409, "RECRUIT_EXAM_ALREADY_SUBMITTED")

	// a save and a start after the end are refused the same way, and the view closes it too
	for _, m := range []struct{ method, suffix string }{{"PUT", "/answers"}, {"POST", "/start"}} {
		c2 := examCandidate(t, env, 0)
		e2, t2 := seedStartedExam(t, env, c2, 1800)
		env.Exec(t, `UPDATE written_exams SET deadline_at = now() - interval '2 minutes' WHERE id = $1`, e2)
		wantErr(t, examPub(t, env, m.method, t2, m.suffix, map[string]any{"answers": map[string]any{}, "seq": 1}), 409, "RECRUIT_EXAM_TIME_UP")
		if examStr(t, env, e2, "status") != "submitted" {
			t.Errorf("%s %s after the end closes the exam", m.method, m.suffix)
		}
	}
	c3 := examCandidate(t, env, 0)
	e3, t3 := seedStartedExam(t, env, c3, 1800)
	env.Exec(t, `UPDATE written_exams SET deadline_at = now() - interval '2 minutes' WHERE id = $1`, e3)
	if v := examPub(t, env, "GET", t3, "", nil); v.Status != 200 || v.Map(t)["state"] != "submitted" || examStr(t, env, e3, "submit_kind") != "server_timeout" {
		t.Errorf("the view after the end: %s", v)
	}
}

func TestExamLinkOfACandidateInTheBinIsDead(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, token := seedStartedExam(t, env, cid, 1800)
	want(t, env.Do(t, recA, "DELETE", cpath(cid, ""), nil), 204)
	for _, m := range []struct{ method, suffix string }{{"GET", ""}, {"POST", "/start"}, {"PUT", "/answers"}, {"POST", "/submit"}} {
		wantErr(t, examPub(t, env, m.method, token, m.suffix, map[string]any{"answers": map[string]any{}, "seq": 1}), 404, "RECRUIT_EXAM_LINK_INVALID")
	}
	want(t, env.Do(t, recA, "POST", cpath(cid, "/restore"), nil), 200)
	want(t, examPub(t, env, "GET", token, "", nil), 200)
}

func TestExamLinkNeverAnswers401Or403(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, token := seedSentExam(t, env, cid, 0)
	for _, who := range []testutil.Identity{testutil.Anonymous, noPerm, recA} {
		clearExamLimits(t, env)
		for _, m := range []struct{ method, suffix string }{{"GET", ""}, {"POST", "/start"}, {"PUT", "/answers"}, {"POST", "/submit"}} {
			r := env.Do(t, who, m.method, examLinkPath(token, m.suffix), map[string]any{"answers": map[string]any{}, "seq": 1})
			if r.Status == 401 || r.Status == 403 {
				t.Errorf("%s %s as %v: %d", m.method, m.suffix, who, r.Status)
			}
		}
	}
}

// A submission that has no "answers" at all (the field is absent) hands in what was saved last; an empty object is an
// empty answer sheet. Either way the autosaved answers are not wiped by accident.
func TestExamSubmitWithoutAnswersKeepsTheSavedOnes(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, token := seedStartedExam(t, env, cid, 1800)
	want(t, examPub(t, env, "PUT", token, "/answers", map[string]any{"seq": 1, "answers": answersOf("A", []string{"A", "C"}, "保存过的答案", "")}), 200)
	want(t, examPub(t, env, "POST", token, "/submit", map[string]any{"auto_submitted": true}), 200)
	if got := examStr(t, env, eid, "answers"); !strings.Contains(got, "保存过的答案") {
		t.Errorf("the saved answers are what was handed in: %s", got)
	}
	if examStr(t, env, eid, "objective_score") != "40" {
		t.Errorf("objective score %s", examStr(t, env, eid, "objective_score"))
	}

	cid2 := examCandidate(t, env, 0)
	e2, t2 := seedStartedExam(t, env, cid2, 1800)
	want(t, examPub(t, env, "PUT", t2, "/answers", map[string]any{"seq": 1, "answers": answersOf("A", nil, "保存过的答案", "")}), 200)
	want(t, examPub(t, env, "POST", t2, "/submit", map[string]any{"answers": map[string]any{}}), 200)
	if got := examStr(t, env, e2, "answers"); got != "{}" {
		t.Errorf("an explicit empty answer sheet is what it says: %s", got)
	}
}
