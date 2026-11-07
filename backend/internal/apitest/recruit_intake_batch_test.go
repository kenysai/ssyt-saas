//go:build integration

package apitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

type batchLog struct {
	At     time.Time      `json:"at"`
	Level  string         `json:"level"`
	Key    string         `json:"key"`
	Params map[string]any `json:"params"`
}

type batchResult struct {
	CandidateID     int      `json:"candidate_id"`
	Name            string   `json:"name"`
	Phone           string   `json:"phone"`
	Score           int      `json:"score"`
	Advantages      []string `json:"advantages"`
	JobTitle        *string  `json:"job_title"`
	ArchiveHitCount int      `json:"archive_hit_count"`
}

type batchView struct {
	TaskID        string        `json:"task_id"`
	Status        string        `json:"status"`
	Total         int           `json:"total"`
	Done          int           `json:"done"`
	SuccessCount  int           `json:"success_count"`
	DupCount      int           `json:"dup_count"`
	FailCount     int           `json:"fail_count"`
	CurrentFile   string        `json:"current_file"`
	Logs          []batchLog    `json:"logs"`
	TopCandidates []batchResult `json:"top_candidates"`
	Operator      string        `json:"operator"`
}

func resumeFile(name, person, phone string) testutil.FormFile {
	return testutil.FormFile{Field: "files", Name: name, Data: txtResume(person, phone)}
}

func batchStart(t *testing.T, env *testutil.Env, who testutil.Identity, fields map[string]string, files ...testutil.FormFile) (*testutil.Resp, string) {
	t.Helper()
	r := env.DoMultipart(t, who, "POST", "/api/resume/batch-upload", fields, files...)
	if r.Status != 201 {
		return r, ""
	}
	return r, r.Map(t)["task_id"].(string)
}

func batchStatus(t *testing.T, env *testutil.Env, who testutil.Identity, task string) batchView {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/resume/batch-progress/"+task, nil)
	want(t, r, 200)
	var v batchView
	r.Decode(t, &v)
	return v
}

func (v batchView) keys() []string {
	out := make([]string, len(v.Logs))
	for i, l := range v.Logs {
		out[i] = l.Key
	}
	return out
}

func (v batchView) logWith(key string) *batchLog {
	for i := range v.Logs {
		if v.Logs[i].Key == key {
			return &v.Logs[i]
		}
	}
	return nil
}

// fileRows reads the files of a task: filename, status, error code, candidate id (0 for none), in upload order.
func fileRows(t *testing.T, env *testutil.Env, task string) [][4]string {
	t.Helper()
	rows, err := env.Pool.Query(t.Context(), `SELECT filename, status, COALESCE(error_code,''), COALESCE(candidate_id::text,'') FROM resume_import_task_files WHERE task_id = $1 ORDER BY seq`, task)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][4]string
	for rows.Next() {
		var r [4]string
		if err := rows.Scan(&r[0], &r[1], &r[2], &r[3]); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// scoreByName makes the analysis master score a candidate by the number in its name ("张1" gets 61, "张2" gets 62).
func scoreByName(env *testutil.Env) {
	re := regexp.MustCompile(`姓名：\S*?(\d+)`)
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind != fakeai.KindAnalyze {
			return nil
		}
		if m := re.FindStringSubmatch(r.User); m != nil {
			var n int
			fmt.Sscanf(m[1], "%d", &n)
			return &fakeai.Reply{Content: analyzeReplyWith(60 + n)}
		}
		return nil
	})
}

