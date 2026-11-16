//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000236 builds the province/city dictionary out of a generated dataset, which is the one thing in the repo
// that no test can write by hand: a wrong or missing row is invisible until somebody cannot pick their city. The
// migration is replayed here (down, then up) and the tree it leaves is checked.
func TestDistrictsMigrationLeavesAWholeProvinceCityTree(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_districts.up.sql")
	down := testutil.ReadMigration(t, "*_districts.down.sql")
	// The dictionary is no longer on its own: employees (000237), candidates (000238), vacancies (000239),
	// workplaces (000240) and the settings list (000241) point at it, so the table cannot be dropped while those
	// columns exist. Every step that adds such a column has to take it down here too (and put it back before the
	// checks below, which need a whole schema). The down files run in the order the columns were added; the ups run
	// in reverse, after the dictionary is back.
	dependentDown := []string{
		testutil.ReadMigration(t, "*_employees_district.down.sql"),
		testutil.ReadMigration(t, "*_candidates_district.down.sql"),
		testutil.ReadMigration(t, "*_jobs_district.down.sql"),
		testutil.ReadMigration(t, "*_workplaces_district.down.sql"),
		testutil.ReadMigration(t, "*_base_cities_district.down.sql"),
	}
	dependentUp := []string{
		testutil.ReadMigration(t, "*_base_cities_district.up.sql"),
		testutil.ReadMigration(t, "*_workplaces_district.up.sql"),
		testutil.ReadMigration(t, "*_jobs_district.up.sql"),
		testutil.ReadMigration(t, "*_candidates_district.up.sql"),
		testutil.ReadMigration(t, "*_employees_district.up.sql"),
	}

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		for _, m := range dependentDown {
			exec(m)
		}
		exec(down) // back to the schema before the dictionary
		exec(up)
		for _, m := range dependentUp {
			exec(m)
		}

		one := func(q string, args ...any) int {
			t.Helper()
			var n int
			if err := tx.QueryRow(ctx, q, args...).Scan(&n); err != nil {
				t.Fatalf("%.60s: %v", q, err)
			}
			return n
		}

		// The shape: every province, a city list under most of them, and nothing in the wrong place.
		if got := one(`SELECT count(*) FROM districts WHERE level = 1`); got != 34 {
			t.Errorf("provinces: got %d, want 34", got)
		}
		if got := one(`SELECT count(*) FROM districts WHERE level = 2`); got < 300 {
			t.Errorf("cities: got %d, want at least 300", got)
		}
		if got := one(`SELECT count(*) FROM districts c WHERE c.level = 2 AND NOT EXISTS (SELECT 1 FROM districts p WHERE p.code = c.parent_code AND p.level = 1)`); got != 0 {
			t.Errorf("%d cities have no province above them", got)
		}
		// A city's province is the first two digits of its code: that is what makes the codes worth storing.
		if got := one(`SELECT count(*) FROM districts c JOIN districts p ON p.code = c.parent_code WHERE left(c.code, 2) <> left(p.code, 2)`); got != 0 {
			t.Errorf("%d cities hang under a province their code does not name", got)
		}
		// Names are the short ones a reader writes: a city is a name, not "…市".
		if got := one(`SELECT count(*) FROM districts WHERE name LIKE '%市'`); got != 0 {
			t.Errorf("%d names still end in 市", got)
		}
		// 吉林 is the one name that is both a province and a city under it; both must be there.
		if got := one(`SELECT count(*) FROM districts WHERE name = '吉林'`); got != 2 {
			t.Errorf("吉林: got %d rows, want 2 (province 220000 and city 220200)", got)
		}
		// The harbour cities that are a whole region: pickable, with nothing under them.
		if got := one(`SELECT count(*) FROM districts WHERE code IN ('810000', '820000') AND level = 1`); got != 2 {
			t.Errorf("香港/澳门: got %d rows at level 1, want 2", got)
		}
		// Taiwan does have cities in this dataset, so it is not a special case in the tree.
		if got := one(`SELECT count(*) FROM districts WHERE parent_code = '830000'`); got == 0 {
			t.Error("台湾 has no cities")
		}
		// Every city of the maintained base-city list must be findable by name, or the link migration (000241) would
		// leave the list behind.
		if got := one(`SELECT count(*) FROM base_cities b WHERE b.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM districts d WHERE text_key(d.name) = text_key(b.name))`); got != 0 {
			t.Errorf("%d maintained base cities are not in the dictionary", got)
		}
		// The unique rule ignores case and whitespace, per parent.
		if _, err := tx.Exec(ctx, `INSERT INTO districts (code, name, level, parent_code) VALUES ('339900', ' 杭州 ', 2, '330000')`); err == nil {
			t.Error("a city that only differs by spaces was accepted")
		}
	})
}
