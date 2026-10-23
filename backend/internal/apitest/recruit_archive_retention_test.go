//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// expireBatch ends the retention of a batch a day ago (its import is dated before that, as the table requires).
func expireBatch(t *testing.T, env *testutil.Env, id string) {
	t.Helper()
	env.Exec(t, `UPDATE resume_archive_batches SET imported_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`, id)
}

// A batch whose retention is over is gone for every reader at once: no hit in any stream, not in the browse list,
// not in the counts; the rows are still in the table until somebody clears them.
func TestArchiveExpiredBatchIsInvisible(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	archiveBatchWith(t, env, "old", "13800001111", "过期", "岗位", "日期")
	archiveBatchWith(t, env, "new", "13800002222", "有效", "岗位", "日期")
	expireBatch(t, env, "old")

	// the stream does not find the expired history, and the upload goes on
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-1111"))
	if firstEvent(evs, "archive_hit") != nil || savedID(t, evs) == 0 {
		t.Fatalf("an expired batch gave a hit: %v", stagesOf(evs))
	}
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "b.txt", txtResume("李四", "138-0000-2222"))
	if lastEvent(evs).stage() != "archive_hit" {
		t.Fatalf("the live batch must still hit: %v", stagesOf(evs))
	}
	// the batch import
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("c.txt", "王五", "138-0000-1111"))
	env.DrainRecruit(t)
	if v := batchStatus(t, env, recA, task); v.logWith("file.archive_hit") != nil {
		t.Error("the batch import noted a hit of an expired batch")
	}

	// browsing and counting
	if got := names(listPage(t, env.Do(t, full, "GET", archivePath, nil))); !sameStrings(got, []string{"有效"}) {
		t.Errorf("browse: %v", got)
	}
	if got := names(listPage(t, env.Do(t, full, "GET", archivePath+"?q=13800001111", nil))); len(got) != 0 {
		t.Errorf("search: %v", got)
	}
	if got := names(listPage(t, env.Do(t, full, "GET", archivePath+"?batch_id=old", nil))); len(got) != 0 {
		t.Errorf("by batch: %v", got)
	}
	if archiveRows(t, env) != 2 {
		t.Fatal("expiry alone deletes nothing")
	}
}

// Clearing expired batches: only the expired ones go, with their rows, and the answer says how many; the audit
// trail has it at once; nothing to clear is a 200 with zeros; only recruit:archive may.
func TestArchivePurgeExpired(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_arch_read4", "all", "recruit:view", "recruit:archive-view")
	reader := env.CreateUser(t, "u-arch-read4", 0, "t_arch_read4")
	archiveBatchWith(t, env, "old1", "13800001111", "甲")
	archiveBatchWith(t, env, "old2", "13800002222", "乙")
	archiveBatchWith(t, env, "keep", "13800003333", "丙")
	archiveBatchWith(t, env, "forever", "13800004444", "丁")
	env.Exec(t, `UPDATE resume_archive_batches SET expires_at = now() + interval '30 days' WHERE id = 'keep'`)
	env.Exec(t, `UPDATE resume_archive_batches SET row_count = 1 WHERE true`)
	expireBatch(t, env, "old1")
	expireBatch(t, env, "old2")

	wantErr(t, env.Do(t, testutil.Anonymous, "POST", archivePath+"/purge-expired", nil), 401, "UNAUTHORIZED")
	for name, who := range map[string]testutil.Identity{"recruiter": recA, "view only": recView, "archive-view only": reader} {
		if r := env.Do(t, who, "POST", archivePath+"/purge-expired", nil); r.Status != 403 {
			t.Errorf("%s: %s", name, r)
		}
	}
	if archiveBatches(t, env) != 4 {
		t.Fatal("a refused request deleted something")
	}

	r := env.Do(t, full, "POST", archivePath+"/purge-expired", nil)
	want(t, r, 200)
	if d := r.Map(t); d["deleted_batches"].(float64) != 2 || d["deleted_rows"].(float64) != 2 {
		t.Fatalf("answer: %v", d)
	}
	if archiveBatches(t, env) != 2 || archiveRows(t, env) != 2 ||
		env.QueryInt(t, `SELECT count(*) FROM resume_archive WHERE import_batch IN ('old1', 'old2')`) != 0 ||
		env.QueryInt(t, `SELECT count(*) FROM resume_archive_batches WHERE id IN ('keep', 'forever')`) != 2 {
		t.Fatalf("only the expired batches and their rows go: batches %d rows %d", archiveBatches(t, env), archiveRows(t, env))
	}
	r = env.Do(t, full, "POST", archivePath+"/purge-expired", nil)
	want(t, r, 200)
	if d := r.Map(t); d["deleted_batches"].(float64) != 0 || d["deleted_rows"].(float64) != 0 {
		t.Errorf("nothing left to clear: %v", d)
	}

	// written at once, with the counts
	if n := len(auditRowsNow(t, env, `route = '/api/resume-archive/purge-expired' AND details->>'deleted_batches' = '2'`)); n != 1 {
		t.Fatalf("clearing the expired batches is written at once (before any flush): %d rows", n)
	}
	row := auditOne(t, env, `route = '/api/resume-archive/purge-expired' AND details->>'deleted_batches' = '2'`)
	if row.Category != "write" || row.Action != "purge_expired" || row.Resource != "resume-archive" || row.Outcome != "success" {
		t.Errorf("audit row: %+v", row)
	}
	if row.Details["deleted_rows"].(float64) != 2 {
		t.Errorf("details: %v", row.Details)
	}
}

