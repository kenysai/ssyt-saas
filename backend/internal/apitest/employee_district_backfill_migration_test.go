//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000237 adds the Base地 code to employees and fills it in for every text the dictionary knows, over data
// shaped like production's: the same city written with padding, a value that is only an alias, the "unknown" someone
// filled in by hand, an overseas city, and a name that is both a province and a city under it. What the migration
// matches must be matched exactly, and what it does not must survive as text: the list of the leftovers is a
// person's job, so the estimate is that nothing is guessed here.
func TestEmployeeDistrictBackfillMigration(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_employees_district.up.sql")
	down := testutil.ReadMigration(t, "*_employees_district.down.sql")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down) // back to the schema before the column: employees have only their base_city text

		// The texts production holds. NULL is nobody's Base地; the others are either a dictionary name or the
		// "other" channel. A blank text cannot be stored at all (chk_employees_base_city), so it is not among them.
		var hangzhou, hangzhouCity, beijing, hongkong, jilin, aba, unknownCity, overseas, english, nothing int
		employee := func(name, no string, city any) int {
			t.Helper()
			var id int
			if err := tx.QueryRow(ctx, `INSERT INTO employees (name, employee_no, status, base_city)
				VALUES ($1, $2, 'active', $3) RETURNING id`, name, no, city).Scan(&id); err != nil {
				t.Fatalf("employee %s: %v", name, err)
			}
			return id
		}
		hangzhou = employee("杭州的员工", "M-1", "  杭州 ")    // padding is not a different city
		beijing = employee("北京的员工", "M-2", "北京")        // a whole region: level 1, no city level
		hongkong = employee("香港的员工", "M-3", "香港")       // likewise
		jilin = employee("吉林的员工", "M-4", "吉林")          // 220200 (city), not the province 220000 above it
		aba = employee("阿坝的员工", "M-5", "阿坝藏族羌族自治州")     // a long name the dataset keeps whole
		hangzhouCity = employee("杭州市的员工", "M-6", "杭州市") // an alias: matched as little as possible
		unknownCity = employee("未知的员工", "M-7", "未知")
		overseas = employee("海外的员工", "M-8", "London")
		english = employee("英文名的员工", "M-9", "New York")
		nothing = employee("没填的员工", "M-11", nil)

		exec(up)

		code := func(id int) (string, string) {
			t.Helper()
			var code *string
			var city *string
			if err := tx.QueryRow(ctx, `SELECT district_code, base_city FROM employees WHERE id = $1`, id).Scan(&code, &city); err != nil {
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
			gotCode, gotCity := code(c.id)
			if gotCode != c.code || gotCity != "<nil>" {
				t.Errorf("%s: district_code = %q, base_city = %q; want %q and no text", c.name, gotCode, gotCity, c.code)
			}
		}
		// not matched: the text is the Base地 of the person, and it is left exactly as it was written
		for _, c := range []struct {
			name string
			id   int
			city string
		}{
			{"杭州市 (an alias is not guessed)", hangzhouCity, "杭州市"},
			{"未知", unknownCity, "未知"},
			{"London", overseas, "London"},
			{"New York", english, "New York"},
			{"NULL stays NULL", nothing, "<nil>"},
		} {
			gotCode, gotCity := code(c.id)
			if gotCode != "<nil>" || gotCity != c.city {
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
		// Nothing points at a district that is gone: the codes the backfill wrote are live rows of the dictionary.
		if n := one(`SELECT count(*) FROM employees e WHERE e.district_code IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM districts d WHERE d.code = e.district_code AND d.deleted_at IS NULL)`); n != 0 {
			t.Errorf("%d employees point at a district that is not there", n)
		}
		// Exactly the five above were matched, and the six leftovers kept their text: a rule that matched more
		// would silently move somebody's Base地 somewhere else.
		if n := one(`SELECT count(*) FROM employees WHERE district_code IS NOT NULL`); n != 5 {
			t.Errorf("%d employees were matched, want 5", n)
		}
		if n := one(`SELECT count(*) FROM employees WHERE district_code IS NULL AND base_city IS NOT NULL`); n != 4 {
			t.Errorf("%d employees kept a text, want 4 (杭州市, 未知, London, New York)", n)
		}
		// The pair (down, up) is a working round trip and the backfill is decided by the data alone: taken down (the
		// codes go with the column) and given two of the same texts back, it matches and keeps them exactly as before.
		exec(down)
		exec(`UPDATE employees SET base_city = '吉林' WHERE id = $1`, jilin)
		exec(`UPDATE employees SET base_city = '未知' WHERE id = $1`, unknownCity)
		exec(up)
		if gotCode, _ := code(jilin); gotCode != "220200" {
			t.Errorf("after a replay 吉林 = %q, want 220200", gotCode)
		}
		if gotCode, gotCity := code(unknownCity); gotCode != "<nil>" || gotCity != "未知" {
			t.Errorf("after a replay 未知 = (%q, %q), want no code and its text", gotCode, gotCity)
		}
		if n := one(`SELECT count(*) FROM employees WHERE district_code IS NOT NULL`); n != 1 {
			t.Errorf("after a replay %d employees carry a code, want 1", n)
		}

		// The two channels are exclusive at the database, not only in the API: a code and a text at once is refused.
		// The savepoint keeps the rest of the test running after the deliberate failure.
		exec("SAVEPOINT city_exclusive")
		if _, err := tx.Exec(ctx, `UPDATE employees SET district_code = '330100', base_city = '杭州' WHERE id = $1`, nothing); err == nil {
			t.Error("a row with a district code and a Base地 text at once was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_exclusive")
		// ... and a code that names nothing is refused by the foreign key.
		exec("SAVEPOINT city_fk")
		if _, err := tx.Exec(ctx, `UPDATE employees SET district_code = '999999' WHERE id = $1`, nothing); err == nil {
			t.Error("a district code that is not a dictionary row was accepted")
		}
		exec("ROLLBACK TO SAVEPOINT city_fk")
	})
}
