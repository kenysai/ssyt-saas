//go:build integration

package apitest

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// migrationTx runs fn in a transaction that is rolled back, so that a test can take a migration down and up again
// without leaving the test database in another shape.
func migrationTx(t *testing.T, env *testutil.Env, fn func(ctx context.Context, tx pgx.Tx, exec func(q string, args ...any))) {
	t.Helper()
	ctx := context.Background()
	tx, err := env.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%.100s: %v", q, err)
		}
	}
	fn(ctx, tx, exec)
}

// Migration 000140 run for real over a library that has rows already: each batch id gets a batch row (headers = the
// union of the keys of its rows, no public column, the oldest created_at as its date), and the rows are tied to it.
// The recruit:archive-view permission goes to the roles that manage the library, and to nobody else.
func TestArchiveBatchesMigrationBackfillsAndGrants(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_recruit_archive_batches.up.sql")
	down := testutil.ReadMigration(t, "*_recruit_archive_batches.down.sql")

	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ('t_arch_mgr', 'archive manager', '', false, 'all', 'all'), ('t_arch_other', 'other', '', false, 'all', 'all') ON CONFLICT (code) DO NOTHING`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_arch_mgr' AND p.code = 'recruit:archive' ON CONFLICT DO NOTHING`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_arch_other' AND p.code = 'recruit:view' ON CONFLICT DO NOTHING`)

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down)
		// the library as it was: rows with no batch row, one of them whose data is not an object
		exec(`INSERT INTO resume_archive (phone_norm, name, source_sheet, data, import_batch, created_at) VALUES
			('13800000001', 'A', 's1', '{"日期": "2023-01-01", "岗位": "Java"}', 'old-1', '2023-02-01 00:00+00'),
			('13800000002', 'B', 's1', '{"岗位": "Go", "备注": "x"}',          'old-1', '2023-01-15 00:00+00'),
			('13800000003', 'C', 's2', '["not", "an", "object"]',             'old-2', '2024-05-05 00:00+00')`)
		exec(up)

		type batch struct {
			rows            int
			headers, public []string
			importer        *string
			oldest          string
			expires         *string
			filename, kind  string
			sha             *string
		}
		read := func(id string) batch {
			var b batch
			if err := tx.QueryRow(ctx, `SELECT row_count, headers, public_fields, imported_by_user_id,
					to_char(imported_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), expires_at::text, filename, source_kind, file_sha256
				FROM resume_archive_batches WHERE id = $1`, id).
				Scan(&b.rows, &b.headers, &b.public, &b.importer, &b.oldest, &b.expires, &b.filename, &b.kind, &b.sha); err != nil {
				t.Fatalf("batch %s: %v", id, err)
			}
			return b
		}
		one := read("old-1")
		sort.Strings(one.headers)
		if one.rows != 2 || strings.Join(one.headers, ",") != "备注,岗位,日期" {
			t.Errorf("old-1: rows=%d headers=%v (the keys of its rows, once each)", one.rows, one.headers)
		}
		if len(one.public) != 0 || one.importer != nil || one.expires != nil || one.sha != nil {
			t.Errorf("old-1 must open nothing and know nothing of its importer: %+v", one)
		}
		if one.oldest != "2023-01-15" {
			t.Errorf("old-1 is dated by its oldest row, got %s", one.oldest)
		}
		two := read("old-2")
		if two.rows != 1 || len(two.headers) != 0 || len(two.public) != 0 {
			t.Errorf("old-2 (data was not an object, now {}): %+v", two)
		}
		var data string
		if err := tx.QueryRow(ctx, `SELECT data::text FROM resume_archive WHERE phone_norm = '13800000003'`).Scan(&data); err != nil || data != "{}" {
			t.Errorf("a data that is no object becomes {}: %q %v", data, err)
		}

		// the rows are tied to their batch, and the table refuses what is not an object
		if _, err := tx.Exec(ctx, `SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO resume_archive (phone_norm, data, import_batch) VALUES ('13800000009', '{}', 'no-such-batch')`); err == nil {
			t.Error("a row of an unknown batch must be refused")
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO resume_archive (phone_norm, data, import_batch) VALUES ('13800000009', '[]', 'old-1')`); err == nil {
			t.Error("a data that is not an object must be refused")
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		// deleting a batch takes its rows with it
		exec(`DELETE FROM resume_archive_batches WHERE id = 'old-1'`)
		var left int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM resume_archive`).Scan(&left); err != nil || left != 1 {
			t.Errorf("rows left after deleting old-1: %d %v", left, err)
		}

		// who got the new permission
		holders := func() string {
			rows, err := tx.Query(ctx, `SELECT r.code FROM role_permissions rp JOIN roles r ON r.id = rp.role_id
				JOIN permissions p ON p.id = rp.permission_id WHERE p.code = 'recruit:archive-view' ORDER BY r.code`)
			if err != nil {
				t.Fatal(err)
			}
			codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			return strings.Join(codes, ",")
		}
		// (other tests leave roles of their own behind, so the list is checked for who must and must not be on it)
		// hr and hr_director already hold the code from 000207, so they are not part of the "must not" set: this
		// migration only hands it out again to whoever held recruit:archive.
		got := "," + holders() + ","
		for _, must := range []string{"admin", "t_arch_mgr", "t_full"} {
			if !strings.Contains(got, ","+must+",") {
				t.Errorf("recruit:archive-view must go to %s (it held recruit:archive or is the administrator): %s", must, got)
			}
		}
		for _, mustNot := range []string{"t_arch_other", "t_rec_own", "t_rec_view"} {
			if strings.Contains(got, ","+mustNot+",") {
				t.Errorf("recruit:archive-view must not go to %s (it did not hold recruit:archive): %s", mustNot, got)
			}
		}

		// and down takes all of it away again, the rows staying
		exec(`DELETE FROM resume_archive_batches`)
		exec(down)
		var tbl *string
		if err := tx.QueryRow(ctx, `SELECT to_regclass('resume_archive_batches')::text`).Scan(&tbl); err != nil || tbl != nil {
			t.Errorf("down must drop the batch table: %v %v", tbl, err)
		}
		var perm int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM permissions WHERE code = 'recruit:archive-view'`).Scan(&perm); err != nil || perm != 0 {
			t.Errorf("down must remove the permission: %d %v", perm, err)
		}
	})
}

// Migration 000141 run for real: a candidate of the pipeline that still carries reserve fields is cleaned, an
// oversized or malformed tag list is cut to the limit, and afterwards the database refuses both.
func TestPoolConstraintsMigrationCleansAndGuards(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_recruit_pool_constraints.up.sql")
	down := testutil.ReadMigration(t, "*_recruit_pool_constraints.down.sql")
	stale := env.Candidate(t, "Stale", 0, "")
	pooled := env.Candidate(t, "Pooled", 0, "")
	long := env.Candidate(t, "LongTags", 0, "")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down)
		exec(`UPDATE candidates SET reserve_reason = 'left over', reserve_direction = '后端', reserve_note = 'n',
			reserve_tags = '["Go"]', reserved_by_user_id = 'u' WHERE id = $1`, stale)
		exec(`UPDATE candidates SET candidate_scope = 'pool', reserved_at = now(), reserve_reason = 'kept', reserve_tags = '["Go","K8s"]' WHERE id = $1`, pooled)
		exec(`UPDATE candidates SET candidate_scope = 'pool', reserved_at = now(),
			reserve_tags = (SELECT jsonb_agg('t' || g) FROM generate_series(1, 25) g) WHERE id = $1`, long)
		exec(up)

		var reason, dir, note, by *string
		var tags string
		if err := tx.QueryRow(ctx, `SELECT reserve_reason, reserve_direction, reserve_note, reserved_by_user_id, reserve_tags::text FROM candidates WHERE id = $1`, stale).
			Scan(&reason, &dir, &note, &by, &tags); err != nil {
			t.Fatal(err)
		}
		if reason != nil || dir != nil || note != nil || by != nil || tags != "[]" {
			t.Errorf("a pipeline candidate keeps no reserve field: %v %v %v %v %s", reason, dir, note, by, tags)
		}
		var kept, cut int
		if err := tx.QueryRow(ctx, `SELECT jsonb_array_length(reserve_tags) FROM candidates WHERE id = $1`, pooled).Scan(&kept); err != nil || kept != 2 {
			t.Errorf("a pool candidate is left alone: %d %v", kept, err)
		}
		if err := tx.QueryRow(ctx, `SELECT jsonb_array_length(reserve_tags) FROM candidates WHERE id = $1`, long).Scan(&cut); err != nil || cut != 20 {
			t.Errorf("25 tags are cut to 20: %d %v", cut, err)
		}

		refuse := func(what, q string, args ...any) {
			t.Helper()
			if _, err := tx.Exec(ctx, `SAVEPOINT g`); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, q, args...); err == nil {
				t.Errorf("the database must refuse %s", what)
			}
			if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT g`); err != nil {
				t.Fatal(err)
			}
		}
		refuse("a note on a pipeline candidate", `UPDATE candidates SET reserve_note = 'x' WHERE id = $1`, stale)
		refuse("a reserve tag on a pipeline candidate", `UPDATE candidates SET reserve_tags = '["x"]' WHERE id = $1`, stale)
		refuse("21 tags", `UPDATE candidates SET reserve_tags = (SELECT jsonb_agg('t' || g) FROM generate_series(1, 21) g) WHERE id = $1`, pooled)
		refuse("tags that are not an array", `UPDATE candidates SET reserve_tags = '{"a":1}' WHERE id = $1`, pooled)
		var index int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE indexname = 'idx_timeline_pool_activated'`).Scan(&index); err != nil || index != 1 {
			t.Errorf("the activation index: %d %v", index, err)
		}
	})
}
