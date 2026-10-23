//go:build integration

package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"github.com/jackc/pgx/v5/pgxpool"
)

// sseEvent is one frame of an event stream.
type sseEvent map[string]any

func (e sseEvent) stage() string { s, _ := e["stage"].(string); return s }
func (e sseEvent) str(k string) string {
	s, _ := e[k].(string)
	return s
}

// parseSSE reads a recorded stream, checking its shape on the way: it is an event stream, every frame is exactly
// "data: <json>" and a blank line (no "event:" line), and the only other lines are heartbeat comments.
func parseSSE(t *testing.T, r *testutil.Resp) []sseEvent {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("a stream answers 200, got %s", r)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type %q is not an event stream (%s)", ct, r.Body)
	}
	if r.Header.Get("X-Accel-Buffering") != "no" || !strings.Contains(r.Header.Get("Cache-Control"), "no-cache") {
		t.Errorf("the headers that keep a proxy from holding the frames back are missing: %v", r.Header)
	}
	var out []sseEvent
	for _, frame := range strings.Split(strings.TrimRight(string(r.Body), "\n"), "\n\n") {
		if frame == "" || strings.HasPrefix(frame, ":") {
			continue
		}
		if !strings.HasPrefix(frame, "data: ") || strings.Contains(frame, "\n") {
			t.Fatalf("not a data frame: %q", frame)
		}
		var ev sseEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(frame, "data: ")), &ev); err != nil {
			t.Fatalf("frame is not JSON: %v (%q)", err, frame)
		}
		out = append(out, ev)
	}
	return out
}

func stagesOf(evs []sseEvent) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.stage()
	}
	return out
}

// collapse joins runs of the same stage ("delta delta delta" -> "delta") to compare the shape of a stream.
func collapse(stages []string) []string {
	var out []string
	for _, s := range stages {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

func firstEvent(evs []sseEvent, stage string) sseEvent {
	for _, e := range evs {
		if e.stage() == stage {
			return e
		}
	}
	return nil
}

func lastEvent(evs []sseEvent) sseEvent {
	if len(evs) == 0 {
		return nil
	}
	return evs[len(evs)-1]
}

// txtResume is a plain-text resume whose phone number and name the fake AI reads back.
func txtResume(name, phone string) []byte {
	return []byte(fmt.Sprintf("姓名：%s\n手机：%s\n邮箱：%s@example.com\n求职意向：后端工程师\n"+
		"工作经历：2018.03 - 至今 示例科技有限公司 高级后端工程师，负责订单系统的设计与开发，主导微服务拆分。\n"+
		"教育经历：2010.09 - 2014.06 示例大学 计算机科学与技术 本科\n专业技能：熟悉 Go、Redis、MySQL。\n", name, phone, "mail"))
}

// intakeUpload posts a resume to upload-stream and returns the response and its events.
func intakeUpload(t *testing.T, env *testutil.Env, id testutil.Identity, fields map[string]string, filename string, data []byte) (*testutil.Resp, []sseEvent) {
	t.Helper()
	r := env.DoMultipart(t, id, "POST", "/api/candidates/upload-stream", fields, testutil.FormFile{Field: "file", Name: filename, Data: data})
	if r.Status != 200 {
		return r, nil
	}
	return r, parseSSE(t, r)
}

// savedID is the candidate id of the saved event, failing the test when the stream did not end in one.
func savedID(t *testing.T, evs []sseEvent) int {
	t.Helper()
	s := firstEvent(evs, "saved")
	if s == nil {
		t.Fatalf("no saved event: %v", stagesOf(evs))
	}
	return int(s["candidate_id"].(float64))
}

// wantStreamError checks that a stream ended with an error event of the code and stored nothing.
func wantStreamError(t *testing.T, evs []sseEvent, code string) sseEvent {
	t.Helper()
	last := lastEvent(evs)
	if last == nil || last.stage() != "error" || last.str("code") != code {
		t.Fatalf("want a final error event %s, got %v (last %v)", code, stagesOf(evs), last)
	}
	if firstEvent(evs, "saved") != nil {
		t.Fatalf("an upload that ends in %s must not save a candidate: %v", code, stagesOf(evs))
	}
	if strings.TrimSpace(last.str("msg")) == "" {
		t.Errorf("the error event has no fallback message: %v", last)
	}
	return last
}

// intakeJob makes a team and an open vacancy with a job description, and returns the vacancy id.
func intakeJob(t *testing.T, env *testutil.Env, title string) int {
	t.Helper()
	team := env.ProjectTeam(t, "组-"+title)
	job := env.Job(t, title, team)
	env.Exec(t, `UPDATE job_vacancies SET job_description = $2 WHERE id = $1`, job, "岗位职责：后端开发。\n必备条件：本科以上学历；3年以上 Go 经验。")
	return job
}

// storedFiles lists the files under the test file store's resume directory (relative keys).
func storedFiles(t *testing.T, env *testutil.Env) []string {
	t.Helper()
	var out []string
	root := filepath.Join(env.StorageDir, "resumes")
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			rel, _ := filepath.Rel(env.StorageDir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

func readStored(t *testing.T, env *testutil.Env, key string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(env.StorageDir, key))
	if err != nil {
		t.Fatalf("stored file %s: %v", key, err)
	}
	return b
}

// phoneOf reads a candidate's phone.
func phoneOf(t *testing.T, env *testutil.Env, id int) string { return cstr(t, env, id, "phone") }

func sameBytes(a, b []byte) bool { return bytes.Equal(a, b) }

// candidateWithPhone inserts a live candidate with a chosen phone number and owner.
func candidateWithPhone(t *testing.T, env *testutil.Env, name, phone, createdBy string) int {
	t.Helper()
	id := env.Candidate(t, name, 0, createdBy)
	env.Exec(t, `UPDATE candidates SET phone = $2 WHERE id = $1`, id, phone)
	return id
}

// archiveRecord puts a row in the historical resume library for a phone number.
func archiveRecord(t *testing.T, env *testutil.Env, phone, name, date string) int {
	t.Helper()
	// the batch of the rows: every column of them is public (the sheet included), so a hint shows a row whole
	env.Exec(t, `INSERT INTO resume_archive_batches (id, headers, public_fields)
		VALUES ('batch-1', ARRAY['日期','岗位','面试评价'], ARRAY['日期','岗位','面试评价','来源表']) ON CONFLICT DO NOTHING`)
	return env.QueryInt(t, `INSERT INTO resume_archive (phone_norm, phone_raw, name, source_sheet, data, import_batch)
		VALUES ($1, $1, $2, '2023面试', jsonb_build_object('日期', $3::text, '岗位', 'Java', '面试评价', '一般'), 'batch-1') RETURNING id`, phone, name, date)
}

// cleanReplyWith is the cleaning master's reply for a text, with the phone it reports replaced (so a test can make the
// model find a number that the text does not show).
func cleanReplyWith(raw, phone string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(fakeai.CleanContent(raw)), &m); err != nil {
		panic(err)
	}
	m["basics"].(map[string]any)["phone"] = phone
	b, _ := json.Marshal(m)
	return string(b)
}

func countCandidates(t *testing.T, env *testutil.Env) int {
	t.Helper()
	return env.QueryInt(t, `SELECT count(*) FROM candidates`)
}

// raceGate holds up the insert of one phone number in the database, so that a test can commit a competing row
// between a pipeline's duplicate check and its insert. A trigger makes every insert of the number (but the winner's,
// named 抢先者) wait for an advisory lock that the test holds.
type raceGate struct {
	t    *testing.T
	env  *testutil.Env
	conn *pgxpool.Conn
	once sync.Once
}

const raceLockKey = 7770001

func newRaceGate(t *testing.T, env *testutil.Env, phone string) *raceGate {
	t.Helper()
	env.Exec(t, `CREATE FUNCTION test_race_gate() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_advisory_lock(`+itoa(raceLockKey)+`); PERFORM pg_advisory_unlock(`+itoa(raceLockKey)+`); RETURN NEW; END $$`)
	env.Exec(t, `CREATE TRIGGER test_race_gate BEFORE INSERT ON candidates FOR EACH ROW
		WHEN (NEW.phone = '`+phone+`' AND NEW.name <> '抢先者') EXECUTE FUNCTION test_race_gate()`)
	conn, err := env.Pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_lock($1)`, raceLockKey); err != nil {
		t.Fatal(err)
	}
	g := &raceGate{t: t, env: env, conn: conn}
	t.Cleanup(func() {
		g.release()
		env.Exec(t, `DROP TRIGGER IF EXISTS test_race_gate ON candidates`)
		env.Exec(t, `DROP FUNCTION IF EXISTS test_race_gate()`)
	})
	return g
}

// waitBlocked returns when an insert is waiting on the lock.
func (g *raceGate) waitBlocked() {
	g.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if g.env.QueryInt(g.t, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted AND objid = $1`, raceLockKey) > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	g.t.Fatal("no insert reached the gate")
}

// release lets the waiting inserts go (once).
func (g *raceGate) release() {
	g.once.Do(func() {
		_, _ = g.conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, raceLockKey)
		g.conn.Release()
	})
}

