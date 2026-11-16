//go:build integration

package apitest

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000238 adds the Base城市 code to candidates and matches the texts the dictionary knows, over data shaped
// like production's: the same city written with padding, a value that is only an alias, the "unknown" that is every
// candidate's default, an overseas city, and a name that is both a province and a city under it. What the migration
// matches must be matched exactly and what it does not must survive as text: the list of the leftovers is a person's
// job, so nothing is guessed here. The texts a code replaced do not come back on a rollback (that is what storing a
// code means), so the down/up replay is checked to be a working round trip.
func TestCandidateDistrictBackfillMigration(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_candidates_district.up.sql")
	down := testutil.ReadMigration(t, "*_candidates_district.down.sql")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down) // back to the schema before the column: candidates carry only their base_city text (NOT NULL, 未知)

		seq := 0
		candidate := func(city string) int {
			t.Helper()
			seq++
			var id int
			if err := tx.QueryRow(ctx, `INSERT INTO candidates (name, phone, base_city)
				VALUES ('候选人', $1, $2) RETURNING id`, fmt.Sprintf("138%08d", seq), city).Scan(&id); err != nil {
				t.Fatalf("candidate %q: %v", city, err)
			}
			return id
		}
		hangzhou := candidate("  杭州 ")         // padding is not a different city
		beijing := candidate("北京")              // a whole region: level 1, no city level
		hongkong := candidate("香港")             // likewise
		jilin := candidate("吉林")                // 220200 (city), not the province 220000 above it
		aba := candidate("阿坝藏族羌族自治州")      // a long name the dataset keeps whole
		hangzhouCity := candidate("杭州市")       // an alias: matched as little as possible
		unknownCity := candidate("未知")          // the default: "unknown", not a city
		overseas := candidate("London")
		english := candidate("New York")

		exec(up)

		code := func(id int) (string, string) {
			t.Helper()
			var code, city *string
			if err := tx.QueryRow(ctx, `SELECT district_code, base_city FROM candidates WHERE id = $1`, id).Scan(&code, &city); err != nil {
				t.Fatal(err)
			}
			return str(code), str(city) // "<nil>" for SQL NULL, "" for an empty text
		}
		// matched: the code is stored and the text is gone (the two channels never hold a value at once)
		for _, c := range []struct {
			name string
			id   int
			code string
		}{
			{"杭州 with padding", hangzhou, "330100"},
			{"北京 (a municipality, level 1)", beijing, "110000"},
			{"香港 (level 1)", hongkong, "810000"},
			{"吉林 lands on the city, not the province", jilin, "220200"},
			{"阿坝藏族羌族自治州 (the name the dataset keeps whole)", aba, "513200"},
		} {
			if gotCode, gotCity := code(c.id); gotCode != c.code || gotCity != "<nil>" {
				t.Errorf("%s: district_code = %q, base_city = %q; want %q and no text", c.name, gotCode, gotCity, c.code)
			}
		}
		// not matched: the text is the Base城市 of the candidate, left exactly as it was written
		for _, c := range []struct {
			name string
			id   int
			city string
		}{
			{"杭州市 (an alias is not guessed)", hangzhouCity, "杭州市"},
			{"未知 (the default)", unknownCity, "未知"},
			{"London", overseas, "London"},
			{"New York", english, "New York"},
		} {
			if gotCode, gotCity := code(c.id); gotCode != "<nil>" || gotCity != c.city {
				t.Errorf("%s: district_code = %q, base_city = %q; want no code and %q", c.name, gotCode, gotCity, c.city)
			}
		}

		one := func(q string, args ...any) int {
			t.Helper()
			var n int
			if err := tx.QueryRow(ctx, q, args...).Scan(&n); err != nil {
				t.Fatalf("%.60s: %v", q, err)
			}
			return n
		}
		if n := one(`SELECT count(*) FROM candidates c WHERE c.district_code IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM districts d WHERE d.code = c.district_code AND d.deleted_at IS NULL)`); n != 0 {
			t.Errorf("%d candidates point at a district that is not there", n)
		}
		if n := one(`SELECT count(*) FROM candidates WHERE district_code IS NOT NULL`); n != 5 {
			t.Errorf("%d candidates were matched, want 5", n)
		}
		if n := one(`SELECT count(*) FROM candidates WHERE district_code IS NULL AND base_city IS NOT NULL`); n != 4 {
			t.Errorf("%d candidates kept a text, want 4 (杭州市, 未知, London, New York)", n)
		}

		// The pair (down, up) is a working round trip: taken down (the codes go with the column, the emptied texts
		// read 未知 again) and given two of the same texts back, it matches and keeps them exactly as before.
		exec(down)
		exec(`UPDATE candidates SET base_city = '吉林' WHERE id = $1`, jilin)
		exec(`UPDATE candidates SET base_city = '未知' WHERE id = $1`, unknownCity)
		exec(up)
		if gotCode, _ := code(jilin); gotCode != "220200" {
			t.Errorf("after a replay 吉林 = %q, want 220200", gotCode)
		}
		if gotCode, gotCity := code(unknownCity); gotCode != "<nil>" || gotCity != "未知" {
			t.Errorf("after a replay 未知 = (%q, %q), want no code and its text", gotCode, gotCity)
		}
		if n := one(`SELECT count(*) FROM candidates WHERE district_code IS NOT NULL`); n != 1 {
			t.Errorf("after a replay %d candidates carry a code, want 1", n)
		}

		// The two channels are exclusive at the database, not only in the API.
		exec("SAVEPOINT city_exclusive")
		if _, err := tx.Exec(ctx, `UPDATE candidates SET district_code = '330100', base_city = '杭州' WHERE id = $1`, overseas); err == nil {
			t.Error("a row with a district code and a Base城市 text at once was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_exclusive")
		// ... and a code that names nothing is refused by the foreign key.
		exec("SAVEPOINT city_fk")
		if _, err := tx.Exec(ctx, `UPDATE candidates SET district_code = '999999' WHERE id = $1`, overseas); err == nil {
			t.Error("a district code that is not a dictionary row was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_fk")
	})
}

