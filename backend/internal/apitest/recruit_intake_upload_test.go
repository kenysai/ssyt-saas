//go:build integration

package apitest

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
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

// Into the talent pool: no vacancy, no analysis (the fake AI sees the cleaning only), the reserve fields set.
func TestUploadStreamToThePool(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	file := txtResume("李储备", "139-0000-0002")

	// a vacancy sent along with to_pool is ignored: the pool has no vacancy
	_, evs := intakeUpload(t, env, recA, map[string]string{"to_pool": "true", "job_id": itoa(job), "reserve_reason": "暂无合适岗位", "reserve_direction": "后端"}, "李储备.txt", file)
	id := savedID(t, evs)
	saved := firstEvent(evs, "saved")
	if saved.str("scope") != "pool" || saved.str("analysis_status") != "none" || !strings.Contains(saved.str("msg"), "已存入储备人才库") {
		t.Errorf("saved: %v", saved)
	}
	if d := lastEvent(evs); d.stage() != "done" || d.str("msg") != "已存入储备人才库" {
		t.Errorf("done: %v", d)
	}
	if cstr(t, env, id, "candidate_scope") != "pool" || cstr(t, env, id, "job_id") != "" || cstr(t, env, id, "reserved_at") == "" ||
		cstr(t, env, id, "reserved_by_user_id") != "t-rec-a" || cstr(t, env, id, "reserve_reason") != "暂无合适岗位" || cstr(t, env, id, "reserve_direction") != "后端" ||
		cstr(t, env, id, "analysis_status") != "none" || cstr(t, env, id, "analysis_started_at") != "" || cstr(t, env, id, "created_by_user_id") != "t-rec-a" {
		t.Fatalf("candidate row: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if e := events(t, env, id); len(e) != 1 || e[0][1] != "由 Test Recruit A 上传简历 · 清洗大师入库 · 直接存入储备人才库（原因：暂无合适岗位）" {
		t.Errorf("timeline: %v", e)
	}
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "none" || cstr(t, env, id, "ai_match_score") != "0" || env.FakeAI.Count(fakeai.KindAnalyze) != 0 {
		t.Errorf("a pool candidate is not analysed: status %s, analysis calls %d", cstr(t, env, id, "analysis_status"), env.FakeAI.Count(fakeai.KindAnalyze))
	}
	if env.FakeAI.Count(fakeai.KindClean) != 1 {
		t.Errorf("only the cleaning master runs, got %d", env.FakeAI.Count(fakeai.KindClean))
	}

	// with no reason given the event says so
	_, evs = intakeUpload(t, env, recA, map[string]string{"to_pool": "1"}, "x.txt", txtResume("王二", "139-0000-0003"))
	id2 := savedID(t, evs)
	if e := events(t, env, id2); !strings.HasSuffix(e[0][1], "（原因：未填写）") {
		t.Errorf("timeline: %v", e)
	}
}

// What is refused before the stream opens is an ordinary JSON error, and nothing is stored, nothing asked of the AI.
func TestUploadStreamIsRefusedBeforeItOpens(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	good := txtResume("张三", "138-0000-0010")
	jobF := map[string]string{"job_id": itoa(job)}
	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00"), make([]byte, 600)...)

	post := func(who testutil.Identity, fields map[string]string, files ...testutil.FormFile) *testutil.Resp {
		return env.DoMultipart(t, who, "POST", "/api/candidates/upload-stream", fields, files...)
	}
	file := func(name string, data []byte) testutil.FormFile {
		return testutil.FormFile{Field: "file", Name: name, Data: data}
	}

	wantErr(t, post(recA, jobF), 400, "RECRUIT_FILE_REQUIRED")
	wantErr(t, post(recA, jobF, file("empty.txt", nil)), 400, "RECRUIT_FILE_REQUIRED")
	wantErr(t, post(recA, nil, file("a.txt", good)), 400, "RECRUIT_JOB_OR_POOL_REQUIRED")
	wantErr(t, post(recA, map[string]string{"job_id": "0"}, file("a.txt", good)), 400, "RECRUIT_JOB_OR_POOL_REQUIRED")
	wantCoded(t, post(recA, map[string]string{"job_id": "999999"}, file("a.txt", good)), 400, "RECRUIT_FIELD_INVALID", map[string]any{"field": "job_id"})
	wantCoded(t, post(recA, map[string]string{"job_id": "abc"}, file("a.txt", good)), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "job_id"})
	wantCoded(t, post(recA, map[string]string{"to_pool": "maybe"}, file("a.txt", good)), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "to_pool"})
	wantCoded(t, post(recA, map[string]string{"job_id": itoa(job), "force_archive": "x"}, file("a.txt", good)), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "force_archive"})
	wantCoded(t, post(recA, map[string]string{"job_id": itoa(job), "source": strings.Repeat("源", 33)}, file("a.txt", good)), 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "source", "max": float64(32)})
	wantCoded(t, post(recA, map[string]string{"to_pool": "true", "reserve_reason": strings.Repeat("因", 65)}, file("a.txt", good)), 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "reserve_reason", "max": float64(64)})
	wantCoded(t, post(recA, map[string]string{"to_pool": "true", "reserve_direction": strings.Repeat("向", 33)}, file("a.txt", good)), 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "reserve_direction", "max": float64(32)})
	// the multipart body itself is not one
	wantErr(t, env.DoRaw(t, recA, "POST", "/api/candidates/upload-stream", "multipart/form-data; boundary=x", []byte("junk")), 400, "REQUEST_BODY_INVALID")
	wantErr(t, env.Do(t, recA, "POST", "/api/candidates/upload-stream", map[string]any{"a": 1}), 400, "REQUEST_BODY_INVALID")

	// the file is judged by what it is, not by its name: an executable called .pdf, a text called .xlsx. The vision
	// path is on by default (the environment's model reads pictures), so the answer lists the pictures too.
	for name, f := range map[string]testutil.FormFile{
		"executable as pdf": file("resume.pdf", exe), "not a resume extension": file("resume.xlsx", good),
	} {
		r := post(recA, jobF, f)
		wantErr(t, r, 400, "RECRUIT_FILE_TYPE_UNSUPPORTED")
		allowed, _ := errDetails(t, r)["allowed"].([]any)
		if len(allowed) != 8 || allowed[0] != ".pdf" || allowed[4] != ".png" {
			t.Errorf("%s: the answer lists the documents and the pictures: %v", name, allowed)
		}
	}

	// size: one file over 20 MB is refused (413 with the limit), by the body size before it is read, and by the
	// file size when the body just fits
	big := bytes.Repeat([]byte("字"), resumetext.MaxFileBytes/3+10) // > 20 MB
	over := post(recA, jobF, file("big.txt", big))
	wantCoded(t, over, 413, "RECRUIT_FILE_TOO_LARGE", map[string]any{"max_mb": float64(20)})
	justOver := append(bytes.Repeat([]byte("a"), resumetext.MaxFileBytes), 'b')
	wantCoded(t, post(recA, jobF, file("just-over.txt", justOver)), 413, "RECRUIT_FILE_TOO_LARGE", map[string]any{"max_mb": float64(20)})
	huge := bytes.Repeat([]byte("a"), resumetext.MaxFileBytes+resumetext.BodySlack+10)
	wantCoded(t, post(recA, jobF, file("huge.txt", huge)), 413, "RECRUIT_FILE_TOO_LARGE", map[string]any{"max_mb": float64(20)})

	// who may upload
	if r := post(testutil.Anonymous, jobF, file("a.txt", good)); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	if r := post(recView, jobF, file("a.txt", good)); r.Status != 403 {
		t.Errorf("view only: %s", r)
	}
	if r := post(noPerm, jobF, file("a.txt", good)); r.Status != 403 {
		t.Errorf("no permission: %s", r)
	}

	if n := countCandidates(t, env); n != 0 {
		t.Errorf("%d candidates saved by refused uploads", n)
	}
	if f := storedFiles(t, env); len(f) != 0 {
		t.Errorf("refused uploads left files in the store: %v", f)
	}
	if len(env.FakeAI.Calls()) != 0 {
		t.Errorf("the AI was asked %d times about refused uploads", len(env.FakeAI.Calls()))
	}
}

