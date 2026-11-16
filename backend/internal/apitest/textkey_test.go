//go:build integration

package apitest

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"unicode"

	"github.com/dgt-saas/backend/internal/pkg/textkey"
	"github.com/dgt-saas/backend/internal/testutil"
)

var (
	nbsp    = string(rune(0x00A0)) // no-break space
	emSpace = string(rune(0x2003))
	ideoSp  = string(rune(0x3000)) // full-width space
)

// Regression: Go treated every Unicode space (NBSP, em space, ...) as whitespace while the SQL only knew
// [[:space:]] plus the full-width space, so "北<NBSP>京" was a new city next to "北京", and a filter typed with
// such a space found nobody.
func TestUnicodeSpacesAreWhitespaceEverywhere(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	// The list carries dictionary codes now, so the hand-typed names left are the rows of production the dictionary
	// does not know (district_code NULL) -- and those follow the name rule exactly as before.
	legacyCity(t, env, "北京", 10)

	for _, dup := range []string{"北" + nbsp + "京", "北" + emSpace + "京", nbsp + "北京" + nbsp, "北" + ideoSp + "京"} {
		if _, err := env.Pool.Exec(t.Context(), `INSERT INTO base_cities (name, sort_order) VALUES ($1, 20)`, dup); err == nil {
			t.Errorf("a variant with a Unicode space was stored as a new city: %q", dup)
		}
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM base_cities`); n != 1 {
		t.Fatalf("a variant with a Unicode space was stored as a new city (%d cities)", n)
	}
	legacyCity(t, env, "New York", 20)

	// written values are stored clean: trimmed, any run of whitespace one ASCII space
	e := createEmp(t, env, map[string]any{"name": "甲", "base_city": nbsp + "北" + emSpace + "京 "})
	if e["base_city"] != "北 京" {
		t.Fatalf("stored base_city %q", e["base_city"])
	}
	r := putEmp(t, env, idOf(e), map[string]any{"base_city": "New" + nbsp + "York"})
	want(t, r, 200)
	if r.Map(t)["base_city"] != "New York" {
		t.Fatalf("updated base_city %q", r.Map(t)["base_city"])
	}
	// an older row written with a Unicode space (e.g. by the data import) still counts and filters as that city
	old := env.Employee(t, "乙")
	env.Exec(t, "UPDATE employees SET base_city = $1 WHERE id = $2", "北"+nbsp+"京", old)

	if got := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?base_city="+url.QueryEscape("北"+emSpace+"京"), nil))); len(got) != 1 || got[0] != "乙" {
		t.Fatalf("filter with an em space found %v", got)
	}
	if got := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/employees?base_city="+url.QueryEscape("new"+nbsp+"york"), nil))); len(got) != 1 || got[0] != "甲" {
		t.Fatalf("filter with NBSP found %v", got)
	}
	for _, it := range listCities(t, env, testutil.Admin, "") {
		if it["name"] == "北京" && it["employee_count"] != float64(1) {
			t.Fatalf("北京 counts %v employees, want 1 (the NBSP row)", it["employee_count"])
		}
		if it["name"] == "New York" && it["employee_count"] != float64(1) {
			t.Fatalf("New York counts %v employees, want 1", it["employee_count"])
		}
	}
}

// text_key strips exactly what Go's unicode.IsSpace calls whitespace, over every code point.
func TestSQLTextKeyMatchesGoWhitespace(t *testing.T) {
	env := testutil.New(t)
	rows, err := env.Pool.Query(t.Context(), `
		SELECT cp FROM generate_series(1, 1114111) cp
		WHERE cp NOT BETWEEN 55296 AND 57343 AND text_key(chr(cp)) = '' ORDER BY cp`)
	if err != nil {
		t.Fatal(err)
	}
	var sqlSet []rune
	for rows.Next() {
		var cp int32
		if err := rows.Scan(&cp); err != nil {
			t.Fatal(err)
		}
		sqlSet = append(sqlSet, rune(cp))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var goSet []rune
	for r := rune(1); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) {
			goSet = append(goSet, r)
		}
	}
	if fmt.Sprint(sqlSet) != fmt.Sprint(goSet) {
		t.Fatalf("text_key strips %U, unicode.IsSpace is %U", sqlSet, goSet)
	}
	// and the two functions agree on real texts
	for _, s := range []string{"北" + nbsp + "京", " New" + emSpace + "YORK" + ideoSp, "a\tb\nc", "Zürich", "ÉCOLE"} {
		var key, clean string
		if err := env.Pool.QueryRow(t.Context(), `SELECT text_key($1), text_clean($1)`, s).Scan(&key, &clean); err != nil {
			t.Fatal(err)
		}
		if key != textkey.Key(s) || clean != textkey.Clean(s) {
			t.Errorf("%q: SQL key=%q clean=%q, Go key=%q clean=%q", s, key, clean, textkey.Key(s), textkey.Clean(s))
		}
	}
}

// The clean-up part of migration 000052: stored texts become clean, a city that only differed by a Unicode space
// from an older one is soft-deleted, a Base地 that was only spaces becomes none.
func TestTextKeyMigrationCleansStoredTexts(t *testing.T) {
	env := testutil.New(t)
	emptyBaseCities(t, env)
	sql := testutil.ReadMigration(t, "*_text_key.up.sql")
	start, end := strings.Index(sql, "-- ==== clean ===="), strings.Index(sql, "-- ==== end clean ====")
	if start < 0 || end < start {
		t.Fatal("the migration lost its clean markers")
	}

	tx, err := env.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(t.Context(), q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// the state before the migration: the old index did not see NBSP, so both rows could exist
	exec(`DROP INDEX idx_base_cities_name_unique`)
	exec(`INSERT INTO base_cities (id, name, sort_order) VALUES (1, '北京', 10), (2, $1, 20), (3, $2, 30)`,
		"北"+nbsp+"京", nbsp+"New"+emSpace+" York ")
	emp := env.Employee(t, "e") // committed: Reset of the next test removes it
	other := env.Employee(t, "f")
	exec(`UPDATE employees SET base_city = $1 WHERE id = $2`, " 上"+nbsp+"海"+ideoSp, emp)
	exec(`UPDATE employees SET base_city = $1 WHERE id = $2`, nbsp+ideoSp, other)

	exec(sql[start:end])
	exec(`CREATE UNIQUE INDEX idx_base_cities_name_unique ON base_cities (text_key(name)) WHERE deleted_at IS NULL`)

	var live, deleted string
	if err := tx.QueryRow(t.Context(), `SELECT
		string_agg(name, '|' ORDER BY id) FILTER (WHERE deleted_at IS NULL),
		string_agg(id::text, '|' ORDER BY id) FILTER (WHERE deleted_at IS NOT NULL) FROM base_cities`).Scan(&live, &deleted); err != nil {
		t.Fatal(err)
	}
	if live != "北京|New York" || deleted != "2" {
		t.Fatalf("live=%q deleted=%q", live, deleted)
	}
	var city1 string
	var city2 *string
	if err := tx.QueryRow(t.Context(), `SELECT (SELECT base_city FROM employees WHERE id=$1), (SELECT base_city FROM employees WHERE id=$2)`, emp, other).
		Scan(&city1, &city2); err != nil {
		t.Fatal(err)
	}
	if city1 != "上 海" || city2 != nil {
		t.Fatalf("employees: %q, %v", city1, city2)
	}
}
