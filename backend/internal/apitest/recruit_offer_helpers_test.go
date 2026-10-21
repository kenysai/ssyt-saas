//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/jackc/pgx/v5/pgconn"
)

// offerRow inserts an offer straight into the table (no API), in the given status, for the default company; it
// returns the offer id. It is for tests of the schema and of what the public link reads.
func offerRow(t *testing.T, env *testutil.Env, candidateID int, status string) int {
	t.Helper()
	snapshot := "NULL"
	if status != "草稿" && status != "已撤回" {
		snapshot = `'{"display_name":"我司","hr_phone":"","legal_name":"我司"}'::jsonb`
	}
	return env.QueryInt(t, `INSERT INTO offers (candidate_id, status, company_id, company_snapshot, created_by_user_id)
		VALUES ($1, $2, $3, `+snapshot+`, 't-rec-a') RETURNING id`, candidateID, status, env.DefaultCompanyID(t))
}

// constraintOf is the name of the constraint a failed statement broke ("" when it failed otherwise or not at all).
func constraintOf(err error) string {
	if pgErr, ok := err.(*pgconn.PgError); ok {
		return pgErr.ConstraintName
	}
	return ""
}

func execErr(env *testutil.Env, sql string, args ...any) error {
	_, err := env.Pool.Exec(context.Background(), sql, args...)
	return err
}
