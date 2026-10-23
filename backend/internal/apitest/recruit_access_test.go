//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type recruitRoute struct {
	method, path string
	body         any
	perm         string // the recruit:* permission it needs
}

var recruitRoutes = []recruitRoute{
	{"GET", "/api/project-teams", nil, "view"},
	{"POST", "/api/project-teams", map[string]any{"name": "x"}, "manage-jobs"},
	{"PUT", "/api/project-teams/1", map[string]any{"name": "x"}, "manage-jobs"},
	{"DELETE", "/api/project-teams/1", nil, "manage-jobs"},
	{"GET", "/api/jobs", nil, "view"},
	{"POST", "/api/jobs", map[string]any{"title": "x", "project_team_id": 1}, "manage-jobs"},
	{"PUT", "/api/jobs/1", map[string]any{"title": "x"}, "manage-jobs"},
	{"DELETE", "/api/jobs/1", nil, "manage-jobs"},
	{"GET", "/api/candidates", nil, "view"},
	{"POST", "/api/candidates", map[string]any{"name": "x"}, "edit"},
	{"GET", "/api/candidates/creator-options", nil, "view"},
	{"GET", "/api/candidates/trash", nil, "view"},
	{"POST", "/api/candidates/trash/restore", map[string]any{"ids": []int{1}}, "edit"},
	{"DELETE", "/api/candidates/trash/purge", map[string]any{"ids": []int{1}}, "purge"},
	{"DELETE", "/api/candidates/trash", nil, "purge"},
	{"GET", "/api/candidates/1", nil, "view"},
	{"PUT", "/api/candidates/1", map[string]any{"name": "x"}, "edit"},
	{"DELETE", "/api/candidates/1", nil, "edit"},
	{"POST", "/api/candidates/1/status", map[string]any{"status": "待审"}, "edit"},
	{"POST", "/api/candidates/1/to-pool", map[string]any{}, "edit"},
	{"POST", "/api/candidates/1/recommend", map[string]any{"job_id": 1}, "edit"},
	{"GET", "/api/candidates/1/timeline", nil, "view"},
	{"POST", "/api/candidates/1/timeline", map[string]any{"content": "x"}, "edit"},
	{"DELETE", "/api/candidates/1/timeline/1", nil, "edit"},
	{"POST", "/api/candidates/1/restore", nil, "edit"},
	{"DELETE", "/api/candidates/1/purge", nil, "purge"},
	// resume intake
	{"POST", "/api/candidates/upload-stream", nil, "edit"},
	{"POST", "/api/candidates/1/upload-resume-stream", nil, "edit"},
	{"POST", "/api/candidates/1/rescore-stream", nil, "edit"},
	{"POST", "/api/candidates/1/parse-structure-stream", nil, "edit"},
	{"POST", "/api/candidates/1/reanalyze", nil, "edit"},
	{"GET", "/api/candidates/1/resume-file", nil, "view"},
	{"POST", "/api/resume/batch-upload", nil, "edit"},
	{"GET", "/api/resume/batch-progress/none", nil, "view"},
	{"GET", "/api/recruit/settings", nil, "settings"},
	{"GET", "/api/recruit/ai-models", nil, "settings"},
	{"PUT", "/api/recruit/settings/ai_clean_model", map[string]any{"value": "m"}, "settings"},
	{"DELETE", "/api/recruit/settings/ai_clean_model", nil, "settings"},
	// M5 talent pool and historical resume library
	{"GET", "/api/candidates/pool-stats", nil, "view"},
	{"PUT", "/api/candidates/1/pool", map[string]any{"note": "x"}, "edit"},
	{"POST", "/api/resume-archive/import", nil, "archive"},
	{"GET", "/api/resume-archive", nil, "archive-view"},
	{"GET", "/api/resume-archive/stats", nil, "archive-view"},
	{"PUT", "/api/resume-archive/batches/none", map[string]any{"public_fields": []string{}}, "archive"},
	{"DELETE", "/api/resume-archive/batches/none", nil, "archive"},
	{"POST", "/api/resume-archive/purge-expired", nil, "archive"},
}

// Every route refuses anonymous callers (401) and callers without its recruit:* permission (403); the three
// permission levels are told apart. A route registered without its permission middleware fails here.
func TestRecruitRoutesAreGuarded(t *testing.T) {
	env := testutil.New(t)
	for _, rt := range recruitRoutes {
		name := rt.method + " " + rt.path
		want401 := env.Do(t, testutil.Anonymous, rt.method, rt.path, rt.body)
		if want401.Status != 401 {
			t.Errorf("%s anonymous: %s", name, want401)
		}
		if r := env.Do(t, noPerm, rt.method, rt.path, rt.body); r.Status != 403 {
			t.Errorf("%s without any permission: %s", name, r)
		}
		// recA holds view+edit but neither manage-jobs nor purge; recView holds view only
		switch rt.perm {
		case "edit", "manage-jobs", "purge", "settings", "archive", "archive-view":
			if r := env.Do(t, recView, rt.method, rt.path, rt.body); r.Status != 403 {
				t.Errorf("%s with view only: %s", name, r)
			}
		}
		switch rt.perm {
		case "manage-jobs", "purge", "settings", "archive", "archive-view":
			if r := env.Do(t, recA, rt.method, rt.path, rt.body); r.Status != 403 {
				t.Errorf("%s with view+edit: %s", name, r)
			}
		}
		// the permission itself lets the request through to the handler (anything but 401/403)
		if r := env.Do(t, full, rt.method, rt.path, rt.body); r.Status == 401 || r.Status == 403 {
			t.Errorf("%s with the permission: %s", name, r)
		}
	}
}

// A user holding recruit:view only can read, never write.
func TestRecruitViewOnlyCanRead(t *testing.T) {
	env := testutil.New(t)
	id := env.Candidate(t, "Reader", 0, "t-rec-a")
	want(t, env.Do(t, recView, "GET", cpath(id, ""), nil), 200)
	want(t, env.Do(t, recView, "GET", "/api/candidates", nil), 200)
	want(t, env.Do(t, recView, "GET", cpath(id, "/timeline"), nil), 200)
	want(t, env.Do(t, recView, "PUT", cpath(id, ""), map[string]any{"name": "Changed"}), 403)
	if got := cstr(t, env, id, "name"); got != "Reader" {
		t.Fatalf("a forbidden write changed the candidate: %s", got)
	}
}