// The main path: files are stored and queued, the worker does them one by one, every file becomes a candidate that is
// scored and owned by the uploader, and the task reports counts, a structured log and the best candidates.
func TestBatchImportIntoAVacancy(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	scoreByName(env)
	files := []testutil.FormFile{resumeFile("r1.txt", "张1", "138-0000-8001"), resumeFile("r2.txt", "张9", "138-0000-8002"), resumeFile("r3.txt", "张5", "138-0000-8003")}

	r, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, files...)
	m := r.Map(t)
	if r.Status != 201 || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(task) || m["total"].(float64) != 3 || m["job_id"].(float64) != float64(job) || m["job_title"] != "后端工程师" || m["to_pool"] != false {
		t.Fatalf("answer: %s", r)
	}
	if len(storedFiles(t, env)) != 3 {
		t.Errorf("the files are stored when the task is made: %v", storedFiles(t, env))
	}
	v := batchStatus(t, env, recA, task)
	if v.Status != "pending" || v.Total != 3 || v.Done != 0 || v.Operator != "Test Recruit A" || len(v.TopCandidates) != 0 || v.CurrentFile != "" {
		t.Errorf("before the worker: %+v", v)
	}
	if env.FakeAI.Count(fakeai.KindClean) != 0 {
		t.Error("nothing is done in the request")
	}

	env.DrainRecruit(t)
	v = batchStatus(t, env, recA, task)
	if v.Status != "done" || v.Done != 3 || v.SuccessCount != 3 || v.DupCount != 0 || v.FailCount != 0 || v.CurrentFile != "" {
		t.Fatalf("after the worker: %+v", v)
	}
	if got := v.keys(); strings.Join(got, ",") != "batch.started,file.processing,file.cleaning,file.analyzing,file.success,file.processing,file.cleaning,file.analyzing,file.success,file.processing,file.cleaning,file.analyzing,file.success,batch.finished" {
		t.Errorf("log: %v", got)
	}
	st := v.Logs[0]
	if st.Level != "info" || st.Params["total"].(float64) != 3 || st.Params["job_title"] != "后端工程师" || st.Params["to_pool"] != false || st.Params["operator"] != "Test Recruit A" || st.At.IsZero() || st.At.Location() != time.UTC {
		t.Errorf("batch.started: %+v", st)
	}
	if p := v.Logs[1]; p.Params["index"].(float64) != 1 || p.Params["total"].(float64) != 3 || p.Params["filename"] != "r1.txt" {
		t.Errorf("file.processing: %+v", p)
	}
	if s := v.Logs[4]; s.Level != "success" || s.Params["name"] != "张1" || s.Params["score"].(float64) != 61 {
		t.Errorf("file.success: %+v", s)
	}
	if f := v.Logs[len(v.Logs)-1]; f.Key != "batch.finished" || f.Params["success"].(float64) != 3 || f.Params["dup"].(float64) != 0 || f.Params["fail"].(float64) != 0 {
		t.Errorf("batch.finished: %+v", f)
	}
	// best first
	if len(v.TopCandidates) != 3 || v.TopCandidates[0].Score != 69 || v.TopCandidates[1].Score != 65 || v.TopCandidates[2].Score != 61 {
		t.Fatalf("top: %+v", v.TopCandidates)
	}
	top := v.TopCandidates[0]
	if top.Name != "张9" || top.Phone != "13800008002" || top.JobTitle == nil || *top.JobTitle != "后端工程师" || len(top.Advantages) != 3 || top.ArchiveHitCount != 0 {
		t.Errorf("result: %+v", top)
	}

	// the candidates
	id := top.CandidateID
	if cstr(t, env, id, "source") != "批量导入" || cstr(t, env, id, "created_by_user_id") != "t-rec-a" || cstr(t, env, id, "job_id") != itoa(job) || cstr(t, env, id, "current_status") != "待审" ||
		cstr(t, env, id, "analysis_status") != "done" || cstr(t, env, id, "ai_match_score") != "69" || cstr(t, env, id, "candidate_scope") != "pipeline" ||
		cstr(t, env, id, "resume_file_name") != "r2.txt" || cstr(t, env, id, "resume_file_key") == "" {
		t.Errorf("row: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if e := events(t, env, id); len(e) != 1 || e[0][0] != "候选人入库" || e[0][1] != "批量导入 · 来自文件 r2.txt" || e[0][4] != "t-rec-a" {
		t.Errorf("timeline: %v", e)
	}
	if !strings.Contains(cstr(t, env, id, "ai_mandatory_check"), "本科以上学历") || !strings.Contains(cstr(t, env, id, "skill_assessment"), "Go") || !strings.Contains(cstr(t, env, id, "work_experience"), "示例科技有限公司") {
		t.Error("the cleaning master's structure and the analysis are stored")
	}
	rows := fileRows(t, env, task)
	if len(rows) != 3 || rows[0][1] != "success" || rows[1][3] != itoa(id) {
		t.Errorf("file rows: %v", rows)
	}
	// every file is the candidate's resume now: downloadable, and kept in the store
	r = env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil)
	want(t, r, 200)
	if !sameBytes(r.Body, files[1].Data) {
		t.Error("the download is the uploaded file")
	}
	if len(storedFiles(t, env)) != 3 {
		t.Errorf("%v", storedFiles(t, env))
	}
	if env.FakeAI.Count(fakeai.KindClean) != 3 || env.FakeAI.Count(fakeai.KindAnalyze) != 3 {
		t.Errorf("clean %d analyze %d", env.FakeAI.Count(fakeai.KindClean), env.FakeAI.Count(fakeai.KindAnalyze))
	}
	// nothing is left for the queue
	before := len(env.FakeAI.Calls())
	env.DrainRecruit(t)
	if len(env.FakeAI.Calls()) != before {
		t.Error("a finished task is not worked on again")
	}
}

func TestBatchTopFiveBestFirst(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	scoreByName(env)
	var files []testutil.FormFile
	for i := 1; i <= 7; i++ {
		files = append(files, resumeFile(fmt.Sprintf("r%d.txt", i), fmt.Sprintf("张%d", i*3%10), fmt.Sprintf("138-0000-81%02d", i)))
	}
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, files...)
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.SuccessCount != 7 || len(v.TopCandidates) != 5 {
		t.Fatalf("%+v", v)
	}
	for i := 1; i < len(v.TopCandidates); i++ {
		if v.TopCandidates[i].Score > v.TopCandidates[i-1].Score {
			t.Errorf("not best first: %+v", v.TopCandidates)
		}
	}
	if v.TopCandidates[0].Score != 69 { // 张9 (i=3 -> 9)
		t.Errorf("top: %+v", v.TopCandidates[0])
	}
}

// The whole batch into the talent pool: no vacancy, no analysis.
func TestBatchImportIntoThePool(t *testing.T) {
	env := testutil.New(t)
	intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, recA, map[string]string{"to_pool": "true", "reserve_reason": "暂无岗位", "reserve_direction": "前端"},
		resumeFile("a.txt", "张1", "138-0000-8201"), resumeFile("b.txt", "张2", "138-0000-8202"))
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.Status != "done" || v.SuccessCount != 2 {
		t.Fatalf("%+v", v)
	}
	for _, k := range v.keys() {
		if k == "file.analyzing" {
			t.Error("no analysis for the pool")
		}
	}
	if v.logWith("file.pool_skip_analysis") == nil || v.Logs[0].Params["to_pool"] != true || v.Logs[0].Params["job_title"] != nil {
		t.Errorf("log: %v", v.keys())
	}
	id := v.TopCandidates[0].CandidateID
	if v.TopCandidates[0].JobTitle != nil {
		t.Errorf("a pool result names no vacancy: %v", v.TopCandidates[0].JobTitle)
	}
	if cstr(t, env, id, "candidate_scope") != "pool" || cstr(t, env, id, "job_id") != "" || cstr(t, env, id, "reserve_reason") != "暂无岗位" || cstr(t, env, id, "reserve_direction") != "前端" ||
		cstr(t, env, id, "reserved_at") == "" || cstr(t, env, id, "reserved_by_user_id") != "t-rec-a" || cstr(t, env, id, "analysis_status") != "none" || cstr(t, env, id, "ai_match_score") != "0" {
		t.Errorf("%s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if e := events(t, env, id); e[0][1] != "批量导入 · 来自文件 a.txt· 直接存入储备人才库" && e[0][1] != "批量导入 · 来自文件 b.txt· 直接存入储备人才库" {
		t.Errorf("timeline: %v", e)
	}
	if env.FakeAI.Count(fakeai.KindAnalyze) != 0 || env.FakeAI.Count(fakeai.KindClean) != 2 {
		t.Errorf("only the cleaning ran: clean %d analyze %d", env.FakeAI.Count(fakeai.KindClean), env.FakeAI.Count(fakeai.KindAnalyze))
	}
}

