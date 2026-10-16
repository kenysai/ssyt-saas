//go:build integration

package apitest

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// 200,000 events in the current month: the filters people use must be answered from indexes, and the list must stay
// well under 200 ms.
func TestAuditListStaysFastOnALargeTable(t *testing.T) {
	env := testutil.New(t)
	ctx := context.Background()
	env.Exec(t, `INSERT INTO audit_events (occurred_at, category, action, outcome, user_id, user_name, ip, method, route, path, resource, resource_id, status, duration_ms)
		SELECT m.s + (g::float8 / 200000) * (now() - m.s), 'read', 'list',
		       CASE WHEN g % 100 = 0 THEN 'denied' ELSE 'success' END,
		       'user-' || (g % 500), 'User ' || (g % 500),
		       ('10.' || (g % 250) || '.' || (g % 7) || '.1')::inet,
		       'GET', '/api/res' || (g % 50), '/api/res' || (g % 50), 'res' || (g % 50), (g % 1000)::text,
		       CASE WHEN g % 100 = 0 THEN 403 ELSE 200 END, g % 90
		FROM generate_series(1, 200000) g, (SELECT date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS s) m`)
	env.Exec(t, `ANALYZE audit_events`)

	// Plans: literal bounds so partitions prune at plan time, exactly the shape of the viewer's query.
	from := time.Now().Add(-6 * 24 * time.Hour).UTC().Format("2006-01-02 15:04:05+00")
	to := time.Now().Add(time.Hour).UTC().Format("2006-01-02 15:04:05+00")
	base := `SELECT id, occurred_at, category, action, outcome, user_id FROM audit_events WHERE occurred_at >= '` + from + `' AND occurred_at <= '` + to + `'`
	filters := map[string]string{
		"user":        ` AND user_id = 'user-7'`,
		"resource":    ` AND (resource = 'res7' OR resource LIKE 'res7/%')`,
		"not-success": ` AND outcome = 'denied'`,
		"ip":          ` AND ip = '10.7.3.1'::inet`,
		"none":        ``,
	}
	data := partitionName(time.Now())
	for name, f := range filters {
		rows, err := env.Pool.Query(ctx, `EXPLAIN `+base+f+` ORDER BY occurred_at DESC, id DESC LIMIT 51`)
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		for rows.Next() {
			var line string
			rows.Scan(&line)
			plan.WriteString(line + "\n")
		}
		rows.Close()
		if strings.Contains(plan.String(), "Seq Scan on "+data) {
			t.Errorf("%s filter scans the whole %s:\n%s", name, data, plan.String())
		}
	}

	// End to end through the API
	queries := map[string]string{
		"user":        "?user=user-7",
		"resource":    "?resource=res7",
		"not-success": "?outcome=denied",
		"ip":          "?ip=10.7.3.1",
		"none":        "",
		"user+cat":    "?user=user-7&category=read",
	}
	first := viewerList(t, env, "")
	queries["page 2"] = "?cursor=" + url.QueryEscape(first.NextCursor)
	for name, q := range queries {
		viewerList(t, env, q) // warm up the connection and the statement cache
		start := time.Now()
		p := viewerList(t, env, q)
		if d := time.Since(start); d > 200*time.Millisecond {
			t.Errorf("%s: the list took %v, want under 200ms", name, d)
		}
		if len(p.Items) == 0 {
			t.Errorf("%s: no rows", name)
		}
	}
}