// A file that cannot give a resume ends the stream with an error event; nothing is saved or stored, and the
// cleaning master is not asked (it costs money).
func TestUploadStreamTextProblems(t *testing.T) {
	env := testutil.New(t)
	// This case requires an unreadable scan even on hosts with PDF rendering tools.
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindVision {
			return &fakeai.Reply{Content: "抱歉，我无法识别这张图片。"}
		}
		return nil
	})
	job := intakeJob(t, env, "后端工程师")
	jobF := map[string]string{"job_id": itoa(job)}

	_, evs := intakeUpload(t, env, recA, jobF, "short.txt", []byte("太短的简历"))
	wantStreamError(t, evs, "RECRUIT_RESUME_TEXT_TOO_SHORT")
	if te := firstEvent(evs, "text_extracted"); te == nil || te["length"].(float64) != 5 {
		t.Errorf("the length is reported even when it is too short: %v", te)
	}

	// A scan with no text layer and an explicitly unsuccessful vision transcription.
	scan, err := os.ReadFile("../pkg/resumetext/testdata/golden/scanned-image-only.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, evs = intakeUpload(t, env, recA, jobF, "scan.pdf", scan)
	wantStreamError(t, evs, "RECRUIT_RESUME_UNREADABLE")

	// a .doc that is not a readable Word file (it looks like one from outside, there is no document in it)
	doc := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 600)...)
	doc = append(doc, []byte("W\x00o\x00r\x00d\x00D\x00o\x00c\x00u\x00m\x00e\x00n\x00t\x00")...)
	doc = append(doc, make([]byte, 600)...)
	_, evs = intakeUpload(t, env, recA, jobF, "old.doc", doc)
	wantStreamError(t, evs, "RECRUIT_DOC_CONVERSION_FAILED")

	if n := countCandidates(t, env); n != 0 {
		t.Errorf("%d candidates saved", n)
	}
	if f := storedFiles(t, env); len(f) != 0 {
		t.Errorf("files left in the store: %v", f)
	}
	if n := env.FakeAI.Count(fakeai.KindClean); n != 0 {
		t.Errorf("the cleaning master was asked %d times about files that gave no text", n)
	}
}

