//go:build integration

package apitest

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

func generate(t *testing.T, env *testutil.Env, who testutil.Identity, cid int, body any) (*testutil.Resp, []sseEvent) {
	t.Helper()
	r := env.Do(t, who, "POST", epath(cid, "/generate"), body)
	if r.Status != 200 {
		return r, nil
	}
	return r, parseSSE(t, r)
}

func examCalls(env *testutil.Env, kind fakeai.Kind) []fakeai.Request {
	var out []fakeai.Request
	for _, c := range env.FakeAI.Calls() {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

func TestExamGenerateMakesADraft(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	cid := examCandidate(t, env, job)

	_, evs := generate(t, env, recA, cid, map[string]any{"difficulty": "高级", "single_choice": 2, "multiple_choice": 1, "short_answer": 2, "code": 1})
	if got := collapse(stagesOf(evs)); strings.Join(got, ",") != "open,init,calling,delta,parsing,saved" {
		t.Fatalf("the stream is %v", got)
	}
	saved := firstEvent(evs, "saved")
	eid := int(saved["exam_id"].(float64))
	if saved["question_count"].(float64) != 6 || saved["total_score"].(float64) != 100 {
		t.Errorf("saved event %v", saved)
	}
	if firstEvent(evs, "calling").str("model") != "fake-model" {
		t.Errorf("calling event %v", firstEvent(evs, "calling"))
	}
	if d := firstEvent(evs, "delta"); d["total_len"].(float64) < 1 || d.str("text") == "" {
		t.Errorf("delta %v", d)
	}

	if examStr(t, env, eid, "status") != "draft" || examStr(t, env, eid, "difficulty") != "高级" || examStr(t, env, eid, "job_title") != "后端工程师" ||
		examStr(t, env, eid, "created_by_user_id") != "t-rec-a" || examStr(t, env, eid, "access_token_hash") != "" {
		t.Errorf("the draft: status %s difficulty %s job %s", examStr(t, env, eid, "status"), examStr(t, env, eid, "difficulty"), examStr(t, env, eid, "job_title"))
	}
	if examStr(t, env, eid, "job_id") != itoa(job) {
		t.Errorf("job_id %q", examStr(t, env, eid, "job_id"))
	}
	if examStr(t, env, eid, "time_limit_seconds") != "3600" {
		t.Errorf("no limit asked: the model's 60 minutes are used, got %s seconds", examStr(t, env, eid, "time_limit_seconds"))
	}
	var paper struct {
		TotalScore int `json:"total_score"`
		Questions  []struct {
			ID            int      `json:"id"`
			Type          string   `json:"type"`
			Score         int      `json:"score"`
			ScoringPoints []string `json:"scoring_points"`
			Answer        any      `json:"answer"`
		} `json:"questions"`
	}
	if err := json.Unmarshal([]byte(examStr(t, env, eid, "questions")), &paper); err != nil {
		t.Fatal(err)
	}
	sum := 0
	for i, q := range paper.Questions {
		sum += q.Score
		if q.ID != i+1 {
			t.Errorf("ids are 1..n: %d at %d", q.ID, i)
		}
		if (q.Type == "short_answer" || q.Type == "code") && len(q.ScoringPoints) < 1 {
			t.Errorf("question %d has no scoring points (a list)", q.ID)
		}
		if (q.Type == "single_choice" || q.Type == "multiple_choice") && q.Answer == nil {
			t.Errorf("question %d has no answer", q.ID)
		}
	}
	if len(paper.Questions) != 6 || sum != 100 || paper.TotalScore != 100 {
		t.Errorf("the paper is worth %d in %d questions, want 100 in 6", sum, len(paper.Questions))
	}

	// the call to the model: settings of rims, JSON mode, streamed, the prompt of the code
	calls := examCalls(env, fakeai.KindExamGenerate)
	if len(calls) != 1 {
		t.Fatalf("%d calls to the exam writer", len(calls))
	}
	c := calls[0]
	if !c.Stream || !c.JSONMode || c.MaxTokens != 6000 || c.Temperature == nil || *c.Temperature != 0.5 || !strings.Contains(c.System, "笔试出题官") {
		t.Errorf("call %+v", c)
	}
	for _, want := range []string{"后端工程师", "岗位职责：后端开发", "- 难度档位：高级", "- 单选题 2 道", "- 多选题 1 道", "- 简答题 2 道", "- 代码题 1 道", "智能风控平台"} {
		if !strings.Contains(c.User, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, c.User)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1 AND event_type LIKE '笔试%'`, cid); n != 0 {
		t.Errorf("making a paper is no timeline event, found %d", n)
	}
}

// The contact details never reach the model that writes the exam (the resume is the candidate's data, the exam needs
// none of it).
func TestExamGenerateSendsNoContactDetails(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, evs := generate(t, env, recA, cid, nil)
	if firstEvent(evs, "saved") == nil {
		t.Fatalf("%v", stagesOf(evs))
	}
	calls := examCalls(env, fakeai.KindExamGenerate)
	if len(calls) != 1 {
		t.Fatal("no call")
	}
	all := calls[0].System + calls[0].User
	for _, leak := range []string{examPhone, "138 0013 8000", examEmail, "examinee.secret", examWeChat, examIDCard, examName, "考生赵六"} {
		if strings.Contains(all, leak) {
			t.Errorf("%q went to the model:\n%s", leak, calls[0].User)
		}
	}
	for _, kept := range []string{"示例科技有限公司", "智能风控平台", "[电话]", "[邮箱]", "[候选人]"} {
		if !strings.Contains(calls[0].User, kept) {
			t.Errorf("%q should stay in the prompt:\n%s", kept, calls[0].User)
		}
	}
	if !strings.Contains(calls[0].User, "（无 JD，请基于简历与岗位名称合理命题）") || !strings.Contains(calls[0].User, "（未指定）") {
		t.Errorf("a candidate without a vacancy: %s", calls[0].User)
	}
	if !strings.Contains(calls[0].User, "- 单选题 3 道") || !strings.Contains(calls[0].User, "- 简答题 4 道") || !strings.Contains(calls[0].User, "- 代码题 1 道") ||
		!strings.Contains(calls[0].User, "难度档位：中级") {
		t.Errorf("rims' defaults: %s", calls[0].User)
	}
}

func TestExamGenerateTimeLimit(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	_, evs := generate(t, env, recA, cid, map[string]any{"time_limit_minutes": 30})
	if got := examStr(t, env, int(firstEvent(evs, "saved")["exam_id"].(float64)), "time_limit_seconds"); got != "1800" {
		t.Errorf("HR's 30 minutes win over the model's: %s", got)
	}
	// every count 0: the model chooses
	_, evs = generate(t, env, recA, cid, map[string]any{"single_choice": 0, "short_answer": 0, "code": 0, "multiple_choice": 0})
	if firstEvent(evs, "saved") == nil {
		t.Fatalf("%v", stagesOf(evs))
	}
	calls := examCalls(env, fakeai.KindExamGenerate)
	if last := calls[len(calls)-1]; !strings.Contains(last.User, "由你按岗位合理分配 6~8 道题") {
		t.Errorf("zero counts leave the split to the model: %s", last.User)
	}
}

func TestExamGenerateRefusesBadRequests(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	for name, c := range map[string]struct {
		body  any
		code  string
		field string
	}{
		"unknown difficulty":     {map[string]any{"difficulty": "地狱"}, "RECRUIT_FIELD_INVALID", "difficulty"},
		"negative count":         {map[string]any{"single_choice": -1}, "RECRUIT_FIELD_INVALID", "counts"},
		"single choice over 20":  {map[string]any{"single_choice": 21}, "RECRUIT_FIELD_INVALID", "counts"},
		"code over 10":           {map[string]any{"code": 11}, "RECRUIT_FIELD_INVALID", "counts"},
		"more than 30 in total":  {map[string]any{"single_choice": 20, "multiple_choice": 10, "short_answer": 1}, "RECRUIT_FIELD_INVALID", "counts"},
		"limit over 480 minutes": {map[string]any{"time_limit_minutes": 481}, "RECRUIT_FIELD_INVALID", "time_limit_minutes"},
		"negative limit":         {map[string]any{"time_limit_minutes": -1}, "RECRUIT_FIELD_INVALID", "time_limit_minutes"},
	} {
		r := env.Do(t, recA, "POST", epath(cid, "/generate"), c.body)
		wantErr(t, r, 400, c.code)
		if errDetails(t, r)["field"] != c.field {
			t.Errorf("%s: details %v", name, errDetails(t, r))
		}
	}
	r := env.Do(t, recA, "POST", epath(cid, "/generate"), `{"single_choice": "three"}`)
	if r.Status != 400 {
		t.Errorf("a count that is not a number: %s", r)
	}
	if n := len(examCalls(env, fakeai.KindExamGenerate)); n != 0 || examCount(t, env) != 0 {
		t.Errorf("a refused request calls nobody and stores nothing: %d calls, %d exams", n, examCount(t, env))
	}
	// 30 in total is the limit itself
	if _, evs := generate(t, env, recA, cid, map[string]any{"single_choice": 10, "multiple_choice": 5, "short_answer": 10, "code": 5}); firstEvent(evs, "saved") == nil {
		t.Errorf("30 questions are allowed: %v", stagesOf(evs))
	}
}

func TestExamGenerateNeedsAResume(t *testing.T) {
	env := testutil.New(t)
	for name, resume := range map[string]string{"empty": "", "blanks": "   \n\t  ", "short": "只有几个字的简历", "spaces between": strings.Repeat("简 ", 30)} {
		cid := env.Candidate(t, "无简历"+name, 0, "t-rec-a")
		env.Exec(t, `UPDATE candidates SET resume_text = $2 WHERE id = $1`, cid, resume)
		wantErr(t, env.Do(t, recA, "POST", epath(cid, "/generate"), nil), 400, "RECRUIT_EXAM_NO_RESUME")
	}
	if examCount(t, env) != 0 || len(examCalls(env, fakeai.KindExamGenerate)) != 0 {
		t.Error("no row and no call")
	}
	// exactly 40 characters of text is enough
	cid := env.Candidate(t, "四十字", 0, "t-rec-a")
	env.Exec(t, `UPDATE candidates SET resume_text = $2 WHERE id = $1`, cid, strings.Repeat("简", 40))
	if _, evs := generate(t, env, recA, cid, nil); firstEvent(evs, "saved") == nil {
		t.Errorf("40 characters: %v", stagesOf(evs))
	}
}

func TestExamGenerateStopsAtTenExams(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	for i := 0; i < 10; i++ {
		seedDraftExam(t, env, cid, 0)
	}
	wantErr(t, env.Do(t, recA, "POST", epath(cid, "/generate"), nil), 409, "RECRUIT_EXAM_TOO_MANY")
	if len(examCalls(env, fakeai.KindExamGenerate)) != 0 {
		t.Error("the limit is checked before the paid call")
	}
	other := examCandidate(t, env, 0)
	if _, evs := generate(t, env, recA, other, nil); firstEvent(evs, "saved") == nil {
		t.Error("the limit is per candidate")
	}
	// the ninth is the last that is allowed
	env.Exec(t, `DELETE FROM written_exams WHERE id = (SELECT min(id) FROM written_exams WHERE candidate_id = $1)`, cid)
	if _, evs := generate(t, env, recA, cid, nil); firstEvent(evs, "saved") == nil {
		t.Error("with 9 the tenth can be made")
	}
}

// A model that fails, answers with nothing, or is cut off leaves no exam behind: a half paper is not stored.
func TestExamGenerateFailuresStoreNothing(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	for name, c := range map[string]struct {
		mode fakeai.Mode
		code string
	}{
		"an empty skeleton": {fakeai.ModeEmpty, "RECRUIT_AI_EMPTY"},
		"a truncated reply": {fakeai.ModeTruncated, "RECRUIT_AI_FAILED"},
		"a 500":             {fakeai.ModeError, "RECRUIT_AI_FAILED"},
	} {
		env.FakeAI.SetMode(fakeai.KindExamGenerate, c.mode, 1)
		_, evs := generate(t, env, recA, cid, nil)
		last := lastEvent(evs)
		if last == nil || last.stage() != "error" || last.str("code") != c.code || strings.TrimSpace(last.str("msg")) == "" {
			t.Errorf("%s: want error %s, got %v", name, c.code, evs)
		}
		if firstEvent(evs, "saved") != nil || examCount(t, env) != 0 {
			t.Errorf("%s: nothing is stored, found %d exams", name, examCount(t, env))
		}
	}
	// a reply that is valid JSON but has no usable question
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindExamGenerate {
			return &fakeai.Reply{Content: `{"questions":[{"type":"essay","question":"x"},{"type":"single_choice","question":"y","options":["a"],"answer":"A"}]}`}
		}
		return nil
	})
	_, evs := generate(t, env, recA, cid, nil)
	wantStreamErrorCode(t, evs, "RECRUIT_AI_EMPTY")
	if examCount(t, env) != 0 {
		t.Error("nothing is stored")
	}
}

func wantStreamErrorCode(t *testing.T, evs []sseEvent, code string) {
	t.Helper()
	last := lastEvent(evs)
	if last == nil || last.stage() != "error" || last.str("code") != code {
		t.Fatalf("want error %s, got %v", code, evs)
	}
}

// A model that never answers ends with the client's timeout: an error event, nothing stored.
func TestExamGenerateModelThatNeverAnswers(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the AI client's timeout")
	}
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	env.FakeAI.SetMode(fakeai.KindExamGenerate, fakeai.ModeHang, 1)
	_, evs := generate(t, env, recA, cid, nil)
	wantStreamErrorCode(t, evs, "RECRUIT_AI_FAILED")
	if examCount(t, env) != 0 {
		t.Error("nothing is stored")
	}
}

// A client that goes away stops the call and stores nothing.
func TestExamGenerateStopsWhenTheClientGoes(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	env.FakeAI.SetMode(fakeai.KindExamGenerate, fakeai.ModeHang, 0)
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("POST", epath(cid, "/generate"), strings.NewReader("{}")).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer mock-dev-token")
	time.AfterFunc(300*time.Millisecond, cancel)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { env.Engine.ServeHTTP(rec, req); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("the generation did not stop when the client went away")
	}
	if examCount(t, env) != 0 || strings.Contains(rec.Body.String(), `"stage":"saved"`) {
		t.Errorf("nothing is stored for a client that left: %d exams, %s", examCount(t, env), rec.Body.String())
	}
}

// The AI's failure never reaches the client as text.
func TestExamGenerateNeverSendsInternalText(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	env.FakeAI.SetMode(fakeai.KindExamGenerate, fakeai.ModeError, 1)
	r, _ := generate(t, env, recA, cid, nil)
	if strings.Contains(string(r.Body), "fake provider failure") || strings.Contains(string(r.Body), "status 500") {
		t.Errorf("the provider's error text reached the client: %s", r.Body)
	}
}
