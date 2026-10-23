//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// reportOverlongCases is the one write route of the recruitment reports that takes text: the AI insight's period and
// days. They are checked against fixed values and parsed as dates, so an over-long one is a 400, never a 500.
func reportOverlongCases(t *testing.T, env *testutil.Env) []writeCase {
	return []writeCase{
		{route: "POST /api/reports/recruitment-funnel/ai-summary-stream", path: fixed("/api/reports/recruitment-funnel/ai-summary-stream"), ok: 200,
			body: map[string]any{"period": "weekly", "start": "2026-06-01", "end": "2026-06-07"}},
	}
}
