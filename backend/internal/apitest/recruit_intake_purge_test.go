//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Deleting a candidate for good deletes its resume file; moving it to the recycle bin does not (it can be restored).
func TestPurgeDeletesTheResumeFile(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	id := uploadedAndScored(t, env, full, job, "张三", "138-0000-6001")
	keep := uploadedAndScored(t, env, full, job, "李四", "138-0000-6002")
	if len(storedFiles(t, env)) != 2 {
		t.Fatalf("setup: %v", storedFiles(t, env))
	}

	// not in the bin yet: refused, the file stays
	wantErr(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 400, "RECRUIT_NEED_TRASH_FIRST")
	if len(storedFiles(t, env)) != 2 {
		t.Error("a refused purge deletes nothing")
	}
	// the bin keeps the file
	want(t, env.Do(t, full, "DELETE", cpath(id, ""), nil), 204)
	if len(storedFiles(t, env)) != 2 {
		t.Error("a deleted candidate can be restored, so its file stays")
	}
	// the purge removes it
	key := cstr(t, env, id, "resume_file_key")
	want(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 204)
	files := storedFiles(t, env)
	if len(files) != 1 || files[0] != cstr(t, env, keep, "resume_file_key") {
		t.Errorf("the purged candidate's file %s is gone and the other stays: %v", key, files)
	}
	if env.QueryInt(t, `SELECT count(*) FROM candidates WHERE id = $1`, id) != 0 {
		t.Error("the row is gone")
	}
}

func TestBatchPurgeAndEmptyTrashDeleteTheFiles(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	var ids []int
	for i, phone := range []string{"138-0000-6011", "138-0000-6012", "138-0000-6013"} {
		ids = append(ids, uploadedAndScored(t, env, full, job, "候选人"+itoa(i), phone))
	}
	live := uploadedAndScored(t, env, full, job, "还在用", "138-0000-6014")
	for _, id := range ids {
		want(t, env.Do(t, full, "DELETE", cpath(id, ""), nil), 204)
	}
	want(t, env.Do(t, full, "DELETE", "/api/candidates/trash/purge", map[string]any{"ids": ids[:2]}), 200)
	if files := storedFiles(t, env); len(files) != 2 {
		t.Fatalf("two files deleted by the batch purge: %v", files)
	}
	want(t, env.Do(t, full, "DELETE", "/api/candidates/trash", nil), 200)
	files := storedFiles(t, env)
	if len(files) != 1 || files[0] != cstr(t, env, live, "resume_file_key") {
		t.Errorf("emptying the bin deletes the files of what was in it, and only those: %v", files)
	}
}

// A candidate without a file, or whose file is already gone, is purged all the same.
func TestPurgeWithoutAFileOrWithAMissingFile(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	hand := newCandidate(t, env, full, "手工", "13800006021", nil)
	gone := uploadedAndScored(t, env, full, job, "文件没了", "138-0000-6022")
	env.Exec(t, `UPDATE candidates SET resume_file_key = 'resumes/does-not-exist.txt' WHERE id = $1`, gone)
	for _, id := range []int{hand, gone} {
		want(t, env.Do(t, full, "DELETE", cpath(id, ""), nil), 204)
		want(t, env.Do(t, full, "DELETE", cpath(id, "/purge"), nil), 204)
	}
	if n := countCandidates(t, env); n != 0 {
		t.Errorf("%d candidates left", n)
	}
	// a key that tries to leave the store is not followed: the purge still succeeds and nothing outside is touched
	bad := uploadedAndScored(t, env, full, job, "恶意键", "138-0000-6023")
	env.Exec(t, `UPDATE candidates SET resume_file_key = '../../outside.txt' WHERE id = $1`, bad)
	want(t, env.Do(t, full, "DELETE", cpath(bad, ""), nil), 204)
	want(t, env.Do(t, full, "DELETE", cpath(bad, "/purge"), nil), 204)
}