// Migration 000239 does the same for a vacancy's Base城市 (base_location), whose texts production holds the same way.
func TestJobDistrictBackfillMigration(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_jobs_district.up.sql")
	down := testutil.ReadMigration(t, "*_jobs_district.down.sql")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down)

		var team int
		if err := tx.QueryRow(ctx, `INSERT INTO recruit_project_teams (name) VALUES ('迁移测试组') RETURNING id`).Scan(&team); err != nil {
			t.Fatal(err)
		}
		job := func(title, location string) int {
			t.Helper()
			var id int
			if err := tx.QueryRow(ctx, `INSERT INTO job_vacancies (title, project_team_id, base_location)
				VALUES ($1, $2, $3) RETURNING id`, title, team, location).Scan(&id); err != nil {
				t.Fatalf("job %q: %v", location, err)
			}
			return id
		}
		hangzhou := job("杭州岗", " 杭州 ")
		beijing := job("北京岗", "北京")
		jilin := job("吉林岗", "吉林") // the city, not the province above it
		unknown := job("未知岗", "")   // the default: no location at all
		alias := job("杭州岗2", "杭州市")

		exec(up)

		code := func(id int) (string, string) {
			t.Helper()
			var code, loc *string
			if err := tx.QueryRow(ctx, `SELECT district_code, base_location FROM job_vacancies WHERE id = $1`, id).Scan(&code, &loc); err != nil {
				t.Fatal(err)
			}
			return str(code), str(loc)
		}
		for _, c := range []struct {
			name string
			id   int
			code string
		}{
			{"杭州 with padding", hangzhou, "330100"},
			{"北京 (level 1)", beijing, "110000"},
			{"吉林 lands on the city", jilin, "220200"},
		} {
			if gotCode, gotLoc := code(c.id); gotCode != c.code || gotLoc != "<nil>" {
				t.Errorf("%s: district_code = %q, base_location = %q; want %q and no text", c.name, gotCode, gotLoc, c.code)
			}
		}
		for _, c := range []struct {
			name string
			id   int
			loc  string
		}{
			{"an empty location stays empty", unknown, ""},
			{"杭州市 (an alias is not guessed)", alias, "杭州市"},
		} {
			if gotCode, gotLoc := code(c.id); gotCode != "<nil>" || gotLoc != c.loc {
				t.Errorf("%s: district_code = %q, base_location = %q; want no code and %q", c.name, gotCode, gotLoc, c.loc)
			}
		}

		// down/up is a working round trip; the emptied texts read '' again, which is what "no location" was.
		exec(down)
		exec(`UPDATE job_vacancies SET base_location = '吉林' WHERE id = $1`, jilin)
		exec(up)
		if gotCode, _ := code(jilin); gotCode != "220200" {
			t.Errorf("after a replay 吉林 = %q, want 220200", gotCode)
		}
		if gotCode, gotLoc := code(unknown); gotCode != "<nil>" || gotLoc != "" {
			t.Errorf("after a replay the empty location = (%q, %q), want no code and no text", gotCode, gotLoc)
		}

		exec("SAVEPOINT city_exclusive")
		if _, err := tx.Exec(ctx, `UPDATE job_vacancies SET district_code = '330100', base_location = '杭州' WHERE id = $1`, unknown); err == nil {
			t.Error("a vacancy with a district code and a Base城市 text at once was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_exclusive")
		exec("SAVEPOINT city_fk")
		if _, err := tx.Exec(ctx, `UPDATE job_vacancies SET district_code = '999999' WHERE id = $1`, unknown); err == nil {
			t.Error("a district code that is not a dictionary row was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_fk")
	})
}

