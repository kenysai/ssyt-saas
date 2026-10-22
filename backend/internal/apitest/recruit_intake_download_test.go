//go:build integration

package apitest

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The resume file is offered as it was uploaded, always as a download, to whoever may see the candidate.
func TestResumeDownload(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	// a text that a browser would be glad to render if it were let to
	html := []byte("姓名：张三\n手机：138-0000-5001\n<html><script>alert(1)</script></html>\n工作经历：2018.03 - 至今 示例科技有限公司 后端工程师，负责订单系统的设计与开发。\n教育经历：本科\n")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "张三 简历（终版）.txt", html)
	id := savedID(t, evs)

	r := env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil)
	want(t, r, 200)
	if !sameBytes(r.Body, html) {
		t.Error("the bytes are the uploaded ones")
	}
	h := r.Header
	if h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Length") != strconv.Itoa(len(html)) {
		t.Errorf("headers: %v", h)
	}
	cd := h.Get("Content-Disposition")
	if !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, `filename="`) || !strings.Contains(cd, "filename*=UTF-8''%E5%BC%A0%E4%B8%89") {
		t.Errorf("Content-Disposition: %q", cd)
	}

	// who may: everybody who can see the candidate (a view-only user with the all scope, an administrator),
	// nobody else; an invisible candidate is not found, not forbidden
	want(t, env.Do(t, recView, "GET", cpath(id, "/resume-file"), nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", cpath(id, "/resume-file"), nil), 200)
	wantErr(t, env.Do(t, recB, "GET", cpath(id, "/resume-file"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	if r := env.Do(t, noPerm, "GET", cpath(id, "/resume-file"), nil); r.Status != 403 {
		t.Errorf("no permission: %s", r)
	}
	if r := env.Do(t, testutil.Anonymous, "GET", cpath(id, "/resume-file"), nil); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	wantErr(t, env.Do(t, recA, "GET", "/api/candidates/999999/resume-file", nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	wantCoded(t, env.Do(t, recA, "GET", "/api/candidates/x/resume-file", nil), 400, "REQUEST_PARAM_INVALID", map[string]any{"param": "id"})

	// in the recycle bin the candidate is not there
	want(t, env.Do(t, recA, "DELETE", cpath(id, ""), nil), 204)
	wantErr(t, env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	want(t, env.Do(t, recA, "POST", cpath(id, "/restore"), nil), 200)
	want(t, env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil), 200)

	// no file: entered by hand; the file gone from the store
	hand := newCandidate(t, env, recA, "手工", "13800005002", nil)
	wantErr(t, env.Do(t, recA, "GET", cpath(hand, "/resume-file"), nil), 404, "RECRUIT_RESUME_FILE_NOT_FOUND")
	if err := os.Remove(filepath.Join(env.StorageDir, cstr(t, env, id, "resume_file_key"))); err != nil {
		t.Fatal(err)
	}
	wantErr(t, env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil), 404, "RECRUIT_RESUME_FILE_NOT_FOUND")
}

// A file name is a label: only its last element, no control or direction characters, never a path of the store.
func TestResumeFileNameIsSanitised(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	for i, tc := range []struct{ sent, stored string }{
		{"../../etc/passwd.txt", "passwd.txt"},
		{`a"b;c.txt`, "a_b;c.txt"},
		{"简历‮txt.exe.txt", "简历txt.exe.txt"},
		{"..\\..\\win\\resume.txt", "resume.txt"},
	} {
		_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, tc.sent, txtResume("张三", "138-0000-51"+strconv.Itoa(10+i)))
		id := savedID(t, evs)
		if got := cstr(t, env, id, "resume_file_name"); got != tc.stored {
			t.Errorf("%q is stored as %q, want %q", tc.sent, got, tc.stored)
		}
		r := env.Do(t, recA, "GET", cpath(id, "/resume-file"), nil)
		want(t, r, 200)
		if cd := r.Header.Get("Content-Disposition"); strings.ContainsAny(cd, "\r\n‮") || strings.Contains(cd, "..") || strings.Contains(cd, "/") {
			t.Errorf("Content-Disposition for %q: %q", tc.sent, cd)
		}
		if key := cstr(t, env, id, "resume_file_key"); strings.Contains(key, "passwd") || strings.Contains(key, "win") || !strings.HasPrefix(key, "resumes/") {
			t.Errorf("the stored key is random and does not come from the name: %q", key)
		}
	}
}