// What is wrong with the request is refused before anything is stored.
func TestBatchUploadIsRefusedBeforeItStarts(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	jobF := map[string]string{"job_id": itoa(job)}
	one := resumeFile("a.txt", "张1", "138-0000-8301")
	empty := testutil.FormFile{Field: "files", Name: "empty.txt"}

	wantErr(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", jobF), 400, "RECRUIT_FILE_REQUIRED")
	wantErr(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", jobF, empty, empty), 400, "RECRUIT_BATCH_EMPTY")
	wantErr(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", nil, one), 400, "RECRUIT_JOB_OR_POOL_REQUIRED")
	wantCoded(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", map[string]string{"job_id": "999999"}, one), 400, "RECRUIT_FIELD_INVALID", map[string]any{"field": "job_id"})
	wantCoded(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", map[string]string{"to_pool": "x"}, one), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "to_pool"})
	wantCoded(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", map[string]string{"to_pool": "true", "reserve_reason": strings.Repeat("因", 65)}, one), 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "reserve_reason", "max": float64(64)})
	wantErr(t, env.DoRaw(t, recA, "POST", "/api/resume/batch-upload", "multipart/form-data; boundary=x", []byte("junk")), 400, "REQUEST_BODY_INVALID")
	var many []testutil.FormFile
	for i := 0; i < 101; i++ {
		many = append(many, testutil.FormFile{Field: "files", Name: fmt.Sprintf("f%d.txt", i), Data: []byte("x")})
	}
	wantCoded(t, env.DoMultipart(t, recA, "POST", "/api/resume/batch-upload", jobF, many...), 400, "RECRUIT_BATCH_TOO_MANY_FILES", map[string]any{"max": float64(100)})
	if r := env.DoMultipart(t, testutil.Anonymous, "POST", "/api/resume/batch-upload", jobF, one); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	if r := env.DoMultipart(t, recView, "POST", "/api/resume/batch-upload", jobF, one); r.Status != 403 {
		t.Errorf("view only: %s", r)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM resume_import_tasks`); n != 0 || len(storedFiles(t, env)) != 0 {
		t.Errorf("%d tasks, files %v after refused requests", n, storedFiles(t, env))
	}
	// 100 files are fine; an empty one among them is left out
	many[5].Data = nil
	r, _ := batchStart(t, env, recA, jobF, many[:100]...)
	if r.Status != 201 || r.Map(t)["total"].(float64) != 99 {
		t.Errorf("100 files, one of them empty: %s", r)
	}
}

// A task is the business of the person who made it (and of an administrator): for anybody else it does not exist.
func TestBatchProgressBelongsToItsCreator(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-8401"))
	env.DrainRecruit(t)

	want(t, env.Do(t, recA, "GET", "/api/resume/batch-progress/"+task, nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/resume/batch-progress/"+task, nil), 200)
	body := env.Do(t, recB, "GET", "/api/resume/batch-progress/"+task, nil)
	wantErr(t, body, 404, "RECRUIT_BATCH_TASK_NOT_FOUND")
	wantErr(t, env.Do(t, recView, "GET", "/api/resume/batch-progress/"+task, nil), 404, "RECRUIT_BATCH_TASK_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "GET", "/api/resume/batch-progress/"+strings.Repeat("0", 32), nil), 404, "RECRUIT_BATCH_TASK_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "GET", "/api/resume/batch-progress/x'%20OR%201=1", nil), 404, "RECRUIT_BATCH_TASK_NOT_FOUND")
	if r := env.Do(t, noPerm, "GET", "/api/resume/batch-progress/"+task, nil); r.Status != 403 {
		t.Errorf("no permission: %s", r)
	}
	if r := env.Do(t, testutil.Anonymous, "GET", "/api/resume/batch-progress/"+task, nil); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	if strings.Contains(string(body.Body), "张1") || strings.Contains(string(body.Body), "13800008401") {
		t.Error("the refusal tells nothing about the task")
	}
}

// A file whose phone number a live candidate holds is a duplicate, skipped: the first of two in one batch wins, and
// the log names the holder only to somebody who may see it.
func TestBatchDuplicates(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	mine := candidateWithPhone(t, env, "我的旧张三", "13800008501", "t-rec-a")
	theirs := candidateWithPhone(t, env, "别人的机密李四", "13800008502", "t-rec-b")
	binned := candidateWithPhone(t, env, "回收站的王五", "13800008503", "t-rec-a")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, binned)

	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)},
		resumeFile("1.txt", "张1", "138-0000-8504"),
		resumeFile("2-again.txt", "张2", "138-0000-8504"), // the same number again, in the same batch
		resumeFile("3.txt", "张3", "138-0000-8501"),       // held by one of mine
		resumeFile("4.txt", "张4", "138-0000-8502"),       // held by somebody else's
		resumeFile("5.txt", "张5", "138-0000-8503"))       // the holder is in the recycle bin: not a duplicate
	env.DrainRecruit(t)
	r := env.Do(t, recA, "GET", "/api/resume/batch-progress/"+task, nil)
	want(t, r, 200)
	var v batchView
	r.Decode(t, &v)
	if v.Status != "done" || v.Done != 5 || v.SuccessCount != 2 || v.DupCount != 3 || v.FailCount != 0 {
		t.Fatalf("counts: %+v", v)
	}
	rows := fileRows(t, env, task)
	if rows[0][1] != "success" || rows[1][1] != "dup" || rows[2][1] != "dup" || rows[3][1] != "dup" || rows[4][1] != "success" {
		t.Errorf("files: %v", rows)
	}
	var dups []batchLog
	for _, l := range v.Logs {
		if l.Key == "file.duplicate" {
			dups = append(dups, l)
		}
	}
	if len(dups) != 3 || dups[0].Level != "skip" {
		t.Fatalf("duplicate logs: %+v", dups)
	}
	firstSaved := atoiOr(fileRows(t, env, task)[0][3])
	if dups[0].Params["name"] != "张1" || dups[0].Params["phone"] != "13800008504" || int(dups[0].Params["id"].(float64)) != firstSaved {
		t.Errorf("the second file of a number names the first: %+v (the first became candidate %d)", dups[0], firstSaved)
	}
	if dups[1].Params["name"] != "我的旧张三" || int(dups[1].Params["id"].(float64)) != mine {
		t.Errorf("a holder the uploader may see is named: %+v", dups[1])
	}
	if _, has := dups[2].Params["name"]; has || dups[2].Params["phone"] != "13800008502" {
		t.Errorf("the holder out of the uploader's scope is not named: %+v", dups[2])
	}
	for _, leak := range []string{"别人的机密李四", `"id":` + itoa(theirs) + `}`, "t-rec-b"} {
		if strings.Contains(string(r.Body), leak) {
			t.Errorf("the progress leaks %q about a candidate the uploader may not see", leak)
		}
	}
	tr := v.logWith("file.trash_duplicate")
	if tr == nil || tr.Params["name"] != "回收站的王五" || int(tr.Params["id"].(float64)) != binned || tr.Level != "warn" {
		t.Errorf("the recycle bin entry is mentioned: %+v", tr)
	}
	// one candidate per number, and the new ones
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE deleted_at IS NULL`); n != 4 {
		t.Errorf("%d live candidates", n)
	}
	// the duplicates' files stay until the task is cleaned up; only the two saved ones are candidates' resumes
	if got := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE resume_file_key IS NOT NULL`); got != 2 {
		t.Errorf("%d candidates with a file", got)
	}
}

// A recycle bin entry is mentioned in a batch log only to somebody whose owner scope contains it, exactly as the
// recycle bin itself (GET /api/candidates/trash) shows it: another own-scope user's trash is not mentioned at all.
func TestBatchTrashDuplicateFollowsTheOwnerScope(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	binned := candidateWithPhone(t, env, "回收站的赵六", "13800008701", "t-rec-a")
	binnedToo := candidateWithPhone(t, env, "回收站的孙八", "13800008703", "t-rec-a")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id IN ($1, $2)`, binned, binnedToo)

	// each number is imported by one user only (a second import of a number would be a duplicate of the first)
	_, taskA := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-8701"))
	_, taskB := batchStart(t, env, recB, map[string]string{"job_id": itoa(job)}, resumeFile("b.txt", "张2", "138-0000-8703"))
	env.DrainRecruit(t)

	if tr := batchStatus(t, env, recA, taskA).logWith("file.trash_duplicate"); tr == nil || tr.Params["name"] != "回收站的赵六" || int(tr.Params["id"].(float64)) != binned {
		t.Errorf("the owner's own recycle bin entry is mentioned: %+v", tr)
	}
	r := env.Do(t, recB, "GET", "/api/resume/batch-progress/"+taskB, nil)
	want(t, r, 200)
	var vb batchView
	r.Decode(t, &vb)
	if l := vb.logWith("file.trash_duplicate"); l != nil {
		t.Errorf("another own-scope user's recycle bin entry is not mentioned: %+v", l)
	}
	for _, leak := range []string{"回收站的孙八", "t-rec-a"} {
		if strings.Contains(string(r.Body), leak) {
			t.Errorf("the progress leaks %q", leak)
		}
	}
}

// Department scope: a colleague's recycle bin entry is in the same scope the recycle bin lists, so the batch log
// may name it; a user of another department gets nothing. (Same visibility as GET /api/candidates/trash.)
func TestBatchTrashDuplicateInDepartmentScope(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	d1, d2 := env.Department(t, "T-D1", 0), env.Department(t, "T-D2", 0)
	env.CreateUser(t, "t-dept-a", env.Employee(t, "A", d1), "t_rec_dept")
	b := env.CreateUser(t, "t-dept-b", env.Employee(t, "B", d1), "t_rec_dept")
	c := env.CreateUser(t, "t-dept-c", env.Employee(t, "C", d2), "t_rec_dept")
	binned := candidateWithPhone(t, env, "回收站的钱七", "13800008702", "t-dept-a")
	binnedToo := candidateWithPhone(t, env, "回收站的周九", "13800008704", "t-dept-a")
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id IN ($1, $2)`, binned, binnedToo)

	trashed := func(who testutil.Identity) bool {
		r := env.Do(t, who, "GET", "/api/candidates/trash", nil)
		want(t, r, 200)
		return strings.Contains(string(r.Body), "回收站的钱七") || strings.Contains(string(r.Body), "回收站的周九")
	}
	if !trashed(b) || trashed(c) {
		t.Fatalf("premise: the colleague sees the entry in the recycle bin, the other department does not")
	}
	_, taskB := batchStart(t, env, b, map[string]string{"job_id": itoa(job)}, resumeFile("b.txt", "张2", "138-0000-8702"))
	_, taskC := batchStart(t, env, c, map[string]string{"job_id": itoa(job)}, resumeFile("c.txt", "张3", "138-0000-8704"))
	env.DrainRecruit(t)
	if tr := batchStatus(t, env, b, taskB).logWith("file.trash_duplicate"); tr == nil || tr.Params["name"] != "回收站的钱七" {
		t.Errorf("the colleague's entry is in B's scope and named like the recycle bin does: %+v", tr)
	}
	if l := batchStatus(t, env, c, taskC).logWith("file.trash_duplicate"); l != nil {
		t.Errorf("another department's entry is not mentioned: %+v", l)
	}
}

// Two files with the same number hit the unique index together: the loser is a duplicate, not a failure.
func TestBatchTreatsAUniqueIndexRaceAsADuplicate(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	gate := newRaceGate(t, env, "13800008601")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-8601"))
	done := make(chan error, 1)
	go func() { done <- env.RecruitWorker.Drain(t.Context()) }()
	gate.waitBlocked()
	winner := candidateWithPhone(t, env, "抢先者", "13800008601", "t-rec-a")
	gate.release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	v := batchStatus(t, env, recA, task)
	if v.Status != "done" || v.DupCount != 1 || v.SuccessCount != 0 || v.FailCount != 0 {
		t.Fatalf("%+v", v)
	}
	if l := v.logWith("file.duplicate"); l == nil || l.Params["name"] != "抢先者" || int(l.Params["id"].(float64)) != winner {
		t.Errorf("log: %v", v.keys())
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE phone = '13800008601'`); n != 1 {
		t.Errorf("one holder of the number: %d", n)
	}
}

// What cannot become a candidate is a failed file with a code, the others are not held up, and nothing wrong is
// stored as a candidate.
func TestBatchFileFailures(t *testing.T) {
	env := testutil.New(t)
	// This case requires an unreadable scan even on hosts with PDF rendering tools.
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind == fakeai.KindVision {
			return &fakeai.Reply{Content: "抱歉，我无法识别这张图片。"}
		}
		return nil
	})
	job := intakeJob(t, env, "后端工程师")
	scan, err := readFixture("scanned-image-only.pdf")
	if err != nil {
		t.Fatal(err)
	}
	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00"), make([]byte, 600)...)
	big := bytes.Repeat([]byte("a"), 20*1024*1024+1)
	nophone := []byte("姓名：无号码\n这份简历没有联系电话。\n工作经历：2018.03 - 至今 示例科技有限公司 后端工程师，负责订单系统的设计与开发。\n教育经历：本科 示例大学\n")
	f := func(name string, data []byte) testutil.FormFile {
		return testutil.FormFile{Field: "files", Name: name, Data: data}
	}

	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)},
		resumeFile("ok1.txt", "张1", "138-0000-8701"),
		f("short.txt", []byte("太短的简历内容")),
		f("scan.pdf", scan),
		f("nophone.txt", nophone),
		f("renamed.pdf", exe),
		f("big.txt", big),
		resumeFile("ok2.txt", "张2", "138-0000-8702"))
	if rows := fileRows(t, env, task); rows[4][1] != "failed" || rows[4][2] != "RECRUIT_FILE_TYPE_UNSUPPORTED" || rows[5][2] != "RECRUIT_FILE_TOO_LARGE" {
		t.Fatalf("what the intake cannot take is failed at once: %v", rows)
	}
	if got := len(storedFiles(t, env)); got != 5 {
		t.Errorf("only the five files that can be worked on are stored: %v", storedFiles(t, env))
	}
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.Status != "done" || v.Total != 7 || v.Done != 7 || v.SuccessCount != 2 || v.FailCount != 5 || v.DupCount != 0 {
		t.Fatalf("%+v", v)
	}
	rows := fileRows(t, env, task)
	for i, want := range []struct{ status, code string }{{"success", ""}, {"failed", "RECRUIT_RESUME_TEXT_TOO_SHORT"}, {"failed", "RECRUIT_RESUME_UNREADABLE"},
		{"failed", "RECRUIT_PHONE_NOT_FOUND"}, {"failed", "RECRUIT_FILE_TYPE_UNSUPPORTED"}, {"failed", "RECRUIT_FILE_TOO_LARGE"}, {"success", ""}} {
		if rows[i][1] != want.status || rows[i][2] != want.code {
			t.Errorf("file %s: %v, want %v", rows[i][0], rows[i][1:3], want)
		}
	}
	var failed []batchLog
	for _, l := range v.Logs {
		if l.Key == "file.failed" || l.Key == "file.no_phone" || l.Key == "file.too_short" {
			failed = append(failed, l)
		}
	}
	if len(failed) < 5 || v.logWith("file.failed").Params["code"] == nil {
		t.Errorf("each failure is logged with its code: %+v", failed)
	}
	if n := countCandidates(t, env); n != 2 {
		t.Errorf("only the good files are candidates: %d", n)
	}
	// a file that fails with an error text must not put it in the log
	if strings.Contains(string(env.Do(t, recA, "GET", "/api/resume/batch-progress/"+task, nil).Body), "panic") {
		t.Error("no internals in the log")
	}
}

