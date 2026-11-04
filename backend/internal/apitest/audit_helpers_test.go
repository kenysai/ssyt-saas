//go:build integration

package apitest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// auditRow is one audit_events row as the tests read it back.
type auditRow struct {
	ID                                   int64
	Category, Action, Outcome            string
	UserID, UserName, IP, UserAgent      *string
	RequestID, ResourceID, Summary       *string
	DataScope                            *string
	EmployeeID                           *int
	Method, Route, Path, Query, Resource string
	Status, RepeatCount                  int
	Roles                                []string
	Details                              map[string]any
	Text                                 string // the whole row as JSON: search it for anything that must not be stored
}

const auditSelect = `SELECT id, category, action, outcome, user_id, user_name, host(ip), user_agent, request_id, resource_id, summary,
	data_scope, employee_id, COALESCE(method,''), COALESCE(route,''), COALESCE(path,''), COALESCE(query,''), COALESCE(resource,''),
	COALESCE(status,0), repeat_count, roles, COALESCE(details::text,'null'), to_jsonb(a)::text FROM audit_events a`

// auditRowsNow reads rows WITHOUT flushing the recorder: what is there is what a synchronous event has already stored.
func auditRowsNow(t *testing.T, env *testutil.Env, where string, args ...any) []auditRow {
	t.Helper()
	q := auditSelect
	if where != "" {
		q += " WHERE " + where
	}
	rows, err := env.Pool.Query(context.Background(), q+" ORDER BY occurred_at, id", args...)
	if err != nil {
		t.Fatalf("read audit_events: %v", err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		var details string
		if err := rows.Scan(&r.ID, &r.Category, &r.Action, &r.Outcome, &r.UserID, &r.UserName, &r.IP, &r.UserAgent, &r.RequestID,
			&r.ResourceID, &r.Summary, &r.DataScope, &r.EmployeeID, &r.Method, &r.Route, &r.Path, &r.Query, &r.Resource,
			&r.Status, &r.RepeatCount, &r.Roles, &details, &r.Text); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		_ = json.Unmarshal([]byte(details), &r.Details)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// auditRows flushes the recorder, then reads the matching rows.
func auditRows(t *testing.T, env *testutil.Env, where string, args ...any) []auditRow {
	t.Helper()
	env.AuditFlush(t)
	return auditRowsNow(t, env, where, args...)
}

// auditOne is auditRows that insists on exactly one row.
func auditOne(t *testing.T, env *testutil.Env, where string, args ...any) auditRow {
	t.Helper()
	rows := auditRows(t, env, where, args...)
	if len(rows) != 1 {
		t.Fatalf("want exactly 1 audit row where %s %v, got %d: %+v", where, args, len(rows), rows)
	}
	return rows[0]
}

func s(p *string) string {
	if p == nil {
		return "<NULL>"
	}
	return *p
}

// employeeAuditRow is one employee_audit_logs row as the tests read it back.
type employeeAuditRow struct {
	Action, Field, Old, New, Remark *string
}

// employeeAuditRows reads an employee's change history, oldest first.
func employeeAuditRows(t *testing.T, env *testutil.Env, employeeID int) []employeeAuditRow {
	t.Helper()
	rows, err := env.Pool.Query(context.Background(),
		`SELECT action, field_name, old_value, new_value, remark
		   FROM employee_audit_logs WHERE employee_id = $1 ORDER BY changed_at, id`, employeeID)
	if err != nil {
		t.Fatalf("read employee_audit_logs: %v", err)
	}
	defer rows.Close()
	var out []employeeAuditRow
	for rows.Next() {
		var r employeeAuditRow
		if err := rows.Scan(&r.Action, &r.Field, &r.Old, &r.New, &r.Remark); err != nil {
			t.Fatalf("scan employee_audit_logs: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// departmentChanges keeps the rows that say a department assignment changed.
func departmentChanges(rows []employeeAuditRow) []employeeAuditRow {
	var out []employeeAuditRow
	for _, r := range rows {
		if s(r.Field) == "department" || s(r.Field) == "primary_department" {
			out = append(out, r)
		}
	}
	return out
}
