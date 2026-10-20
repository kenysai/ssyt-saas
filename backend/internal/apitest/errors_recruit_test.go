//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The recruitment module keeps its RECRUIT_* codes; a body that is not JSON and a query number that is not one now
// carry the shared codes instead of a bare BAD_REQUEST with English text.
func TestRecruitRequestErrorCodes(t *testing.T) {
	env := testutil.New(t)
	before := env.QueryInt(t, `SELECT count(*) FROM candidates`)
	runCoded(t, env, []coded{
		{name: "candidate not JSON", method: "POST", path: "/api/candidates", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "candidate name as a number", method: "POST", path: "/api/candidates", body: map[string]any{"name": 5, "phone": "13900000000"},
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "name"}},
		{name: "page not a number", method: "GET", path: "/api/candidates?page=x", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "page"}},
		{name: "team not a number", method: "GET", path: "/api/jobs?project_team_id=x", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "project_team_id"}},
		{name: "a recruitment rule keeps its code", method: "POST", path: "/api/candidates", body: map[string]any{"name": " ", "phone": "13900000000"},
			status: 400, code: "RECRUIT_NAME_REQUIRED"},
		// a path id that is not a positive number is a bad request naming the parameter, like in every other module
		// (it was a 404 NOT_FOUND with the English message "not found")
		{name: "candidate id", method: "GET", path: "/api/candidates/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "candidate id zero", method: "PUT", path: "/api/candidates/0", body: map[string]any{}, status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "candidate status id", method: "POST", path: "/api/candidates/x/status", body: map[string]any{}, status: 400,
			code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "timeline event id", method: "DELETE", path: "/api/candidates/1/timeline/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "eid"}},
		{name: "job id", method: "PUT", path: "/api/jobs/-1", body: map[string]any{}, status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "team id", method: "DELETE", path: "/api/project-teams/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
	})
	if n := env.QueryInt(t, `SELECT count(*) FROM candidates`); n != before {
		t.Errorf("refused requests stored %d candidates", n-before)
	}
}