// The retention of an existing batch can be changed (days from now, or for good) and is checked.
func TestArchiveBatchRetention(t *testing.T) {
	env := testutil.New(t)
	archiveBatchWith(t, env, "b1", "13800001111", "甲")
	put := func(body any) *testutil.Resp { return env.Do(t, full, "PUT", archivePath+"/batches/b1", body) }
	hours := func() float64 {
		var h *float64
		if err := env.Pool.QueryRow(t.Context(), `SELECT extract(epoch FROM expires_at - now()) / 3600 FROM resume_archive_batches WHERE id = 'b1'`).Scan(&h); err != nil {
			t.Fatal(err)
		}
		if h == nil {
			return -1
		}
		return *h
	}
	if hours() != -1 {
		t.Fatal("the fixture batch is kept for good")
	}
	r := put(map[string]any{"retention_days": 10})
	want(t, r, 200)
	if h := hours(); h < 239.9 || h > 240.1 || r.Map(t)["expires_at"] == nil || r.Map(t)["expired"] != false {
		t.Errorf("10 days: %v hours, %v", h, r.Map(t))
	}
	want(t, put(map[string]any{"retention_days": 3650}), 200)
	if h := hours(); h < 3650*24-0.1 {
		t.Errorf("3650 days: %v", h)
	}
	want(t, put(map[string]any{"retention_days": nil}), 200)
	if hours() != -1 {
		t.Error("null keeps the batch for good")
	}
	for _, bad := range []any{0, -5, 3651, "x", 1.5} {
		r := put(map[string]any{"retention_days": bad})
		if r.Status != 400 {
			t.Errorf("retention %v: %s", bad, r)
		}
	}
	if hours() != -1 {
		t.Error("a refused edit changed the retention")
	}
	// an expired batch cannot be given a new life (its records would be readable again): only deleting is left
	expireBatch(t, env, "b1")
	for _, body := range []map[string]any{{"retention_days": 5}, {"public_fields": []string{"岗位"}}, {"retention_days": nil}} {
		wantErr(t, put(body), 409, "RECRUIT_ARCHIVE_BATCH_EXPIRED")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM resume_archive_batches WHERE id = 'b1' AND expires_at < now()`); n != 1 {
		t.Error("a refused edit renewed the batch")
	}
	want(t, env.Do(t, full, "DELETE", archivePath+"/batches/b1", nil), 200)
}

// Deleting a batch: its rows go with it for good, the answer says how many, other batches stay, the hits of its
// records stop, an unknown batch is a 404, and the audit trail has the batch and the count at once.
func TestArchiveDeleteBatch(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_arch_read5", "all", "recruit:view", "recruit:archive-view")
	reader := env.CreateUser(t, "u-arch-read5", 0, "t_arch_read5")
	job := intakeJob(t, env, "后端工程师")
	archiveBatchWith(t, env, "b1", "13800001111", "甲", "岗位")
	archiveBatchWith(t, env, "b2", "13800002222", "乙", "岗位")
	env.Exec(t, `INSERT INTO resume_archive (phone_norm, name, source_sheet, data, import_batch) VALUES ('13800005555', '丙', 's', '{}', 'b1')`)
	del := func(who testutil.Identity, id string) *testutil.Resp {
		return env.Do(t, who, "DELETE", archivePath+"/batches/"+id, nil)
	}

	wantErr(t, del(testutil.Anonymous, "b1"), 401, "UNAUTHORIZED")
	for name, who := range map[string]testutil.Identity{"recruiter": recA, "view only": recView, "no permission": noPerm, "archive-view only": reader} {
		if r := del(who, "b1"); r.Status != 403 {
			t.Errorf("%s: %s", name, r)
		}
	}
	if archiveBatches(t, env) != 2 || archiveRows(t, env) != 3 {
		t.Fatal("a refused delete deleted something")
	}
	wantErr(t, del(full, "nope"), 404, "RECRUIT_ARCHIVE_BATCH_NOT_FOUND")
	wantErr(t, del(full, "B1"), 404, "RECRUIT_ARCHIVE_BATCH_NOT_FOUND")

	r := del(full, "b1")
	want(t, r, 200)
	if d := r.Map(t); d["deleted"].(float64) != 2 || d["batch_id"] != "b1" {
		t.Fatalf("answer: %v", d)
	}
	if archiveBatches(t, env) != 1 || archiveRows(t, env) != 1 || env.QueryInt(t, `SELECT count(*) FROM resume_archive WHERE import_batch = 'b1'`) != 0 {
		t.Fatalf("rows %d batches %d", archiveRows(t, env), archiveBatches(t, env))
	}
	// the history of the deleted batch is gone from the check, the other batch's is not
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-1111"))
	if firstEvent(evs, "archive_hit") != nil {
		t.Error("a deleted batch still hits")
	}
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "b.txt", txtResume("李四", "138-0000-2222"))
	if lastEvent(evs).stage() != "archive_hit" {
		t.Error("the other batch must still hit")
	}
	wantErr(t, del(full, "b1"), 404, "RECRUIT_ARCHIVE_BATCH_NOT_FOUND")

	if n := len(auditRowsNow(t, env, `route = '/api/resume-archive/batches/:id' AND method = 'DELETE' AND outcome = 'success'`)); n != 1 {
		t.Fatalf("the deletion of a batch is written at once (before any flush): %d rows", n)
	}
	row := auditOne(t, env, `route = '/api/resume-archive/batches/:id' AND method = 'DELETE' AND outcome = 'success'`)
	if row.Category != "write" || row.Action != "delete" || row.Resource != "resume-archive/batches" || row.Details["batch_id"] != "b1" || row.Details["deleted_rows"].(float64) != 2 {
		t.Errorf("audit row: %+v", row)
	}
}

// What the audit trail holds of an import and of the reading of the library: the batch, the counts and the retention,
// never a record, a number or a name; a search by number is masked in the query, and the import is written at once.
func TestArchiveAuditHoldsNoRecordData(t *testing.T) {
	env := testutil.New(t)
	file := standardArchiveFile(t)
	r := importArchive(t, env, full, "历史.xlsx", file, map[string]string{"retention_days": "30"})
	want(t, r, 201)
	id := r.Map(t)["batch_id"].(string)

	// synchronous: readable without a flush
	rows := auditRowsNow(t, env, `route = '/api/resume-archive/import'`)
	if len(rows) != 1 {
		t.Fatalf("an import is written at once: %d rows", len(rows))
	}
	row := rows[0]
	if row.Category != "write" || row.Action != "import" || row.Resource != "resume-archive" || row.Outcome != "success" || row.Method != "POST" {
		t.Errorf("audit row: %+v", row)
	}
	if row.Details["batch_id"] != id || row.Details["imported"].(float64) != 3 || row.Details["skipped_no_phone"].(float64) != 1 || row.Details["retention_days"].(float64) != 30 {
		t.Errorf("details: %v", row.Details)
	}
	for _, leak := range []string{"13800001111", "13800002222", "13900003333", "张三", "李四", "王五", "不要再约", "某某外包", "Java"} {
		if strings.Contains(row.Text, leak) {
			t.Errorf("the audit row of the import holds %q: %s", leak, row.Text)
		}
	}

	// reading is audited, and a search by number is masked in the stored query
	want(t, env.Do(t, full, "GET", archivePath+"?q=13800001111", nil), 200)
	list := auditOne(t, env, `route = '/api/resume-archive' AND method = 'GET'`)
	if list.Category != "read" || list.Action != "list" || list.Resource != "resume-archive" || strings.Contains(list.Query, "13800001111") || strings.Contains(list.Text, "13800001111") {
		t.Errorf("list row: %+v", list)
	}
	// a refused attempt to read is recorded as a denial
	if r := env.Do(t, recA, "GET", archivePath, nil); r.Status != 403 {
		t.Fatal("recruiter must be refused")
	}
	if denied := auditRows(t, env, `route = '/api/resume-archive' AND outcome = 'denied'`); len(denied) != 1 {
		t.Errorf("denied reads: %d", len(denied))
	}
	// a pool edit is its own action
	pool := pooled(t, env, recA, "Audited", "13800000999", nil)
	want(t, env.Do(t, recA, "PUT", poolPath(pool), map[string]any{"note": "备注内容"}), 200)
	if upd := auditOne(t, env, `route = '/api/candidates/:id/pool'`); upd.Action != "update_pool" || upd.Category != "write" || strings.Contains(upd.Text, "备注内容") {
		t.Errorf("pool edit row: %+v", upd)
	}
}