// A DOCX is read in Go, with no converter: its text, phone number and name come through.
func TestUploadStreamReadsADocx(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	docx, err := os.ReadFile("../pkg/resumetext/testdata/golden/resume-single-column.docx")
	if err != nil {
		t.Fatal(err)
	}
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "候选人.DOCX", docx)
	id := savedID(t, evs)
	if phoneOf(t, env, id) != "13800000000" || cstr(t, env, id, "name") != "测试候选人" || !strings.HasSuffix(cstr(t, env, id, "resume_file_key"), ".docx") {
		t.Errorf("row: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if cstr(t, env, id, "resume_file_name") != "候选人.DOCX" || !sameBytes(readStored(t, env, cstr(t, env, id, "resume_file_key")), docx) {
		t.Error("the original file is stored as it was uploaded")
	}
}

// The historical library is looked at before the cleaning master is asked: a hit ends the stream (with the
// records) without the cost of cleaning, and force_archive goes on regardless.
func TestUploadStreamPreChecksTheArchive(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	older := archiveRecord(t, env, "13800001111", "历史张三", "2022-03-01")
	newer := archiveRecord(t, env, "13800001111", "历史张三", "2023-05-01")
	file := txtResume("张三", "138-0000-1111")

	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "张三.txt", file)
	last := lastEvent(evs)
	if last.stage() != "archive_hit" || last.str("phone") != "13800001111" || !strings.Contains(last.str("msg"), "2 条记录") {
		t.Fatalf("stream: %v, last %v", stagesOf(evs), last)
	}
	recs := last["records"].([]any)
	if len(recs) != 2 || int(recs[0].(map[string]any)["id"].(float64)) != newer || int(recs[1].(map[string]any)["id"].(float64)) != older {
		t.Errorf("the records come newest first (by the date in their data): %v", recs)
	}
	rec := recs[0].(map[string]any)
	if rec["name"] != "历史张三" || rec["source_sheet"] != "2023面试" || rec["data"].(map[string]any)["岗位"] != "Java" || rec["created_at"] == nil {
		t.Errorf("record: %v", rec)
	}
	if env.FakeAI.Count(fakeai.KindClean) != 0 || countCandidates(t, env) != 0 || len(storedFiles(t, env)) != 0 {
		t.Errorf("a hit costs no AI call and saves nothing: clean calls %d, candidates %d, files %v", env.FakeAI.Count(fakeai.KindClean), countCandidates(t, env), storedFiles(t, env))
	}
	if firstEvent(evs, "clean_init") != nil {
		t.Errorf("the cleaning must not start: %v", stagesOf(evs))
	}

	// the person confirms: force_archive saves it
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job), "force_archive": "true"}, "张三.txt", file)
	id := savedID(t, evs)
	if phoneOf(t, env, id) != "13800001111" || env.QueryInt(t, `SELECT count(*) FROM resume_archive`) != 2 {
		t.Error("the archive is read, never changed")
	}
	if firstEvent(evs, "archive_hit") != nil {
		t.Errorf("force_archive skips the check: %v", stagesOf(evs))
	}
}

