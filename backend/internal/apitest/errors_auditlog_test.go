//go:build integration

package apitest

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestAuditViewerErrorCodes(t *testing.T) {
	env := testutil.New(t)
	now := time.Now().UTC()
	rfc := func(d time.Duration) string { return url.QueryEscape(now.Add(d).Format(time.RFC3339)) }
	param := func(name, query string) coded {
		return coded{name: name + " " + query, id: auditViewer, method: "GET", path: "/api/audit/events?" + query, status: 400,
			code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": name}}
	}

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/audit/events", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "GET", path: "/api/audit/events", status: 403, code: "FORBIDDEN"},
		param("from", "from=yesterday"),
		param("to", "to=2026-13-45"),
		param("page_size", "page_size=501"),
		param("cursor", "cursor=not-a-cursor"),
		param("category", "category=bogus"),
		param("outcome", "outcome=bogus"),
		param("ip", "ip=999.1.1.1"),
		param("user", "user="+strings.Repeat("a", 101)),
		param("q", "q="+strings.Repeat("a", 101)),
		{name: "from after to", id: auditViewer, method: "GET", path: "/api/audit/export?from=" + rfc(0) + "&to=" + rfc(-time.Hour),
			status: 400, code: "AUDIT_RANGE_ORDER"},
		{name: "range over 92 days", id: auditViewer, method: "GET", path: "/api/audit/events?from=" + rfc(-93*24*time.Hour) + "&to=" + rfc(0),
			status: 400, code: "AUDIT_RANGE_TOO_LONG", details: map[string]any{"max": float64(92)}},
		{name: "id", id: auditViewer, method: "GET", path: "/api/audit/events/abc", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "id"}},
		{name: "occurred_at", id: auditViewer, method: "GET", path: "/api/audit/events/1?occurred_at=garbage", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "occurred_at"}},
		{name: "unknown event", id: auditViewer, method: "GET", path: "/api/audit/events/99999999", status: 404, code: "AUDIT_EVENT_NOT_FOUND"},
	})
}