// queueCandidate inserts a pipeline candidate that waits for its analysis (a long enough resume, a work history, so
// that nothing but the analysis master is asked), with a vacancy.
func queueCandidate(t *testing.T, env *testutil.Env, name string, job int, createdBy string) int {
	t.Helper()
	id := env.Candidate(t, name, job, createdBy)
	env.Exec(t, `UPDATE candidates SET resume_text = $2, work_experience = '[{"company":"示例科技有限公司","period":"2018 - 至今","title":"工程师","duties":"开发"}]',
		analysis_status = 'analyzing', analysis_started_at = now(), analysis_generation = 1 WHERE id = $1`, id,
		"姓名："+name+"\n工作经历：2018.03 - 至今 示例科技有限公司 后端工程师，负责订单系统的设计与开发，主导微服务拆分。\n教育经历：本科 示例大学\n")
	return id
}

// analyzeReplyWith is the analysis master's reply with a chosen total score.
func analyzeReplyWith(score int) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(fakeai.AnalyzeContent(true)), &m); err != nil {
		panic(err)
	}
	m["score"].(map[string]any)["total_score"] = score
	b, _ := json.Marshal(m)
	return string(b)
}

// analysisState is the queue columns of a candidate, for assertions.
func analysisState(t *testing.T, env *testutil.Env, id int) string {
	t.Helper()
	return fmt.Sprintf("status=%s score=%s error=%q lease=%q attempts=%s generation=%s",
		cstr(t, env, id, "analysis_status"), cstr(t, env, id, "ai_match_score"), cstr(t, env, id, "analysis_error"),
		cstr(t, env, id, "analysis_lease_until"), cstr(t, env, id, "analysis_attempts"), cstr(t, env, id, "analysis_generation"))
}

// eventually polls until cond holds (no fixed sleeps: the limit only bounds a failure).
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
