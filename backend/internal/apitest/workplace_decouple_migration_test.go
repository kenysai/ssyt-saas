//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Migration 000213 run for real over production-shaped data: employees sit on a workplace that is merged away (the
// same name under two companies) and on a workplace whose owner the canonical list moves to another company. Both
// make "employee company != workplace company", which the old (workplace_id, company_id) foreign key forbids — the
// migration has to drop that key before it touches the data. Production did not (749 employees, real workplaces)
// and the whole migration rolled back, leaving the database dirty at 213 and the backend unable to start.
func TestWorkplaceDecoupleMigrationSurvivesRealEmployeeWorkplaces(t *testing.T) {
	env := testutil.New(t)
	up := testutil.ReadMigration(t, "*_decouple_workplace_company.up.sql")
	down := testutil.ReadMigration(t, "*_decouple_workplace_company.down.sql")

	migrationTx(t, env, func(ctx context.Context, tx pgx.Tx, exec func(string, ...any)) {
		exec(down) // back to the schema production ran the migration on

		companyID := func(name string) int {
			t.Helper()
			var id int
			if err := tx.QueryRow(ctx, `SELECT id FROM companies WHERE name = $1 AND deleted_at IS NULL`, name).Scan(&id); err != nil {
				t.Fatalf("company %s: %v", name, err)
			}
			return id
		}
		workplace := func(companyID int, name, address, kind string) int {
			t.Helper()
			var id int
			if err := tx.QueryRow(ctx, `INSERT INTO workplaces (company_id, name, address, type)
				VALUES ($1,$2,$3,$4) RETURNING id`, companyID, name, address, kind).Scan(&id); err != nil {
				t.Fatalf("workplace %s: %v", name, err)
			}
			return id
		}
		employee := func(name, no string, companyID, workplaceID int) int {
			t.Helper()
			var id int
			if err := tx.QueryRow(ctx, `INSERT INTO employees (name, employee_no, status, company_id, hire_date, workplace_id)
				VALUES ($1,$2,'active',$3,'2024-01-01',$4) RETURNING id`, name, no, companyID, workplaceID).Scan(&id); err != nil {
				t.Fatalf("employee %s: %v", name, err)
			}
			return id
		}

		// the three companies the migration takes as "this is the real environment"
		exec(`INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next)
			SELECT v.name, v.prefix, 5, 1 FROM (VALUES
				('江苏盛世云图数字科技有限公司','SYT'), ('北京独创时代科技有限公司','DCT'), ('常州程耀数字科技有限公司','CYA')
			) AS v(name, prefix)
			WHERE NOT EXISTS (SELECT 1 FROM companies c WHERE c.name = v.name AND c.deleted_at IS NULL)`)
		syt, dct, cya := companyID("江苏盛世云图数字科技有限公司"), companyID("北京独创时代科技有限公司"), companyID("常州程耀数字科技有限公司")

		// one name, two companies: the second is merged into the first and soft-deleted
		kept := workplace(syt, "无锡-天鹅座", "天鹅座C-22楼", "own")
		merged := workplace(dct, "无锡-天鹅座", "天鹅座C-22楼", "isv")
		// a workplace the canonical list moves from 盛世云图 to 程耀
		moved := workplace(syt, "常州-创研港", "科教城创研港3号楼A座802-1", "isv")

		onMerged := employee("在合并掉的职场上的员工", "TST2130001", dct, merged)
		onMoved := employee("在改归属的职场上的员工", "TST2130002", syt, moved)

		// production failed here
		exec(up)

		var w int
		if err := tx.QueryRow(ctx, `SELECT workplace_id FROM employees WHERE id = $1`, onMerged).Scan(&w); err != nil {
			t.Fatal(err)
		}
		if w != kept {
			t.Errorf("the employee on the merged workplace must move to the kept one %d, got %d", kept, w)
		}
		var owner int
		var kind string
		if err := tx.QueryRow(ctx, `SELECT company_id, type FROM workplaces WHERE id = $1`, moved).Scan(&owner, &kind); err != nil {
			t.Fatal(err)
		}
		if owner != cya || kind != "own" {
			t.Errorf("常州-创研港 must become own/%d, got %s/%d", cya, kind, owner)
		}
		if err := tx.QueryRow(ctx, `SELECT workplace_id FROM employees WHERE id = $1`, onMoved).Scan(&w); err != nil || w != moved {
			t.Errorf("the employee keeps its workplace %d, got %d %v", moved, w, err)
		}

		// the old key is gone (a workplace of another company is now allowed) and the new one guards existence
		var old, now int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname IN
			('fk_employees_workplace_company','chk_employees_workplace_has_company','fk_offers_workplace_company')`).Scan(&old); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname IN
			('fk_employees_workplace','fk_offers_workplace')`).Scan(&now); err != nil {
			t.Fatal(err)
		}
		if old != 0 || now != 2 {
			t.Errorf("the company-bound keys must be replaced: %d left, %d new", old, now)
		}
		if _, err := tx.Exec(ctx, `SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employees (name, employee_no, status, company_id, hire_date, workplace_id)
			VALUES ('跨公司职场', 'TST2130003', 'active', $1, '2024-01-01', $2)`, syt, merged); err != nil {
			t.Errorf("an employee of any company may hold any workplace: %v", err)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employees (name, employee_no, status, company_id, hire_date, workplace_id)
			VALUES ('不存在的职场', 'TST2130004', 'active', $1, '2024-01-01', 999999)`, syt); err == nil {
			t.Error("a workplace that does not exist must still be refused")
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
	})
}