// The number the cleaning master reports is checked against the archive again (the pre-check only saw what a
// regular expression found in the text).
func TestUploadStreamRechecksTheArchiveWithTheCleanedPhone(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	archiveRecord(t, env, "13900002222", "历史李四", "2021-01-01")
	body := []byte("姓名：李四\n没有写手机号的简历。\n工作经历：2018.03 - 至今 示例科技有限公司 后端工程师，负责订单系统的设计与开发。\n教育经历：本科 示例大学\n")
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindClean {
			return &fakeai.Reply{Content: cleanReplyWith(string(body), "139-0000-2222")}
		}
		return nil
	})

	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "李四.txt", body)
	last := lastEvent(evs)
	if last.stage() != "archive_hit" || last.str("phone") != "13900002222" {
		t.Fatalf("stream %v, last %v", stagesOf(evs), last)
	}
	if firstEvent(evs, "clean_done") == nil || env.FakeAI.Count(fakeai.KindClean) != 1 {
		t.Errorf("this hit comes after the cleaning: %v", stagesOf(evs))
	}
	if countCandidates(t, env) != 0 || len(storedFiles(t, env)) != 0 {
		t.Error("nothing is saved")
	}
}

// A live candidate with the same number ends the stream, naming it only to somebody who may see it.
func TestUploadStreamRefusesADuplicate(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	mine := candidateWithPhone(t, env, "已有的张三", "13800003333", "t-rec-a")
	theirs := candidateWithPhone(t, env, "别人的李四", "13800004444", "t-rec-b")
	pooled := candidateWithPhone(t, env, "储备的王五", "13800005555", "t-rec-a")
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserved_at = '2026-05-01T08:00:00Z', reserve_reason = '预算冻结' WHERE id = $1`, pooled)
	archiveRecord(t, env, "13800003333", "历史张三", "2022-02-02")

	// within the scope of the uploader: the holder is named, with the archive records (force_archive: the history
	// of this number was already seen, which would otherwise end the stream first)
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job), "force_archive": "true"}, "a.txt", txtResume("张三", "138-0000-3333"))
	d := lastEvent(evs)
	if d.stage() != "dedup_error" || d["existing_candidate_id"].(float64) != float64(mine) || d.str("existing_name") != "已有的张三" || d.str("existing_scope") != "pipeline" ||
		d["existing_reserve_reason"] != nil || d["existing_reserved_at"] != nil || d.str("code") != "RECRUIT_PHONE_TAKEN" || !strings.Contains(d.str("msg"), "13800003333") {
		t.Fatalf("dedup_error: %v", d)
	}
	if recs := d["archive_records"].([]any); len(recs) != 1 {
		t.Errorf("the archive records are carried along, so being in the library is not hidden by being in the system: %v", recs)
	}
	if firstEvent(evs, "clean_done") == nil {
		t.Errorf("the duplicate is found after the cleaning master gave the number: %v", stagesOf(evs))
	}

	// a holder in the talent pool: the screen offers to activate it, so it needs the pool fields
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "b.txt", txtResume("王五", "138-0000-5555"))
	d = lastEvent(evs)
	if d.str("existing_scope") != "pool" || d.str("existing_reserve_reason") != "预算冻结" || d.str("existing_reserved_at") == "" || d["existing_candidate_id"].(float64) != float64(pooled) {
		t.Errorf("a pool holder: %v", d)
	}

	// somebody else's candidate: the answer says the number is taken and nothing about whose
	r, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "c.txt", txtResume("李四", "138-0000-4444"))
	d = lastEvent(evs)
	if d.stage() != "dedup_error" || d.str("code") != "RECRUIT_PHONE_TAKEN" {
		t.Fatalf("dedup_error: %v", d)
	}
	for _, k := range []string{"existing_candidate_id", "existing_name", "existing_scope", "existing_reserve_reason", "existing_reserved_at"} {
		if v, present := d[k]; !present || v != nil {
			t.Errorf("%s must be null for a holder outside the scope, got %v", k, v)
		}
	}
	if strings.Contains(d.str("msg"), "别人的李四") || strings.Contains(d.str("msg"), itoa(theirs)) || d.str("msg") == "" {
		t.Errorf("the message must not name the holder: %q", d.str("msg"))
	}
	for _, leak := range []string{"别人的李四", `"id":` + itoa(theirs) + `,`, "t-rec-b"} {
		if strings.Contains(string(r.Body), leak) {
			t.Errorf("the stream leaks %q about a candidate the uploader may not see", leak)
		}
	}

	if n := countCandidates(t, env); n != 3 {
		t.Errorf("no candidate was added: %d", n)
	}
	if f := storedFiles(t, env); len(f) != 0 {
		t.Errorf("a refused upload leaves no file: %v", f)
	}
}

// The unique index decides when two people save the same number at once: the loser is told it is a duplicate, not
// given an internal error. The race is made deterministic: the insert of the loser waits in a database trigger on
// an advisory lock the test holds, the winner is committed meanwhile, and then the lock is let go.
func TestUploadStreamTreatsAUniqueIndexRaceAsADuplicate(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	gate := newRaceGate(t, env, "13800006666")

	type result struct {
		r   *testutil.Resp
		evs []sseEvent
	}
	done := make(chan result, 1)
	go func() {
		r := env.DoMultipart(t, recA, "POST", "/api/candidates/upload-stream", map[string]string{"job_id": itoa(job)},
			testutil.FormFile{Field: "file", Name: "a.txt", Data: txtResume("张三", "138-0000-6666")})
		done <- result{r: r}
	}()
	gate.waitBlocked()
	env.Exec(t, `INSERT INTO candidates (name, phone, created_by_user_id) VALUES ('抢先者', '13800006666', 't-rec-a')`)
	gate.release()
	res := <-done
	evs := parseSSE(t, res.r)

	d := lastEvent(evs)
	if d.stage() != "dedup_error" || d["existing_name"] != "抢先者" || d.str("code") != "RECRUIT_PHONE_TAKEN" {
		t.Fatalf("a race is a duplicate: %v (%s)", d, res.r.Body)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE phone = '13800006666'`); n != 1 {
		t.Errorf("exactly the winner is stored, got %d", n)
	}
	if f := storedFiles(t, env); len(f) != 0 {
		t.Errorf("the loser's file must not stay in the store: %v", f)
	}
}

