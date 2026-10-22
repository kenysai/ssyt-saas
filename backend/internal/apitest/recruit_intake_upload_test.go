//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

// The main path of the upload: the events in order, a candidate row owned by the uploader that waits for its
// analysis, the file in the store, and after the queue ran a score with the must-have verdict and the skills.
func TestUploadStreamIntoAVacancy(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	file := txtResume("张三丰", "138-0000-0001")

	r, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "张三丰简历.txt", file)
	if r.Status != 200 {
		t.Fatal(r)
	}
	if got := collapse(stagesOf(evs)); strings.Join(got, ",") != "open,text_extracted,clean_init,clean_calling,delta,clean_parsing,clean_done,saved,done" {
		t.Fatalf("events: %v", got)
	}
	if o := firstEvent(evs, "open"); o.str("filename") != "张三丰简历.txt" {
		t.Errorf("open: %v", o)
	}
	te := firstEvent(evs, "text_extracted")
	if int(te["length"].(float64)) != len([]rune(strings.TrimSpace(string(file)))) || !strings.HasPrefix(te.str("preview"), "姓名：张三丰") || te.str("msg") == "" {
		t.Errorf("text_extracted: %v", te)
	}
	cd := firstEvent(evs, "clean_done")["result"].(map[string]any)
	if cd["basics"].(map[string]any)["phone"] != "13800000001" || cd["basics"].(map[string]any)["name"] != "张三丰" {
		t.Errorf("clean_done result: %v", cd)
	}
	saved := firstEvent(evs, "saved")
	id := int(saved["candidate_id"].(float64))
	if saved.str("name") != "张三丰" || saved.str("phone") != "13800000001" || saved.str("analysis_status") != "analyzing" || saved.str("scope") != "pipeline" || saved["trash_duplicate"] != nil || saved["total_score"].(float64) != 0 {
		t.Errorf("saved: %v", saved)
	}
	if lastEvent(evs).stage() != "done" {
		t.Errorf("the stream ends with done: %v", lastEvent(evs))
	}

	// the candidate row
	if cstr(t, env, id, "created_by_user_id") != "t-rec-a" || cstr(t, env, id, "current_status") != "待审" || cstr(t, env, id, "job_id") != itoa(job) ||
		cstr(t, env, id, "analysis_status") != "analyzing" || cstr(t, env, id, "candidate_scope") != "pipeline" || cstr(t, env, id, "source") != "BOSS直聘" ||
		cstr(t, env, id, "resume_file_name") != "张三丰简历.txt" || cstr(t, env, id, "email") != "mail@example.com" {
		t.Fatalf("candidate row: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if cstr(t, env, id, "analysis_started_at") == "" || cstr(t, env, id, "analysis_lease_until") != "" || cstr(t, env, id, "analysis_generation") != "1" {
		t.Errorf("queued: started %q lease %q generation %q", cstr(t, env, id, "analysis_started_at"), cstr(t, env, id, "analysis_lease_until"), cstr(t, env, id, "analysis_generation"))
	}
	if !strings.Contains(cstr(t, env, id, "work_experience"), "示例科技有限公司") || !strings.Contains(cstr(t, env, id, "education"), "本科") {
		t.Errorf("the cleaning master's work and education are stored: %s / %s", cstr(t, env, id, "work_experience"), cstr(t, env, id, "education"))
	}
	if cstr(t, env, id, "ai_match_score") != "0" || cstr(t, env, id, "resume_text") != strings.TrimSpace(string(file)) {
		t.Errorf("score 0 before the analysis; the text is the cleaned text")
	}
	evt := events(t, env, id)
	if len(evt) != 1 || evt[0][0] != "候选人入库" || evt[0][1] != "由 Test Recruit A 上传简历 · 清洗大师入库（分析大师后台分析中）" || evt[0][4] != "t-rec-a" {
		t.Errorf("timeline: %v", evt)
	}
	files := storedFiles(t, env)
	key := cstr(t, env, id, "resume_file_key")
	if len(files) != 1 || files[0] != key || !strings.HasSuffix(key, ".txt") || !sameBytes(readStored(t, env, key), file) {
		t.Errorf("the file is stored under a random key with the type's extension: key %q files %v", key, files)
	}
	if cstr(t, env, id, "resume_file_size") != itoa(len(file)) {
		t.Errorf("size %s", cstr(t, env, id, "resume_file_size"))
	}
	if env.FakeAI.Count(fakeai.KindClean) != 1 || env.FakeAI.Count(fakeai.KindAnalyze) != 0 {
		t.Errorf("only the cleaning ran so far: clean %d analyze %d", env.FakeAI.Count(fakeai.KindClean), env.FakeAI.Count(fakeai.KindAnalyze))
	}

	// the queue runs: scored, with the verdict and the skills
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "78" || cstr(t, env, id, "analysis_error") != "" ||
		cstr(t, env, id, "analysis_lease_until") != "" || cstr(t, env, id, "analysis_finished_at") == "" {
		t.Fatalf("after the queue: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if cstr(t, env, id, "ai_parsed_info->>'total_score'") != "78" || cstr(t, env, id, "ai_parsed_info->'dimensions'->>'tech_match'") != "80" ||
		cstr(t, env, id, "ai_mandatory_check->>'passed'") != "true" || !strings.Contains(cstr(t, env, id, "ai_mandatory_check"), "本科以上学历") ||
		!strings.Contains(cstr(t, env, id, "skill_assessment"), `"level": "熟悉"`) {
		t.Errorf("score %s mandatory %s skills %s", cstr(t, env, id, "ai_parsed_info"), cstr(t, env, id, "ai_mandatory_check"), cstr(t, env, id, "skill_assessment"))
	}
	if env.FakeAI.Count(fakeai.KindAnalyze) != 1 {
		t.Errorf("one analysis call, got %d", env.FakeAI.Count(fakeai.KindAnalyze))
	}
	// the analysis got the vacancy
	for _, c := range env.FakeAI.Calls() {
		if c.Kind == fakeai.KindAnalyze && (!strings.Contains(c.User, "后端工程师") || !strings.Contains(c.User, "3年以上 Go 经验")) {
			t.Errorf("the analysis master must see the job title and description: %q", c.User)
		}
	}
	if n := len(events(t, env, id)); n != 1 {
		t.Errorf("a good analysis adds no event, got %d", n)
	}
	// and the API shows it
	d := env.Do(t, recA, "GET", "/api/candidates/"+itoa(id), nil).Map(t)
	if d["analysis_status"] != "done" || d["ai_match_score"].(float64) != 78 || d["has_resume_file"] != true || d["resume_file_name"] != "张三丰简历.txt" || d["analysis_error"] != nil {
		t.Errorf("detail: analysis_status %v has_resume_file %v resume_file_name %v error %v", d["analysis_status"], d["has_resume_file"], d["resume_file_name"], d["analysis_error"])
	}
}
