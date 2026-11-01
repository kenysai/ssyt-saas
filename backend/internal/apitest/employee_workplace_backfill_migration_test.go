//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000214 fills in the workplace / base city of the employees the operations sheet knows about, and adds the
// Kunshan office (庄锦数职场, address 祥和大厦). The list is keyed by employee_no and must stay idempotent: production
// already ran the same statements by hand, so the migration has to be a no-op there, and a second run on a fresh
// database must not duplicate the Kunshan workplace or overwrite a workplace someone has already picked.
func TestEmployeeWorkplaceBackfillMigrationIsIdempotent(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_backfill_employee_workplaces.up.sql")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		var companyID int
		if err := tx.QueryRow(ctx, `INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next)
			VALUES ('上海庄锦数科技有限公司','ZJS',5,1) RETURNING id`).Scan(&companyID); err != nil {
			t.Fatalf("company: %v", err)
		}
		var sytID int
		if err := tx.QueryRow(ctx, `INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next)
			VALUES ('江苏盛世云图数字科技有限公司','SYT',5,1) RETURNING id`).Scan(&sytID); err != nil {
			t.Fatalf("company: %v", err)
		}
		var wuxiID int
		if err := tx.QueryRow(ctx, `INSERT INTO workplaces (company_id, name, address, type)
			VALUES ($1,'无锡-天鹅座','天鹅座C-22楼','own') RETURNING id`, sytID).Scan(&wuxiID); err != nil {
			t.Fatalf("workplace: %v", err)
		}

		employee := func(name, no string) int {
			t.Helper()
			var id int
			if err := tx.QueryRow(ctx, `INSERT INTO employees (name, employee_no, status, company_id, hire_date)
				VALUES ($1,$2,'active',$3,'2024-01-01') RETURNING id`, name, no, sytID).Scan(&id); err != nil {
				t.Fatalf("employee %s: %v", name, err)
			}
			return id
		}
		known := employee("管控表里有的员工", "SS10141")
		kunshan := employee("昆山办公点的员工", "SS10264")
		alreadySet := employee("已在系统里选好职场的员工", "SS10142")
		if _, err := tx.Exec(ctx, `UPDATE employees SET workplace_id = $1, base_city = '上海' WHERE id = $2`, wuxiID, alreadySet); err != nil {
			t.Fatal(err)
		}

		exec(up)

		check := func(id int, wantWorkplace int, wantCity string) {
			t.Helper()
			var wp *int
			var city *string
			if err := tx.QueryRow(ctx, `SELECT workplace_id, base_city FROM employees WHERE id = $1`, id).Scan(&wp, &city); err != nil {
				t.Fatal(err)
			}
			if wp == nil || *wp != wantWorkplace {
				t.Errorf("employee %d: workplace = %v, want %d", id, wp, wantWorkplace)
			}
			if city == nil || *city != wantCity {
				t.Errorf("employee %d: base_city = %v, want %q", id, city, wantCity)
			}
		}
		check(known, wuxiID, "无锡")

		var kunshanID int
		if err := tx.QueryRow(ctx, `SELECT id FROM workplaces WHERE text_key(name) = text_key('昆山-庄锦数职场')`).Scan(&kunshanID); err != nil {
			t.Fatalf("the Kunshan workplace was not created: %v", err)
		}
		check(kunshan, kunshanID, "昆山")

		// A workplace someone picked by hand must survive the backfill.
		check(alreadySet, wuxiID, "上海")

		// Production already applied these statements; a rerun must not duplicate the Kunshan workplace.
		exec(up)
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM workplaces WHERE text_key(name) = text_key('昆山-庄锦数职场')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("Kunshan workplace rows = %d after a second run, want 1", n)
		}
		check(known, wuxiID, "无锡")
	})
}