// When the cleaning master fails for a file the number still comes from the text, and the candidate is saved with
// what the text gave; an analysis that fails saves the candidate with a failed analysis (retryable from the detail).
func TestBatchWhenTheAIFails(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeError, 0)
	env.FakeAI.SetMode(fakeai.KindAnalyze, fakeai.ModeError, 0)
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("陈某.txt", "陈某", "138-0000-8801"))
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.SuccessCount != 1 || v.FailCount != 0 {
		t.Fatalf("%+v", v)
	}
	id := v.TopCandidates[0].CandidateID
	if phoneOf(t, env, id) != "13800008801" || cstr(t, env, id, "name") != "陈某" {
		t.Errorf("the number comes from the text, the name from the file: %s %s", phoneOf(t, env, id), cstr(t, env, id, "name"))
	}
	if cstr(t, env, id, "analysis_status") != "failed" || cstr(t, env, id, "analysis_error") != "RECRUIT_AI_FAILED" || cstr(t, env, id, "ai_match_score") != "0" {
		t.Errorf("%s", analysisState(t, env, id))
	}
	e := events(t, env, id)
	if len(e) != 2 || e[1][1] != failedNote || e[1][4] != "" {
		t.Errorf("the system note: %v", e)
	}
	if v.logWith("file.clean_fallback") == nil || v.logWith("file.analysis_failed") == nil {
		t.Errorf("log: %v", v.keys())
	}
	// and it can be retried
	env.FakeAI.Reset()
	want(t, env.Do(t, recA, "POST", cpath(id, "/reanalyze"), nil), 200)
	env.DrainRecruit(t)
	if cstr(t, env, id, "analysis_status") != "done" {
		t.Errorf("%s", analysisState(t, env, id))
	}
}

