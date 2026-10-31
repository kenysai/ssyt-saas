//go:build integration

package apitest

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000053 run for real: the down migration brings back the old shape (name + alias + sort_order), old rows
// are written, the up migration merges the alias into the name. Everything happens in one transaction that is rolled
// back, so the test database keeps its schema.
func TestWorkplaceMigrationMergesTheAliasIntoTheName(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	other := env.Company(t, "Beta", "B", 3, 1)
	up := testutil.ReadMigration(t, "*_workplace_type.up.sql")
	down := testutil.ReadMigration(t, "*_workplace_type.down.sql")

	ctx := context.Background()
	tx, err := env.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%.80s: %v", q, err)
		}
	}
	// 000213 replaced the per-company name index with a global one, and 000053's down migration drops it by name:
	// put the old index back so the replay starts from the schema 000053 was written against (the transaction is
	// rolled back, so this does not touch the test database).
	exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_workplaces_company_name_unique ON workplaces (company_id, lower(name)) WHERE deleted_at IS NULL`)
	exec(`DROP INDEX IF EXISTS uq_workplaces_name_key`) // 000213 made names unique across companies; this scenario predates it
	exec(down)
	old := func(company int, name, alias string, deleted bool) int {
		t.Helper()
		var id int
		if err := tx.QueryRow(ctx, `INSERT INTO workplaces (company_id, name, alias, sort_order, deleted_at)
			VALUES ($1, $2, $3, 5, CASE WHEN $4 THEN NOW() END) RETURNING id`, company, name, alias, deleted).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	hq := old(cid, "上海总部", "陆家嘴", false)    // the alias becomes the name
	plain := old(cid, "北京办公室", "", false)   // no alias: unchanged
	clash := old(cid, "深圳", "北京办公室", false) // the alias is another workplace's name: name kept
	first := old(cid, "杭州一", "西湖", false)   // two workplaces with one alias: the older one gets it
	second := old(cid, "杭州二", " 西湖 ", false)
	same := old(cid, "成都", "成 都", false)         // the alias is the name written differently: unchanged
	beta := old(other, "Beta 办公室", "陆家嘴", false) // another company may use the same name
	gone := old(cid, "旧址", "陆家嘴", true)          // deleted: loses to the live one, keeps its name
	park := old(cid, "Tech Park", "", false)     // the same name ignoring spaces: the newer one is renamed
	park2 := old(cid, "TechPark", "", false)
	dirty := old(cid, "南"+nbsp+"京"+ideoSp, "", false) // stored clean

	exec(up)

	exp := map[int]string{
		hq: "陆家嘴", plain: "北京办公室", clash: "深圳", first: "西湖", second: "杭州二", same: "成都",
		beta: "陆家嘴", gone: "旧址", park: "Tech Park", park2: "TechPark (" + itoa(park2) + ")", dirty: "南 京",
	}
	type row struct {
		ID         int
		Name, Type string
	}
	rows, err := tx.Query(ctx, `SELECT id, name, type FROM workplaces`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(exp) {
		t.Fatalf("%d rows after the migration, want %d", len(got), len(exp))
	}
	for _, g := range got {
		if g.Name != exp[g.ID] || g.Type != "own" {
			t.Errorf("workplace %d: name=%q type=%q, want name=%q type=own", g.ID, g.Name, g.Type, exp[g.ID])
		}
	}
	var cols int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'workplaces' AND column_name IN ('alias', 'sort_order')`).Scan(&cols); err != nil {
		t.Fatal(err)
	}
	if cols != 0 {
		t.Fatal("alias / sort_order survived the migration")
	}
	// the name is unique per company among live rows, ignoring case and spaces; the type only takes own / isv / onsite (the last since migration 000202)
	exec(`SAVEPOINT s`)
	if _, err := tx.Exec(ctx, `INSERT INTO workplaces (company_id, name) VALUES ($1, 'TECH  PARK')`, cid); err == nil {
		t.Fatal("a duplicate name was accepted after the migration")
	}
	exec(`ROLLBACK TO SAVEPOINT s`)
	exec(`SAVEPOINT s2`)
	if _, err := tx.Exec(ctx, `INSERT INTO workplaces (company_id, name, type) VALUES ($1, 'X', '我司')`, cid); err == nil {
		t.Fatal("a type other than own / isv / onsite was accepted")
	}
	exec(`ROLLBACK TO SAVEPOINT s2`)
	exec(`INSERT INTO workplaces (company_id, name, type) VALUES ($1, 'TECH  PARK', 'isv')`, other)
}

// Migration 000053 again, on the two cases it got wrong: it reported a deleted workplace whose alias collides (only
// live workplaces matter: a deleted one simply keeps its name), and it renamed a duplicate name to "name (id)"
// without checking that the new name is free, so a workplace already called that made the unique index fail. The
// notices are read from a connection of its own; the transaction is rolled back.
func TestWorkplaceMigrationReportsLiveRowsOnlyAndPicksAFreeSuffix(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	up := testutil.ReadMigration(t, "*_workplace_type.up.sql")
	down := testutil.ReadMigration(t, "*_workplace_type.down.sql")

	ctx := context.Background()
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	var notices []string
	cfg.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) { notices = append(notices, n.Message) }
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%.80s: %v", q, err)
		}
	}
	// 000213 replaced the per-company name index with a global one, and 000053's down migration drops it by name:
	// put the old index back so the replay starts from the schema 000053 was written against (the transaction is
	// rolled back, so this does not touch the test database).
	exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_workplaces_company_name_unique ON workplaces (company_id, lower(name)) WHERE deleted_at IS NULL`)
	exec(`DROP INDEX IF EXISTS uq_workplaces_name_key`) // 000213 made names unique across companies; this scenario predates it
	exec(down)
	old := func(name, alias string, deleted bool) int {
		t.Helper()
		var id int
		if err := tx.QueryRow(ctx, `INSERT INTO workplaces (company_id, name, alias, deleted_at)
			VALUES ($1, $2, $3, CASE WHEN $4 THEN NOW() END) RETURNING id`, cid, name, alias, deleted).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	old("上海", "", false)
	gone := old("旧址", "上海", true) // deleted, its alias is a live workplace's name: nothing to report
	old("Park", "", false)
	dup := old("Pa rk", "", false)                     // the same name as Park, but for a space: renamed
	taken := old("Pa rk ("+itoa(dup)+")", "", false)   // ... and the name it would get is taken
	taken2 := old("PaRk ("+itoa(dup)+"-2)", "", false) // ... and so is the next one (ignoring case and spaces)
	notices = nil

	exec(up)

	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM workplaces WHERE id = $1`, dup).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if want := "Pa rk (" + itoa(dup) + "-3)"; name != want {
		t.Fatalf("the duplicate was renamed to %q, want %q", name, want)
	}
	for _, id := range []int{taken, taken2} {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM workplaces WHERE id = $1 AND name LIKE '%(' || $2 || '%'`, id, itoa(dup)).Scan(&n); err != nil || n != 1 {
			t.Fatalf("workplace %d lost its name (%v)", id, err)
		}
	}
	joined := strings.Join(notices, "\n")
	if strings.Contains(joined, "workplace "+itoa(gone)+":") {
		t.Errorf("a deleted workplace was reported:\n%s", joined)
	}
	if !strings.Contains(joined, `renamed to "Pa rk (`+itoa(dup)+`-3)"`) {
		t.Errorf("the rename is not reported as it was done:\n%s", joined)
	}
}
