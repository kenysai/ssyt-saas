//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000241 turns the hand-kept list of cities into a preference over the dictionary. It is run for real here
// (down, then up) over the row shapes production holds: a name the dictionary carries, the one name that is both a
// province and a city under it (吉林), a name somebody typed in by hand, and a row that already carries a code. The
// harness replays the same file after a reset (it is written to be replayable), so a second run is checked here too.
func TestBaseCitiesDistrictMigrationLinksAndKeepsTheRest(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_base_cities_district.up.sql")
	down := testutil.ReadMigration(t, "*_base_cities_district.down.sql")

	type row struct {
		name      string
		code      *string
		sortOrder int
	}
	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		read := func() []row {
			t.Helper()
			rows, err := tx.Query(ctx, `SELECT name, district_code, sort_order FROM base_cities ORDER BY sort_order`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []row
			for rows.Next() {
				var r row
				if err := rows.Scan(&r.name, &r.code, &r.sortOrder); err != nil {
					t.Fatal(err)
				}
				out = append(out, r)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			return out
		}
		code := func(rows []row, name string) *string {
			t.Helper()
			for _, r := range rows {
				if r.name == name {
					return r.code
				}
			}
			t.Fatalf("%s is not in the list: %v", name, rows)
			return nil
		}
		value := func(c *string) string {
			if c == nil {
				return "none"
			}
			return *c
		}

		exec(down) // the schema before the migration: a name and nothing else
		exec(`TRUNCATE base_cities RESTART IDENTITY`)
		exec(`INSERT INTO base_cities (name, sort_order) VALUES
			('北京', 10),
			('吉林', 20),
			(' 杭州 ', 30),
			('T-Not-In-Dictionary', 40)`)

		exec(up) // links by name: the city level first, then the provinces that are a whole region

		got := read()
		if len(got) != 4 {
			t.Fatalf("the migration changed the number of rows: %v", got)
		}
		// 吉林 is a province (220000) and a city under it (220200): the name means the city
		if c := value(code(got, "吉林")); c != "220200" {
			t.Errorf("吉林 = %s, want 220200", c)
		}
		// 北京 is a whole region: level 1 is the answer for a name that has no city level
		if c := value(code(got, "北京")); c != "110000" {
			t.Errorf("北京 = %s, want 110000", c)
		}
		// a linked row is written with the dictionary's own spelling
		if c := value(code(got, "杭州")); c != "330100" {
			t.Errorf("杭州 = %s, want 330100 (and its name trimmed to the dictionary's)", c)
		}
		// a name the dictionary does not know keeps its text: the row is not lost, it is "not in the dictionary"
		if c := code(got, "T-Not-In-Dictionary"); c != nil {
			t.Errorf("a hand-typed name was linked to %s", value(c))
		}

		// one row per city
		exec(`SAVEPOINT dup_city`)
		if _, err := tx.Exec(ctx, `INSERT INTO base_cities (district_code, name, sort_order) VALUES ('330100', 'T-Dup', 50)`); err == nil {
			t.Error("a second row for the same city was accepted")
		}
		exec(`ROLLBACK TO SAVEPOINT dup_city`)
		// ... and the run never overwrites a link: a row that already has a code keeps it (and is served under the
		// dictionary's name for it, which is the second, later statement of the migration)
		exec(`UPDATE base_cities SET district_code = '530500' WHERE name = 'T-Not-In-Dictionary'`)
		exec(up)
		got = read()
		if len(got) != 4 {
			t.Fatalf("the second run changed the number of rows: %v", got)
		}
		if value(code(got, "吉林")) != "220200" || value(code(got, "杭州")) != "330100" || value(code(got, "北京")) != "110000" {
			t.Errorf("the second run changed a link: %v", got)
		}
		if value(code(got, "保山")) != "530500" {
			t.Errorf("the row that already had a code was not kept: %v", got)
		}
	})
}
