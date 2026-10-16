//go:build integration

package apitest

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/testutil"
)

func partitionName(t time.Time) string { return "audit_events_" + t.UTC().Format("200601") }

func relExists(t *testing.T, env *testutil.Env, name string) bool {
	t.Helper()
	return env.QueryInt(t, `SELECT count(*) FROM pg_class WHERE relname = $1 AND relkind = 'r'`, name) == 1
}

// makeMonth creates the partition of the month containing at and puts n rows of user marker into it. It returns the
// partition name; the partition is dropped again when the test ends.
func makeMonth(t *testing.T, env *testutil.Env, at time.Time, n int, marker string) string {
	t.Helper()
	from := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	name := partitionName(from)
	if relExists(t, env, name) {
		t.Fatalf("partition %s already exists", name)
	}
	env.Exec(t, fmt.Sprintf(`CREATE TABLE %s PARTITION OF audit_events FOR VALUES FROM ('%s') TO ('%s')`,
		name, from.Format("2006-01-02 15:04:05+00"), from.AddDate(0, 1, 0).Format("2006-01-02 15:04:05+00")))
	t.Cleanup(func() { env.Exec(t, `DROP TABLE IF EXISTS `+name) })
	if n > 0 {
		env.Exec(t, `INSERT INTO audit_events (occurred_at, category, action, outcome, user_id, route, path, status)
			SELECT $1::timestamptz + (g || ' minutes')::interval, 'read', 'list', 'success', $2, '/api/x', '/api/x/' || g, 200
			FROM generate_series(1, $3::int) g`, from, marker, n)
	}
	return name
}

func maintainer(env *testutil.Env, days int, archive string) *audit.Maintainer {
	return &audit.Maintainer{Pool: env.Pool, Recorder: env.Audit, RetentionDays: days, ArchiveDir: archive}
}

// ---- the table protects itself ----

func TestAuditEventsAreAppendOnly(t *testing.T) {
	env := testutil.New(t)
	id := seedAudit(t, env, seedEvent{UserID: "keep", Summary: "original"})
	ctx := context.Background()

	if _, err := env.Pool.Exec(ctx, `UPDATE audit_events SET summary = 'tampered' WHERE id = $1`, id); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("UPDATE through the parent: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `DELETE FROM audit_events WHERE id = $1`, id); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("DELETE through the parent: %v", err)
	}
	child := partitionName(time.Now())
	if _, err := env.Pool.Exec(ctx, `UPDATE `+child+` SET summary = 'tampered'`); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("UPDATE directly on the partition: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `DELETE FROM `+child); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("DELETE directly on the partition: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `UPDATE audit_events SET summary = 'tampered' WHERE false`); err != nil && !strings.Contains(err.Error(), "append-only") {
		t.Errorf("unexpected: %v", err)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE id = $1 AND summary = 'original'`, id); n != 1 {
		t.Fatal("the row changed")
	}
	// inserting is of course allowed, and so is dropping a whole old partition (that is how retention works)
	seedAudit(t, env, seedEvent{UserID: "more"})
	name := makeMonth(t, env, time.Date(2001, 5, 10, 0, 0, 0, 0, time.UTC), 3, "doomed")
	env.Exec(t, `DROP TABLE `+name)
	if relExists(t, env, name) {
		t.Error("dropping a partition must work")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE user_id IN ('keep','more')`); n != 2 {
		t.Errorf("dropping one partition must leave the others alone, found %d rows", n)
	}
}

