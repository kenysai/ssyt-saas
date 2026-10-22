//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

func reupload(t *testing.T, env *testutil.Env, who testutil.Identity, id int, name string, data []byte) (*testutil.Resp, []sseEvent) {
	t.Helper()
	r := env.DoMultipart(t, who, "POST", cpath(id, "/upload-resume-stream"), nil, testutil.FormFile{Field: "file", Name: name, Data: data})
	if r.Status != 200 {
		return r, nil
	}
	return r, parseSSE(t, r)
}

// uploadedAndScored makes a candidate the way a person does (an upload into a vacancy) and lets its analysis finish.
func uploadedAndScored(t *testing.T, env *testutil.Env, who testutil.Identity, job int, name, phone string) int {
	t.Helper()
	_, evs := intakeUpload(t, env, who, map[string]string{"job_id": itoa(job)}, name+".txt", txtResume(name, phone))
	id := savedID(t, evs)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" {
		t.Fatalf("setup: %s", analysisState(t, env, id))
	}
	return id
}

// A re-uploaded resume replaces the file and what was read from it, keeps what the candidate has gone through, clears
// the analysis results and queues a new analysis; the old file is deleted.
func TestReuploadReplacesTheResumeAndKeepsTheHistory(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-3001")
	oldKey := cstr(t, env, id, "resume_file_key")
	env.Exec(t, `UPDATE candidates SET current_status = '面试中', email = 'old@example.com', expected_salary = '30K', age = 33 WHERE id = $1`, id)
	env.Exec(t, `INSERT INTO interviews (candidate_id, round_number, appointment_time, interviewer_name, recorded_by_user_id) VALUES ($1, 1, now(), '面试官', 't-rec-a')`, id)
	gen := cstr(t, env, id, "analysis_generation")

	// the new resume: another name, no e-mail, no salary, a new phone
	newFile := []byte("姓名：张三新名\n手机：138-0000-3002\n工作经历：2019.03 - 至今 另一家有限公司 高级后端工程师，负责支付系统，主导微服务拆分与稳定性建设。\n教育经历：本科 示例大学\n")
	_, evs := reupload(t, env, recA, id, "新版简历.txt", newFile)
	if got := collapse(stagesOf(evs)); strings.Join(got, ",") != "open,text_extracted,clean_init,clean_calling,delta,clean_parsing,clean_done,saved,done" {
		t.Fatalf("events: %v", got)
	}
	saved := firstEvent(evs, "saved")
	if int(saved["candidate_id"].(float64)) != id || saved.str("name") != "张三新名" || saved.str("analysis_status") != "analyzing" || saved.str("msg") == "" {
		t.Errorf("saved: %v", saved)
	}

	if cstr(t, env, id, "name") != "张三新名" || phoneOf(t, env, id) != "13800003002" || cstr(t, env, id, "resume_text") != strings.TrimSpace(string(newFile)) {
		t.Errorf("name, phone and text come from the new resume: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if cstr(t, env, id, "email") != "old@example.com" || cstr(t, env, id, "expected_salary") != "30K" || cstr(t, env, id, "age") == "" {
		t.Errorf("what the new resume does not say keeps its value: email %s salary %s age %s", cstr(t, env, id, "email"), cstr(t, env, id, "expected_salary"), cstr(t, env, id, "age"))
	}
	if cstr(t, env, id, "current_status") != "面试中" || cstr(t, env, id, "created_by_user_id") != "t-rec-a" || cstr(t, env, id, "job_id") != itoa(job) ||
		env.QueryInt(t, `SELECT count(*) FROM interviews WHERE candidate_id = $1`, id) != 1 {
		t.Errorf("status, owner, vacancy and interviews are kept: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	// the analysis starts over
	if cstr(t, env, id, "analysis_status") != "analyzing" || cstr(t, env, id, "ai_match_score") != "0" || cstr(t, env, id, "ai_parsed_info") != "{}" ||
		cstr(t, env, id, "ai_mandatory_check") != "{}" || cstr(t, env, id, "skill_assessment") != "[]" || cstr(t, env, id, "analysis_generation") == gen ||
		cstr(t, env, id, "analysis_error") != "" || cstr(t, env, id, "analysis_attempts") != "0" {
		t.Errorf("%s parsed %s", analysisState(t, env, id), cstr(t, env, id, "ai_parsed_info"))
	}
	if !strings.Contains(cstr(t, env, id, "work_experience"), "示例科技有限公司") {
		t.Errorf("the structure comes from the new cleaning: %s", cstr(t, env, id, "work_experience"))
	}
	// files: the new one is in, the old one is gone
	newKey := cstr(t, env, id, "resume_file_key")
	files := storedFiles(t, env)
	if newKey == oldKey || len(files) != 1 || files[0] != newKey || !sameBytes(readStored(t, env, newKey), newFile) ||
		cstr(t, env, id, "resume_file_name") != "新版简历.txt" || cstr(t, env, id, "resume_file_size") != itoa(len(newFile)) {
		t.Errorf("old %s new %s files %v", oldKey, newKey, files)
	}
	ev := events(t, env, id)
	last := ev[len(ev)-1]
	if last[0] != "沟通备注" || last[1] != "由 Test Recruit A 重新上传简历 · 清洗大师完成（分析大师后台重新评分中）" || last[4] != "t-rec-a" {
		t.Errorf("timeline: %v", ev)
	}
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" {
		t.Errorf("the new analysis runs: %s", analysisState(t, env, id))
	}
}

// A new resume that does not name the person (the cleaning failed) must not rename the candidate to the file's name.
func TestReuploadKeepsTheNameWhenTheCleaningFailsAndTheTextHasNoPhone(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-3011")
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeError, 0)
	nophone := []byte("这份简历没有名字也没有电话。\n工作经历：2019.03 - 至今 另一家有限公司 高级后端工程师，负责支付系统与稳定性建设。\n教育经历：本科 示例大学\n")
	_, evs := reupload(t, env, recA, id, "随便的文件名.txt", nophone)
	if e := firstEvent(evs, "error"); e == nil || e.str("code") != "RECRUIT_AI_CLEAN_FAILED" {
		t.Fatalf("events: %v", stagesOf(evs))
	}
	savedID(t, evs)
	if cstr(t, env, id, "name") != "张三" || phoneOf(t, env, id) != "13800003011" {
		t.Errorf("the name and the phone stay: %s %s", cstr(t, env, id, "name"), phoneOf(t, env, id))
	}
	if cstr(t, env, id, "resume_text") != strings.TrimSpace(string(nophone)) {
		t.Error("the text is replaced")
	}
}

// A phone number another candidate holds is refused: an error event, nothing replaced, the new file not kept.
func TestReuploadRefusesAPhoneAnotherCandidateHolds(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-3021")
	mine := candidateWithPhone(t, env, "同事的张三", "13800003022", "t-rec-a")
	theirs := candidateWithPhone(t, env, "别人的李四", "13800003023", "t-rec-b")
	oldKey, oldText := cstr(t, env, id, "resume_file_key"), cstr(t, env, id, "resume_text")

	_, evs := reupload(t, env, recA, id, "a.txt", txtResume("张三", "138-0000-3022"))
	e := wantStreamError(t, evs, "RECRUIT_PHONE_TAKEN")
	if e["existing_candidate_id"].(float64) != float64(mine) || e["existing_name"] != "同事的张三" || !strings.Contains(e.str("msg"), "同事的张三") {
		t.Errorf("a holder the uploader may see is named: %v", e)
	}
	r, evs := reupload(t, env, recA, id, "b.txt", txtResume("张三", "138-0000-3023"))
	e = wantStreamError(t, evs, "RECRUIT_PHONE_TAKEN")
	if _, present := e["existing_name"]; present || strings.Contains(string(r.Body), "别人的李四") || strings.Contains(e.str("msg"), itoa(theirs)) {
		t.Errorf("somebody else's candidate is not named: %v", e)
	}
	if cstr(t, env, id, "resume_file_key") != oldKey || cstr(t, env, id, "resume_text") != oldText || phoneOf(t, env, id) != "13800003021" || cstr(t, env, id, "analysis_status") != "done" {
		t.Errorf("a refused re-upload changes nothing: %s", analysisState(t, env, id))
	}
	if f := storedFiles(t, env); len(f) != 1 || f[0] != oldKey {
		t.Errorf("only the old file is in the store: %v", f)
	}
	// the same number as its own is no conflict
	_, evs = reupload(t, env, recA, id, "c.txt", txtResume("张三", "138-0000-3021"))
	savedID(t, evs)
}

// A candidate in the talent pool has nothing to be matched against: its re-upload does not queue an analysis.
func TestReuploadOfAPoolCandidateQueuesNothing(t *testing.T) {
	env := testutil.New(t)
	_, evs := intakeUpload(t, env, recA, map[string]string{"to_pool": "true"}, "a.txt", txtResume("张三", "138-0000-3031"))
	id := savedID(t, evs)
	_, evs = reupload(t, env, recA, id, "b.txt", txtResume("张三", "138-0000-3031"))
	if s := firstEvent(evs, "saved"); s == nil || s.str("analysis_status") != "none" {
		t.Fatalf("saved: %v", s)
	}
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "none" || cstr(t, env, id, "candidate_scope") != "pool" || env.FakeAI.Count(fakeai.KindAnalyze) != 0 {
		t.Errorf("%s", analysisState(t, env, id))
	}
}

// A re-upload while an analysis runs overtakes it: the running one's result is dropped.
func TestReuploadOvertakesARunningAnalysis(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-3041"))
	id := savedID(t, evs)
	if cstr(t, env, id, "analysis_generation") != "1" {
		t.Fatal(analysisState(t, env, id))
	}
	reupload(t, env, recA, id, "b.txt", txtResume("张三", "138-0000-3041"))
	if cstr(t, env, id, "analysis_generation") != "2" || cstr(t, env, id, "analysis_status") != "analyzing" {
		t.Errorf("%s", analysisState(t, env, id))
	}
}

// A candidate entered by hand has no file: the re-upload just adds one.
func TestReuploadToACandidateWithoutAFile(t *testing.T) {
	env := testutil.New(t)
	id := newCandidate(t, env, recA, "手工", "13800003051", nil)
	_, evs := reupload(t, env, recA, id, "a.txt", txtResume("手工", "138-0000-3051"))
	savedID(t, evs)
	if cstr(t, env, id, "resume_file_key") == "" || len(storedFiles(t, env)) != 1 || cstr(t, env, id, "analysis_status") != "analyzing" {
		t.Errorf("%s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
}

func TestReuploadIsRefusedWhereItShould(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-3061")
	theirs := uploadedAndScored(t, env, recB, job, "李四", "138-0000-3062")
	binned := uploadedAndScored(t, env, recA, job, "王五", "138-0000-3063")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, binned)
	files := len(storedFiles(t, env))
	good := txtResume("张三", "138-0000-3061")
	file := testutil.FormFile{Field: "file", Name: "a.txt", Data: good}
	post := func(who testutil.Identity, id string, fs ...testutil.FormFile) *testutil.Resp {
		return env.DoMultipart(t, who, "POST", "/api/candidates/"+id+"/upload-resume-stream", nil, fs...)
	}

	wantErr(t, post(recA, itoa(theirs), file), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, post(recA, itoa(binned), file), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantErr(t, post(recA, "999999", file), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantCoded(t, post(recA, "abc", file), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "id"})
	wantErr(t, post(recA, itoa(id)), 400, "RECRUIT_FILE_REQUIRED")
	wantErr(t, post(recA, itoa(id), testutil.FormFile{Field: "file", Name: "x.pdf", Data: append([]byte("MZ"), make([]byte, 600)...)}), 400, "RECRUIT_FILE_TYPE_UNSUPPORTED")
	if r := post(recView, itoa(id), file); r.Status != 403 {
		t.Errorf("view only: %s", r)
	}
	if r := post(testutil.Anonymous, itoa(id), file); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	// a stream that fails on the text leaves the candidate as it was
	oldKey := cstr(t, env, id, "resume_file_key")
	_, evs := reupload(t, env, recA, id, "short.txt", []byte("太短"))
	wantStreamError(t, evs, "RECRUIT_RESUME_TEXT_TOO_SHORT")
	if cstr(t, env, id, "resume_file_key") != oldKey || cstr(t, env, id, "analysis_status") != "done" || len(storedFiles(t, env)) != files {
		t.Errorf("%s files %d (was %d)", analysisState(t, env, id), len(storedFiles(t, env)), files)
	}
	if cstr(t, env, theirs, "analysis_status") != "done" {
		t.Error("somebody else's candidate was touched")
	}
}