// Migration 000240 adds the 地 code to workplaces next to the detailed address. There is no backfill (an address is
// free text and cutting a province out of it is not this migration's job), so the test covers the round trip, that a
// province on its own is a valid answer, and that a code naming no row is refused by the foreign key.
func TestWorkplaceDistrictMigration(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_workplaces_district.up.sql")
	down := testutil.ReadMigration(t, "*_workplaces_district.down.sql")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down)
		// back to the schema before the column: a workplace keeps only its address
		var cid int
		if err := tx.QueryRow(ctx, `SELECT id FROM companies WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&cid); err != nil {
			t.Fatal(err)
		}
		var id int
		if err := tx.QueryRow(ctx, `INSERT INTO workplaces (company_id, name, sort_key, type, address)
			VALUES ($1, '迁移职场', 'qianyi', 'own', '苏州市工业园区某路1号') RETURNING id`, cid).Scan(&id); err != nil {
			t.Fatal(err)
		}
		exec("SAVEPOINT no_column")
		if _, err := tx.Exec(ctx, `SELECT district_code FROM workplaces WHERE id = $1`, id); err == nil {
			t.Error("the column is still there after the down migration")
		}
		exec("ROLLBACK TO SAVEPOINT no_column")

		exec(up)
		// a province on its own is a valid answer (北京/香港 have no city level)
		exec(`UPDATE workplaces SET district_code = '110000' WHERE id = $1`, id)
		var code, address string
		if err := tx.QueryRow(ctx, `SELECT district_code, address FROM workplaces WHERE id = $1`, id).Scan(&code, &address); err != nil {
			t.Fatal(err)
		}
		// the code and the address are two different things: the address is untouched
		if code != "110000" || address != "苏州市工业园区某路1号" {
			t.Errorf("district_code = %q, address = %q", code, address)
		}
		exec("SAVEPOINT city_fk")
		if _, err := tx.Exec(ctx, `UPDATE workplaces SET district_code = '999999' WHERE id = $1`, id); err == nil {
			t.Error("a district code that is not a dictionary row was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_fk")
	})
}