// An insert never fails for lack of a partition: the DEFAULT partition catches it.
func TestAuditEventOutsideEveryPartitionStillStores(t *testing.T) {
	env := testutil.New(t)
	seedAudit(t, env, seedEvent{At: time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), UserID: "ancient"})
	seedAudit(t, env, seedEvent{At: time.Now().AddDate(5, 0, 0), UserID: "future"})
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events_default WHERE user_id IN ('ancient','future')`); n != 2 {
		t.Errorf("rows outside every partition must land in the default partition, found %d", n)
	}
}

// ---- the legacy trail ----

func TestAuditWriteAuditAlsoLandsInTheSystemWideTrail(t *testing.T) {
	env := testutil.New(t)
	id := newPasswordlessAccount(t, env, "invitee")
	invite(t, env, id)

	if n := env.QueryInt(t, `SELECT count(*) FROM auth_audit_log WHERE event = 'invitation.created' AND target_user_id = $1`, id); n != 1 {
		t.Fatalf("the legacy row stays: %d", n)
	}
	rows := auditRowsNow(t, env, "action = 'invitation.created'") // written in the same transaction: no flush
	if len(rows) != 1 {
		t.Fatalf("want one mirrored row, got %d", len(rows))
	}
	r := rows[0]
	if r.Category != "security" || s(r.UserID) != "dev_user" || r.Resource != "users" || s(r.ResourceID) != id || r.Outcome != "success" {
		t.Errorf("%+v", r)
	}
	if _, ok := r.Details["expires_at"]; !ok {
		t.Errorf("the detail is kept: %v", r.Details)
	}
	// and the request itself is a second, separate row (an invitation was asked for)
	if len(auditRows(t, env, "action = 'invite'")) != 1 {
		t.Error("the request row")
	}
}

func TestAuditOutOfBandEventsAreInTheSameView(t *testing.T) {
	env := testutil.New(t)
	emptyInstall(t, env)
	p := auth.NewProvisioner(env.Pool, auth.NewInvitationService(env.Pool))
	id, _, created, err := p.EnsureFirstAdmin(context.Background(), "root")
	if err != nil || !created {
		t.Fatal(err)
	}
	if _, _, _, err := p.Recover(context.Background(), "root", true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ event, actor string }{
		{"first_admin.created", "system"}, {"passkeys.revoked", "admin-recover"},
		{"invitation.created", "system"}, {"invitation.created", "admin-recover"}, // the first link and the recovery link
	} {
		rows := auditRowsNow(t, env, "action = $1 AND user_id = $2", want.event, want.actor)
		if len(rows) != 1 || s(rows[0].ResourceID) != id || rows[0].Category != "security" {
			t.Errorf("%s by %s: %+v", want.event, want.actor, rows)
		}
	}
}

// The migration copies the old trail once.
func TestAuditMigrationBackfillsTheLegacyTrail(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO auth_audit_log (event, actor, target_user_id, detail, created_at) VALUES
		('invitation.created', 'admin-1', 'u-1', '{"expires_at":"x"}', '2024-03-01 10:00:00+00'),
		('passkeys.revoked', 'admin-recover', 'u-2', '{"removed":2}', '2024-03-02 10:00:00+00'),
		('first_admin.created', 'system', 'u-3', NULL, '2024-03-03 10:00:00+00')`)

	sql := testutil.ReadMigration(t, "*_audit_events.up.sql")
	marker := "-- ==== backfill ===="
	i := strings.Index(sql, marker)
	if i < 0 {
		t.Fatalf("the migration lost its %q marker", marker)
	}
	env.Exec(t, sql[i+len(marker):])

	rows := auditRowsNow(t, env, "summary = 'migrated from auth_audit_log'")
	if len(rows) != 3 {
		t.Fatalf("the backfill must copy every legacy row: got %d of 3", len(rows))
	}
	if r := rows[1]; r.Action != "passkeys.revoked" || s(r.UserID) != "admin-recover" || s(r.ResourceID) != "u-2" || r.Category != "security" ||
		r.Outcome != "success" || r.Details["removed"] != float64(2) {
		t.Errorf("mapping: %+v", r)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE occurred_at = '2024-03-02 10:00:00+00'`); n != 1 {
		t.Error("the original time is kept")
	}
	if got, legacy := env.QueryInt(t, `SELECT count(*) FROM audit_events`), env.QueryInt(t, `SELECT count(*) FROM auth_audit_log`); got != legacy {
		t.Errorf("%d audit rows for %d legacy rows", got, legacy)
	}
}

// ---- partitions and retention ----

func TestAuditMaintainerCreatesTheComingMonths(t *testing.T) {
	env := testutil.New(t)
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= 2; i++ {
		env.Exec(t, `DROP TABLE IF EXISTS `+partitionName(first.AddDate(0, i, 0)))
	}
	t.Cleanup(func() { _ = maintainer(env, 365, "").RunOnce(context.Background(), time.Now()) })

	m := maintainer(env, 365, "")
	for run := 0; run < 2; run++ { // twice: it is idempotent
		if err := m.RunOnce(context.Background(), now); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
	}
	for i := 0; i <= 2; i++ {
		month := first.AddDate(0, i, 0)
		if !relExists(t, env, partitionName(month)) {
			t.Fatalf("partition %s missing", partitionName(month))
		}
		var bound string
		if err := env.Pool.QueryRow(context.Background(), `SELECT pg_get_expr(c.relpartbound, c.oid) FROM pg_class c WHERE relname = $1`, partitionName(month)).Scan(&bound); err != nil {
			t.Fatal(err)
		}
		wantFrom, wantTo := month.Format("2006-01-02 15:04:05+00"), month.AddDate(0, 1, 0).Format("2006-01-02 15:04:05+00")
		if !strings.Contains(bound, wantFrom) || !strings.Contains(bound, wantTo) {
			t.Errorf("%s bounds %q, want UTC %s .. %s", partitionName(month), bound, wantFrom, wantTo)
		}
	}
	// an event of next month lands in next month's partition, not in the default one
	next := first.AddDate(0, 1, 5)
	seedAudit(t, env, seedEvent{At: next, UserID: "next-month"})
	var tbl string
	env.Pool.QueryRow(context.Background(), `SELECT tableoid::regclass::text FROM audit_events WHERE user_id = 'next-month'`).Scan(&tbl)
	if tbl != partitionName(next) {
		t.Errorf("stored in %s, want %s", tbl, partitionName(next))
	}
}

func TestAuditMaintainerPurgesOnlyWholeExpiredMonths(t *testing.T) {
	env := testutil.New(t)
	now := time.Now().UTC()
	old := makeMonth(t, env, time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), 5, "ancient")
	recent := now.AddDate(0, 0, -100)
	var keepName string
	if rel := partitionName(recent); relExists(t, env, rel) {
		keepName = rel
		seedAudit(t, env, seedEvent{At: recent, UserID: "recent"})
	} else {
		keepName = makeMonth(t, env, recent, 2, "recent")
	}
	seedAudit(t, env, seedEvent{UserID: "today"})

	if err := maintainer(env, 365, "").RunOnce(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if relExists(t, env, old) {
		t.Fatal("a partition older than the retention period must be dropped")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE user_id = 'ancient'`); n != 0 {
		t.Errorf("%d rows of the dropped month remain", n)
	}
	if !relExists(t, env, keepName) || !relExists(t, env, partitionName(now)) {
		t.Fatal("months inside the retention period must stay")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE user_id = 'recent'`); n == 0 {
		t.Error("events inside the retention period must survive")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE user_id = 'today'`); n != 1 {
		t.Errorf("today's event must survive, found %d", n)
	}

	// the purge itself is on record, written before RunOnce returned
	rows := auditRowsNow(t, env, "action = 'audit.purge'")
	if len(rows) != 1 || rows[0].Category != "security" || rows[0].Details["partition"] != old || rows[0].Details["rows"] != float64(5) {
		t.Fatalf("purge event: %+v", rows)
	}
}

