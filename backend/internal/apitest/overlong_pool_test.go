//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// M5's JSON write routes with free text, for TestWriteRoutesNeverAnswerOverlongStringsWith500. The import takes a
// file, not JSON: it is listed below and covered by recruit_archive_import_test.go (the limits of the file) and by
// archive_parse_test.go (the cell, header and name sizes).
func init() {
	noStringInput["POST /api/resume-archive/purge-expired"] = "no body"
	notFuzzed["POST /api/resume-archive/import"] = "a file, not JSON: recruit_archive_import_test.go, archive_parse_test.go"
}

func poolOverlongCases(t *testing.T, env *testutil.Env) []writeCase {
	pool := env.Candidate(t, "超长储备候选人", 0, "")
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserved_at = now() WHERE id = $1`, pool)
	env.Exec(t, `INSERT INTO resume_archive_batches (id, headers, public_fields) VALUES ('overlong-batch', ARRAY['日期'], '{}')`)
	return []writeCase{
		{route: "PUT /api/candidates/:id/pool", path: fixed(cpath(pool, "/pool")), ok: 200,
			body: map[string]any{"reason": "暂无岗位", "direction": "后端", "tags": []any{"Go"}, "note": "备注"}},
		{route: "PUT /api/resume-archive/batches/:id", path: fixed(archivePath + "/batches/overlong-batch"), ok: 200,
			body: map[string]any{"public_fields": []any{"日期"}}},
	}
}