// A hit in the historical library does not stop a batch (nobody is there to decide): the candidate is saved with the
// hit in the log and on its timeline.
func TestBatchArchiveHitIsNotedNotBlocked(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	archiveRecord(t, env, "13800008901", "历史张三", "2022-01-01")
	archiveRecord(t, env, "13800008901", "历史张三", "2023-01-01")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-8901"))
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.SuccessCount != 1 {
		t.Fatalf("%+v", v)
	}
	if l := v.logWith("file.archive_hit"); l == nil || l.Level != "warn" || l.Params["count"].(float64) != 2 {
		t.Errorf("log: %v", v.keys())
	}
	res := v.TopCandidates[0]
	if res.ArchiveHitCount != 2 {
		t.Errorf("result: %+v", res)
	}
	if e := events(t, env, res.CandidateID); e[0][1] != "批量导入 · 来自文件 a.txt · ⚠ 命中历史简历库（2 条历史记录，请复核）" {
		t.Errorf("timeline: %v", e)
	}
}

// A DOCX goes through a batch with no converter; a .doc that cannot be read is a failed file.
func TestBatchDocuments(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	docx, err := readFixture("resume-single-column.docx")
	if err != nil {
		t.Fatal(err)
	}
	doc := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 600)...)
	doc = append(doc, []byte("W\x00o\x00r\x00d\x00D\x00o\x00c\x00u\x00m\x00e\x00n\x00t\x00")...)
	doc = append(doc, make([]byte, 600)...)
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)},
		testutil.FormFile{Field: "files", Name: "候选人.docx", Data: docx}, testutil.FormFile{Field: "files", Name: "old.doc", Data: doc})
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	rows := fileRows(t, env, task)
	if v.SuccessCount != 1 || v.FailCount != 1 || rows[0][1] != "success" || rows[1][2] != "RECRUIT_DOC_CONVERSION_FAILED" {
		t.Errorf("%+v %v", v, rows)
	}
}