// A deleted candidate with the same number is not a duplicate, but the uploader is told about it (to keep the new
// record or go back to the old one), only when it is theirs to know about.
func TestUploadStreamOffersTheTrashDuplicate(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	mine := candidateWithPhone(t, env, "旧的张三", "13800007777", "t-rec-a")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() - interval '1 day', current_status = '面试中' WHERE id = $1`, mine)
	theirs := candidateWithPhone(t, env, "别人旧的李四", "13800008888", "t-rec-b")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, theirs)

	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-7777"))
	id := savedID(t, evs)
	td, _ := firstEvent(evs, "saved")["trash_duplicate"].(map[string]any)
	if td == nil || td["id"].(float64) != float64(mine) || td["name"] != "旧的张三" || td["phone"] != "13800007777" || td["current_status"] != "面试中" || td["deleted_at"] == nil {
		t.Fatalf("trash_duplicate: %v", td)
	}
	if id == mine {
		t.Error("a new record, not the old one")
	}

	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "b.txt", txtResume("李四", "138-0000-8888"))
	savedID(t, evs)
	if v := firstEvent(evs, "saved")["trash_duplicate"]; v != nil {
		t.Errorf("a recycle-bin entry of somebody else's is not the uploader's to know about: %v", v)
	}
}

// When the cleaning master fails the upload goes on with the original text; the phone number then comes from the
// text itself, and without one it is the placeholder.
func TestUploadStreamGoesOnWhenCleaningFails(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeError, 0)

	file := txtResume("陈某", "138-0000-9999")
	r, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "陈某简历.txt", file)
	st := collapse(stagesOf(evs))
	if strings.Join(st, ",") != "open,text_extracted,clean_init,clean_calling,error,clean_done,saved,done" {
		t.Fatalf("events: %v", st)
	}
	e := firstEvent(evs, "error")
	if e.str("code") != "RECRUIT_AI_CLEAN_FAILED" || strings.Contains(string(r.Body), "fake provider") {
		t.Errorf("error: %v", e)
	}
	id := savedID(t, evs)
	if phoneOf(t, env, id) != "13800009999" {
		t.Errorf("the regular-expression fallback finds the number: %s", phoneOf(t, env, id))
	}
	if cstr(t, env, id, "name") != "陈某简历" || cstr(t, env, id, "resume_text") != strings.TrimSpace(string(file)) || cstr(t, env, id, "base_city") != "未知" ||
		cstr(t, env, id, "work_experience") != "[]" || cstr(t, env, id, "analysis_status") != "analyzing" {
		t.Errorf("without the master: the name is the file's, the text the original, the fields empty: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	// and the fallback still dedups
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "again.txt", file)
	if d := lastEvent(evs); d.stage() != "dedup_error" || d["existing_candidate_id"].(float64) != float64(id) {
		t.Errorf("the fallback number still finds the duplicate: %v", stagesOf(evs))
	}

	// no number anywhere: the placeholder, which never counts as a duplicate
	nophone := []byte("姓名：无号码\n这份简历没有任何联系电话。\n工作经历：2018.03 - 至今 示例科技有限公司 后端工程师，负责订单系统。\n教育经历：本科 示例大学\n")
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "n1.txt", nophone)
	id1 := savedID(t, evs)
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "n2.txt", nophone)
	id2 := savedID(t, evs)
	if phoneOf(t, env, id1) != "未识别" || phoneOf(t, env, id2) != "未识别" {
		t.Errorf("placeholder phones: %s %s", phoneOf(t, env, id1), phoneOf(t, env, id2))
	}
}

// A reply the cleaning master cut off with the token limit is repaired; the cleaned text, which would end in the
// middle, is not stored: the original is.
func TestUploadStreamWithATruncatedCleanReply(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeTruncated, 0)
	file := txtResume("周被截", "138-0000-1212")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", file)
	id := savedID(t, evs)
	if cstr(t, env, id, "resume_text") != strings.TrimSpace(string(file)) {
		t.Errorf("the stored text must be the complete original, not a cut one: %q", cstr(t, env, id, "resume_text"))
	}
	if phoneOf(t, env, id) != "13800001212" && phoneOf(t, env, id) != "未识别" {
		t.Errorf("phone %s", phoneOf(t, env, id))
	}
}

// The vacancy can disappear while the stream runs; the end is an error event, not a half-saved candidate.
func TestUploadStreamWhenTheVacancyIsDeletedMeanwhile(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindClean {
			env.Exec(t, `DELETE FROM job_vacancies WHERE id = $1`, job)
		}
		return nil
	})
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-1313"))
	wantStreamError(t, evs, "RECRUIT_JOB_NOT_FOUND")
	if countCandidates(t, env) != 0 || len(storedFiles(t, env)) != 0 {
		t.Error("nothing saved, nothing stored")
	}
}

// A client that goes away while the cleaning master works stops the pipeline: no candidate, no file.
func TestUploadStreamStopsWhenTheClientGoes(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeHang, 0)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("job_id", itoa(job))
	part, _ := w.CreateFormFile("file", "a.txt")
	_, _ = part.Write(txtResume("张三", "138-0000-1414"))
	_ = w.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("POST", "/api/candidates/upload-stream", &body).WithContext(ctx)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer mock-dev-token")
	time.AfterFunc(300*time.Millisecond, cancel)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { env.Engine.ServeHTTP(rec, req); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the pipeline did not stop when the client went away")
	}
	if countCandidates(t, env) != 0 || len(storedFiles(t, env)) != 0 {
		t.Errorf("nothing is saved for a client that left: %d candidates, files %v", countCandidates(t, env), storedFiles(t, env))
	}
	if strings.Contains(rec.Body.String(), `"stage":"saved"`) || strings.Contains(rec.Body.String(), "clean_done") {
		t.Errorf("no result after the client left: %s", rec.Body.String())
	}
}

// The uploader's own choice of channel wins over the model's and the default.
func TestUploadStreamSource(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job), "source": "内推"}, "a.txt", txtResume("张三", "138-0000-1515"))
	if got := cstr(t, env, savedID(t, evs), "source"); got != "内推" {
		t.Errorf("source %q", got)
	}
}

// An administrator (the mock token) uploads like anybody else.
func TestUploadStreamAsAdministrator(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, evs := intakeUpload(t, env, testutil.Admin, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-1616"))
	id := savedID(t, evs)
	if cstr(t, env, id, "created_by_user_id") == "" {
		t.Error("the owner is recorded")
	}
}

// The audit trail records what was done with a resume, and never the resume: the middleware does not read bodies,
// the stream carries only ids. The resume download counts as data leaving the system.
func TestResumeIntakeIsAudited(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	secret := "秘密简历内容-0a1b2c"
	file := []byte("姓名：审计张三\n手机：138-0000-5555\n" + secret + "\n工作经历：2018.03 - 至今 示例科技有限公司 后端工程师，负责订单系统的设计与开发。\n教育经历：本科\n")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", file)
	id := savedID(t, evs)
	env.DrainRecruit(t)
	want(t, env.Do(t, recA, "POST", cpath(id, "/reanalyze"), nil), 200)
	env.DrainRecruit(t)
	want(t, env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil), 200)
	_, evs = streamPost(t, env, recA, id, "/rescore-stream")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("b.txt", "张1", "138-0000-5556"))
	env.Do(t, recA, "GET", "/api/resume/batch-progress/"+task, nil)

	up := auditOne(t, env, `action = 'upload_resume'`)
	if up.Category != "write" || up.Resource != "candidates" || up.Outcome != "success" || s(up.UserID) != "t-rec-a" || up.Method != "POST" {
		t.Errorf("upload: %+v", up)
	}
	if got := auditRows(t, env, `action = 'reanalyze'`); len(got) != 1 || got[0].Category != "write" {
		t.Errorf("reanalyze: %+v", got)
	}
	if got := auditRows(t, env, `action = 'rescore'`); len(got) != 1 {
		t.Errorf("rescore: %+v", got)
	}
	if got := auditRows(t, env, `action = 'batch_upload'`); len(got) != 1 || got[0].Resource != "resume" {
		t.Errorf("batch: %+v", got)
	}
	dl := auditOne(t, env, `route = '/api/candidates/:id/resume-file'`)
	if dl.Category != "export" || dl.Action != "download" || s(dl.ResourceID) != itoa(id) {
		t.Errorf("download: %+v", dl)
	}
	if got := auditRows(t, env, `route = '/api/resume/batch-progress/:task_id'`); len(got) != 0 {
		t.Errorf("the polled progress is not recorded: %d rows", len(got))
	}
	for _, r := range auditRows(t, env, "") {
		if strings.Contains(r.Text, secret) || strings.Contains(r.Text, "138-0000-5555") || strings.Contains(r.Text, "13800005555") {
			t.Fatalf("an audit row holds resume content: %s", r.Text)
		}
	}
}

// Internal errors during intake never reach the client: the stream says SAVE_FAILED and nothing is left behind.
func TestIntakeSaveFailuresAreCoded(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, recA, job, "张三", "138-0000-5601")
	files := len(storedFiles(t, env))
	secret := "relation \"secret_table\" does not exist"
	failNextWrite(t, env, "candidates", secret)

	r, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "n.txt", txtResume("李四", "138-0000-5602"))
	wantStreamError(t, evs, "RECRUIT_SAVE_FAILED")
	noLeak(t, r, secret, "secret_table", "pq:", "SQLSTATE")
	if len(storedFiles(t, env)) != files {
		t.Errorf("the file of the failed upload must not stay: %v", storedFiles(t, env))
	}
	r, evs = reupload(t, env, recA, id, "n2.txt", txtResume("张三", "138-0000-5601"))
	wantStreamError(t, evs, "RECRUIT_SAVE_FAILED")
	noLeak(t, r, secret, "secret_table", "SQLSTATE")
	if len(storedFiles(t, env)) != files {
		t.Errorf("the file of the failed re-upload must not stay: %v", storedFiles(t, env))
	}
	r, evs = streamPost(t, env, recA, id, "/rescore-stream")
	wantStreamError(t, evs, "RECRUIT_SAVE_FAILED")
	noLeak(t, r, secret, "secret_table", "SQLSTATE")
	r, evs = streamPost(t, env, recA, id, "/parse-structure-stream")
	wantStreamError(t, evs, "RECRUIT_SAVE_FAILED")
	noLeak(t, r, secret, "secret_table", "SQLSTATE")
	noLeak(t, env.Do(t, recA, "POST", cpath(id, "/reanalyze"), nil), secret, "SQLSTATE")
}

// The list and the detail carry what the screens need of the intake.
func TestCandidateListAndDetailCarryTheIntakeFields(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	done := uploadedAndScored(t, env, recA, job, "张三", "138-0000-5701")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "waiting.txt", txtResume("李四", "138-0000-5702"))
	waiting := savedID(t, evs)
	hand := newCandidate(t, env, recA, "手工", "13800005703", nil)
	env.Exec(t, `UPDATE candidates SET analysis_status = 'failed', analysis_error = 'RECRUIT_AI_FAILED' WHERE id = $1`, hand)

	for _, q := range []string{"", "?light=true"} {
		var page struct {
			Items []map[string]any `json:"items"`
		}
		r := env.Do(t, recA, "GET", "/api/candidates"+q, nil)
		want(t, r, 200)
		r.Decode(t, &page)
		byID := map[int]map[string]any{}
		for _, it := range page.Items {
			byID[int(it["id"].(float64))] = it
		}
		if it := byID[done]; it["has_resume_file"] != true || it["resume_file_name"] != "张三.txt" || it["analysis_started_at"] == nil || it["analysis_error"] != nil || it["analysis_status"] != "done" {
			t.Errorf("%s done: %v", q, it)
		}
		if it := byID[waiting]; it["analysis_status"] != "analyzing" || it["analysis_started_at"] == nil || it["has_resume_file"] != true {
			t.Errorf("%s waiting: %v", q, it)
		}
		if it := byID[hand]; it["has_resume_file"] != false || it["resume_file_name"] != nil || it["analysis_error"] != "RECRUIT_AI_FAILED" || it["analysis_started_at"] != nil {
			t.Errorf("%s by hand: %v", q, it)
		}
	}
	d := env.Do(t, recA, "GET", cpath(done, ""), nil).Map(t)
	if d["skill_assessment"] == nil || len(d["skill_assessment"].([]any)) != 2 || d["has_resume_file"] != true {
		t.Errorf("detail: %v", d["skill_assessment"])
	}
	// the recycle bin lists them too
	want(t, env.Do(t, recA, "DELETE", cpath(done, ""), nil), 204)
	var trash struct {
		Items []map[string]any `json:"items"`
	}
	r := env.Do(t, recA, "GET", "/api/candidates/trash", nil)
	r.Decode(t, &trash)
	if len(trash.Items) != 1 || trash.Items[0]["has_resume_file"] != true {
		t.Errorf("trash: %v", trash.Items)
	}
}

// A body that announces no length (chunked) is cut at the limit while it is read: the same 413 as one that announces
// a size over it.
func TestUploadStreamBodyOverTheLimitWithoutAContentLength(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("job_id", itoa(job))
	part, _ := w.CreateFormFile("file", "big.txt")
	_, _ = part.Write(bytes.Repeat([]byte("a"), resumetext.MaxFileBytes+resumetext.BodySlack+1024))
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/candidates/upload-stream", io.NopCloser(&body))
	req.ContentLength = -1
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer mock-dev-token")
	rec := httptest.NewRecorder()
	env.Engine.ServeHTTP(rec, req)
	r := &testutil.Resp{Status: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
	wantCoded(t, r, 413, "RECRUIT_FILE_TOO_LARGE", map[string]any{"max_mb": float64(20)})
	if countCandidates(t, env) != 0 || len(storedFiles(t, env)) != 0 {
		t.Error("nothing saved")
	}
}