// 90 days is below the floor: events are kept at least 180 days.
func TestAuditRetentionHasAFloorOfSixMonths(t *testing.T) {
	env := testutil.New(t)
	now := time.Now().UTC()
	ancient := makeMonth(t, env, now.AddDate(0, 0, -260), 2, "older-than-floor")

	// a partition entirely older than 90 days but younger than 180: must survive a "90 days" setting
	mid := now.AddDate(0, 0, -150)
	midStart := time.Date(mid.Year(), mid.Month(), 1, 0, 0, 0, 0, time.UTC)
	if midStart.AddDate(0, 1, 0).After(now.AddDate(0, 0, -91)) {
		t.Skip("no whole month falls between 90 and 180 days ago today")
	}
	var midName string
	if rel := partitionName(mid); relExists(t, env, rel) {
		midName = rel
	} else {
		midName = makeMonth(t, env, mid, 2, "inside-floor")
	}

	if err := maintainer(env, 90, "").RunOnce(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if !relExists(t, env, midName) {
		t.Error("RETENTION_DAYS=90 is raised to 180: a month that is 150 days old must stay")
	}
	if relExists(t, env, ancient) {
		t.Error("a month older than 180 days goes")
	}
}

func TestAuditMaintainerArchivesBeforeDropping(t *testing.T) {
	env := testutil.New(t)
	old := makeMonth(t, env, time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), 7, "archived")
	dir := filepath.Join(t.TempDir(), "archive")

	if err := maintainer(env, 365, dir).RunOnce(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if relExists(t, env, old) {
		t.Fatal("the partition is dropped after it was archived")
	}
	f, err := os.Open(filepath.Join(dir, old+".ndjson.gz"))
	if err != nil {
		t.Fatalf("no archive file: %v", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(gz)
	n := 0
	for sc.Scan() {
		var row map[string]any
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil || row["user_id"] != "archived" || row["id"] == nil {
			t.Fatalf("archive line %d: %v %s", n, err, sc.Text())
		}
		n++
	}
	if n != 7 {
		t.Errorf("archived %d of 7 rows", n)
	}
	if rows := auditRowsNow(t, env, "action = 'audit.purge'"); len(rows) != 1 || rows[0].Details["archive"] != old+".ndjson.gz" {
		t.Errorf("the purge event names the archive: %+v", rows)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("no temp files left behind: %v", entries)
	}
}

// Never drop what could not be archived.
func TestAuditMaintainerKeepsWhatItCouldNotArchive(t *testing.T) {
	env := testutil.New(t)
	old := makeMonth(t, env, time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), 4, "precious")
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := maintainer(env, 365, filepath.Join(blocker, "archive")).RunOnce(context.Background(), time.Now())
	if err == nil {
		t.Fatal("an archive that cannot be written is an error")
	}
	if !relExists(t, env, old) || env.QueryInt(t, `SELECT count(*) FROM audit_events WHERE user_id = 'precious'`) != 4 {
		t.Fatal("the partition must be kept when archiving failed")
	}
}

func TestAuditMaintainerOneInstanceAtATime(t *testing.T) {
	env := testutil.New(t)
	old := makeMonth(t, env, time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), 1, "locked")
	ctx := context.Background()
	other, err := env.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	release := func() {
		if !released {
			released = true
			other.Exec(ctx, `SELECT pg_advisory_unlock($1)`, int64(audit.MaintainLockKey))
			other.Release()
		}
	}
	defer release()
	if _, err := other.Exec(ctx, `SELECT pg_advisory_lock($1)`, int64(audit.MaintainLockKey)); err != nil {
		t.Fatal(err)
	}
	if err := maintainer(env, 365, "").RunOnce(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if !relExists(t, env, old) {
		t.Fatal("while another instance holds the lock nothing is purged")
	}
	release()
	if err := maintainer(env, 365, "").RunOnce(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if relExists(t, env, old) {
		t.Fatal("once the lock is free the purge runs")
	}
}