// The log keeps at most 500 lines: past that the oldest go, down to the last 400, in the one statement that adds to
// it; the progress answer shows the last 80.
func TestBatchLogIsCapped(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-9001"))
	var seed []map[string]any
	for i := 0; i < 499; i++ {
		seed = append(seed, map[string]any{"at": "2026-01-01T00:00:00Z", "level": "info", "key": "seed", "params": map[string]any{"n": i}})
	}
	raw, _ := json.Marshal(seed)
	env.Exec(t, `UPDATE resume_import_tasks SET logs = $2::jsonb WHERE task_id = $1`, task, string(raw))
	env.DrainRecruit(t)

	var n int
	var firstN float64
	if err := env.Pool.QueryRow(t.Context(), `SELECT jsonb_array_length(logs), COALESCE((logs->0->'params'->>'n')::float, -1) FROM resume_import_tasks WHERE task_id = $1`, task).Scan(&n, &firstN); err != nil {
		t.Fatal(err)
	}
	if n < 400 || n > 410 || firstN < 90 {
		t.Errorf("after the cap: %d entries starting at seed %v", n, firstN)
	}
	v := batchStatus(t, env, recA, task)
	if len(v.Logs) != 80 || v.Logs[len(v.Logs)-1].Key != "batch.finished" || v.Status != "done" {
		t.Errorf("the answer shows the last 80: %d, last %s", len(v.Logs), v.Logs[len(v.Logs)-1].Key)
	}
}

func atoiOr(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func readFixture(name string) ([]byte, error) {
	return os.ReadFile("../pkg/resumetext/testdata/golden/" + name)
}

// The files of one task go one at a time, in the order they were uploaded, however many workers there are.
func TestBatchFilesOfATaskAreWorkedInOrderOneAtATime(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	var files []testutil.FormFile
	for i := 1; i <= 6; i++ {
		files = append(files, resumeFile(fmt.Sprintf("r%d.txt", i), fmt.Sprintf("张%d", i), fmt.Sprintf("138-0000-92%02d", i)))
	}
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, files...)
	var inFlight, maxInFlight atomic.Int32
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind != fakeai.KindAnalyze {
			return nil
		}
		n := inFlight.Add(1)
		for {
			m := maxInFlight.Load()
			if n <= m || maxInFlight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(80 * time.Millisecond)
		inFlight.Add(-1)
		return nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := env.RecruitWorker.Drain(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if maxInFlight.Load() != 1 {
		t.Errorf("%d files of one task were analysed at the same time", maxInFlight.Load())
	}
	v := batchStatus(t, env, recA, task)
	if v.SuccessCount != 6 || v.Status != "done" {
		t.Fatalf("%+v", v)
	}
	prev := 0.0
	for _, l := range v.Logs {
		if l.Key == "file.processing" {
			idx := l.Params["index"].(float64)
			if idx != prev+1 {
				t.Errorf("file %v was worked on after file %v", idx, prev)
			}
			prev = idx
		}
	}
	if prev != 6 {
		t.Errorf("last index %v", prev)
	}
}

// Tasks do not wait for each other: two people's batches are worked on together.
func TestBatchTasksOfDifferentPeopleRunTogether(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, a := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a1.txt", "张1", "138-0000-9301"), resumeFile("a2.txt", "张2", "138-0000-9302"))
	_, b := batchStart(t, env, recB, map[string]string{"job_id": itoa(job)}, resumeFile("b1.txt", "张3", "138-0000-9303"), resumeFile("b2.txt", "张4", "138-0000-9304"))
	var inFlight, maxInFlight atomic.Int32
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind != fakeai.KindAnalyze {
			return nil
		}
		n := inFlight.Add(1)
		for {
			m := maxInFlight.Load()
			if n <= m || maxInFlight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
		inFlight.Add(-1)
		return nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := env.RecruitWorker.Drain(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if maxInFlight.Load() != 2 {
		t.Errorf("two tasks should be worked on at once, saw at most %d", maxInFlight.Load())
	}
	for who, task := range map[testutil.Identity]string{recA: a, recB: b} {
		if v := batchStatus(t, env, who, task); v.SuccessCount != 2 || v.Status != "done" {
			t.Errorf("%+v", v)
		}
	}
	// each person's candidates are theirs
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates WHERE created_by_user_id = 't-rec-b'`); n != 2 {
		t.Errorf("recB owns %d", n)
	}
}

// A file whose worker died is taken again after its lease runs out; one still held is left alone; one that keeps
// crashing is failed after three claims.
func TestBatchFileLeases(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)},
		resumeFile("held.txt", "张1", "138-0000-9401"), resumeFile("next.txt", "张2", "138-0000-9402"))
	env.Exec(t, `UPDATE resume_import_task_files SET status = 'running', lease_until = now() + interval '5 minutes', attempts = 1 WHERE task_id = $1 AND seq = 1`, task)

	env.DrainRecruit(t)
	if v := batchStatus(t, env, recA, task); v.Done != 0 || v.Status != "pending" || len(env.FakeAI.Calls()) != 0 {
		t.Fatalf("a held file blocks its task, which goes in order: %+v", v)
	}
	// the worker that held it died: the lease runs out
	env.Exec(t, `UPDATE resume_import_task_files SET lease_until = now() - interval '1 second' WHERE task_id = $1 AND seq = 1`, task)
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.Status != "done" || v.SuccessCount != 2 {
		t.Fatalf("%+v", v)
	}
	if env.QueryInt(t, `SELECT attempts FROM resume_import_task_files WHERE task_id = $1 AND seq = 1`, task) != 2 {
		t.Error("the second claim counts")
	}

	// a poison file: claimed three times, never finished
	_, task2 := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("poison.txt", "张3", "138-0000-9403"), resumeFile("after.txt", "张4", "138-0000-9404"))
	env.Exec(t, `UPDATE resume_import_task_files SET status = 'running', lease_until = now() - interval '1 minute', attempts = 3 WHERE task_id = $1 AND seq = 1`, task2)
	env.DrainRecruit(t)
	v = batchStatus(t, env, recA, task2)
	rows := fileRows(t, env, task2)
	if v.Status != "done" || v.FailCount != 1 || v.SuccessCount != 1 || rows[0][1] != "failed" || rows[0][2] != "RECRUIT_AI_FAILED" || rows[1][1] != "success" {
		t.Errorf("%+v %v", v, rows)
	}
}

// A worker whose lease ran out while it was still working must not save its result: the worker that took the file
// over owns it, even if the first one finishes sooner.
func TestBatchFileOfALostLeaseIsDiscarded(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-9501"))
	var calls atomic.Int32
	env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
		if r.Kind != fakeai.KindAnalyze {
			return nil
		}
		if calls.Add(1) == 1 { // the first worker: quick enough to finish while the second is still at it, and wrong
			return &fakeai.Reply{Content: analyzeReplyWith(11), Delay: 1000 * time.Millisecond}
		}
		return &fakeai.Reply{Content: analyzeReplyWith(78), Delay: 2000 * time.Millisecond}
	})
	first := make(chan error, 1)
	go func() { first <- env.RecruitWorker.Drain(t.Context()) }()
	eventually(t, "the first worker to be in the analysis", func() bool { return calls.Load() == 1 })
	env.Exec(t, `UPDATE resume_import_task_files SET lease_until = now() - interval '1 second' WHERE task_id = $1`, task)
	env.DrainRecruit(t) // the second worker takes the file over; the first finishes while it is still working
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("two workers did the file: %d analysis calls", calls.Load())
	}
	v := batchStatus(t, env, recA, task)
	if v.Status != "done" || v.SuccessCount != 1 || v.DupCount != 0 || v.FailCount != 0 || v.Done != 1 || countCandidates(t, env) != 1 {
		t.Fatalf("exactly one candidate, counted once: %+v, %d candidates", v, countCandidates(t, env))
	}
	if v.TopCandidates[0].Score != 78 {
		t.Errorf("the result of the worker that lost the claim (11) was stored: %+v", v.TopCandidates[0])
	}
	if n := env.QueryInt(t, `SELECT jsonb_array_length(results) FROM resume_import_tasks WHERE task_id = $1`, task); n != 1 {
		t.Errorf("one result: %d", n)
	}
}

// Old finished tasks are removed when a new one is made, with the files nobody refers to; a candidate's resume file
// stays, and a task that is not finished stays.
func TestBatchOldTasksAreCleanedUp(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, old := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("ok.txt", "张1", "138-0000-9601"), resumeFile("dup.txt", "张2", "138-0000-9601"),
		testutil.FormFile{Field: "files", Name: "short.txt", Data: []byte("太短的简历内容")})
	env.DrainRecruit(t)
	_, recent := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("r.txt", "张3", "138-0000-9603"))
	env.DrainRecruit(t)
	_, running := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("p.txt", "张4", "138-0000-9604"))
	if len(storedFiles(t, env)) != 5 {
		t.Fatalf("setup: %v", storedFiles(t, env))
	}
	okID := atoiOr(fileRows(t, env, old)[0][3])
	env.Exec(t, `UPDATE resume_import_tasks SET finished_at = now() - interval '2 hours', created_at = now() - interval '2 hours' WHERE task_id = $1`, old)
	env.Exec(t, `UPDATE resume_import_tasks SET created_at = now() - interval '3 hours' WHERE task_id = $1`, running)

	batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("n.txt", "张5", "138-0000-9605"))
	if n := env.QueryInt(t, `SELECT count(*) FROM resume_import_tasks WHERE task_id = $1`, old); n != 0 {
		t.Error("the old finished task is gone")
	}
	if env.QueryInt(t, `SELECT count(*) FROM resume_import_task_files WHERE task_id = $1`, old) != 0 {
		t.Error("with its file rows")
	}
	if env.QueryInt(t, `SELECT count(*) FROM resume_import_tasks WHERE task_id IN ($1, $2)`, recent, running) != 2 {
		t.Error("a recent task and an unfinished one stay")
	}
	// the files: the duplicate's and the failed one's are deleted; the saved candidate's is its resume now
	files := storedFiles(t, env)
	if len(files) != 4 { // r, p, n + the saved candidate's
		t.Errorf("files after the clean-up: %v", files)
	}
	want(t, env.Do(t, recA, "GET", cpath(okID, "/resume-file"), nil), 200)
}

// A candidate deleted for good takes its resume file with it, though a batch task still names the file.
func TestPurgingABatchCandidateDeletesItsFile(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, full, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-9701"))
	env.DrainRecruit(t)
	id := atoiOr(fileRows(t, env, task)[0][3])
	want(t, env.Do(t, full, "DELETE", cpath(id, ""), nil), 204)
	want(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 204)
	if len(storedFiles(t, env)) != 0 {
		t.Errorf("the file stays: %v", storedFiles(t, env))
	}
	rows := fileRows(t, env, task)
	if rows[0][1] != "success" || rows[0][3] != "" {
		t.Errorf("the task's file row remembers it as done, without a candidate: %v", rows)
	}
	// the clean-up of the task finds the file gone and does not mind
	env.Exec(t, `UPDATE resume_import_tasks SET finished_at = now() - interval '2 hours' WHERE task_id = $1`, task)
	_, _ = batchStart(t, env, full, map[string]string{"job_id": itoa(job)}, resumeFile("b.txt", "张2", "138-0000-9702"))
	if n := env.QueryInt(t, `SELECT count(*) FROM resume_import_tasks WHERE task_id = $1`, task); n != 0 {
		t.Error("cleaned up")
	}
}

// A vacancy deleted while its batch waits: the files that are left fail with a code, nothing is saved on a vacancy
// that is gone, and the task still ends.
func TestBatchWhenTheVacancyIsDeletedMeanwhile(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-9801"), resumeFile("b.txt", "张2", "138-0000-9802"))
	env.Exec(t, `DELETE FROM job_vacancies WHERE id = $1`, job)
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	rows := fileRows(t, env, task)
	if v.Status != "done" || v.FailCount != 2 || v.SuccessCount != 0 || rows[0][2] != "RECRUIT_JOB_NOT_FOUND" || rows[1][2] != "RECRUIT_JOB_NOT_FOUND" {
		t.Errorf("%+v %v", v, rows)
	}
	if countCandidates(t, env) != 0 {
		t.Error("nothing saved")
	}
	if v.Logs[0].Params["job_title"] != "后端工程师" {
		t.Errorf("the task remembers the title it was made for: %+v", v.Logs[0])
	}
}

// What the log of a batch may name is decided by the uploader's scope as it was when the batch was made: an
// administrator's batch names any holder; a task whose scope cannot be read falls back to the narrowest scope.
func TestBatchDuplicateNamesFollowTheScopeOfTheUploader(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	candidateWithPhone(t, env, "别人的机密李四", "13800009901", "t-rec-b")

	_, adminTask := batchStart(t, env, testutil.Admin, map[string]string{"job_id": itoa(job)}, resumeFile("a.txt", "张1", "138-0000-9901"))
	_, lostTask := batchStart(t, env, testutil.Admin, map[string]string{"job_id": itoa(job)}, resumeFile("b.txt", "张2", "138-0000-9901"))
	env.Exec(t, `UPDATE resume_import_tasks SET operator_scope = '{}' WHERE task_id = $1`, lostTask)
	env.DrainRecruit(t)

	if l := batchStatus(t, env, testutil.Admin, adminTask).logWith("file.duplicate"); l == nil || l.Params["name"] != "别人的机密李四" {
		t.Errorf("an administrator's batch names the holder: %+v", l)
	}
	l := batchStatus(t, env, testutil.Admin, lostTask).logWith("file.duplicate")
	if l == nil || l.Params["phone"] != "13800009901" {
		t.Fatalf("log: %+v", l)
	}
	if _, has := l.Params["name"]; has {
		t.Errorf("a scope that cannot be read is the narrowest, never a wider one: %+v", l)
	}
}
