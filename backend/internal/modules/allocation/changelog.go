package allocation

import (
	"context"
	"time"

	"github.com/dgt-saas/backend/internal/modules/assignmentlog"
	"github.com/jackc/pgx/v5"
)

// logContext is what the rows written for one change have in common.
type logContext struct {
	operator  string
	batch     string // uuid shared by the rows of one change; "" for a change of a single row
	effective *time.Time
}

// newBatchID asks the database for a uuid (built in since PostgreSQL 13).
func newBatchID(ctx context.Context, tx pgx.Tx) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&id)
	return id, err
}

func dateOnly(t time.Time) string { return t.Format("2006-01-02") }

// joinValues is what a new assignment starts with, as the "after" of its join row. Empty values are left out.
func joinValues(a *ProjectAssignment, via string) map[string]any {
	m := map[string]any{"allocation_pct": a.AllocationPct}
	if a.Role != nil && *a.Role != "" {
		m["role"] = *a.Role
	}
	if a.PlannedLeave != nil {
		m["planned_leave"] = dateOnly(*a.PlannedLeave)
	}
	if a.ProjectLevel != nil && *a.ProjectLevel != "" {
		m["project_level"] = *a.ProjectLevel
	}
	if a.ExternalEmployeeNo != nil && *a.ExternalEmployeeNo != "" {
		m["external_employee_no"] = *a.ExternalEmployeeNo
	}
	if a.BusinessDomain != nil && *a.BusinessDomain != "" {
		m["business_domain"] = *a.BusinessDomain
	}
	if a.ClientContact != nil && *a.ClientContact != "" {
		m["client_contact"] = *a.ClientContact
	}
	if a.MentorName != nil && *a.MentorName != "" {
		m["mentor_name"] = *a.MentorName
	}
	if a.CertStatus != nil && *a.CertStatus != "" {
		m["cert_status"] = *a.CertStatus
	}
	if a.PlannedCertDate != nil {
		m["planned_cert_date"] = dateOnly(*a.PlannedCertDate)
	}
	if a.SettlementEntity != nil && *a.SettlementEntity != "" {
		m["settlement_entity"] = *a.SettlementEntity
	}
	if a.Notes != nil && *a.Notes != "" {
		m["notes"] = *a.Notes
	}
	if via != "" {
		m["via"] = via
	}
	return m
}

func derefOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// diffAssignment compares the editable fields of an assignment before and after an edit and returns only the ones
// that changed (both maps empty when nothing did). A field without a value is null. An empty string and no value are
// the same thing.
func diffAssignment(before, after *ProjectAssignment) (b, a map[string]any) {
	b, a = map[string]any{}, map[string]any{}
	text := func(key string, old, now *string) {
		if derefOr(old) != derefOr(now) {
			b[key], a[key] = emptyAsNil(old), emptyAsNil(now)
		}
	}
	text("role", before.Role, after.Role)
	if before.AllocationPct != after.AllocationPct {
		b["allocation_pct"], a["allocation_pct"] = before.AllocationPct, after.AllocationPct
	}
	if dateKey(before.PlannedLeave) != dateKey(after.PlannedLeave) {
		b["planned_leave"], a["planned_leave"] = dateOrNil(before.PlannedLeave), dateOrNil(after.PlannedLeave)
	}
	text("project_level", before.ProjectLevel, after.ProjectLevel)
	text("external_employee_no", before.ExternalEmployeeNo, after.ExternalEmployeeNo)
	text("business_domain", before.BusinessDomain, after.BusinessDomain)
	text("client_contact", before.ClientContact, after.ClientContact)
	text("mentor_name", before.MentorName, after.MentorName)
	text("cert_status", before.CertStatus, after.CertStatus)
	if dateKey(before.PlannedCertDate) != dateKey(after.PlannedCertDate) {
		b["planned_cert_date"], a["planned_cert_date"] = dateOrNil(before.PlannedCertDate), dateOrNil(after.PlannedCertDate)
	}
	text("settlement_entity", before.SettlementEntity, after.SettlementEntity)
	text("notes", before.Notes, after.Notes)
	return b, a
}

func emptyAsNil(p *string) any {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}

func dateKey(t *time.Time) string {
	if t == nil {
		return ""
	}
	return dateOnly(*t)
}

func dateOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return dateOnly(*t)
}

// logJoin records a new assignment. via says it was made another way than by joining a project ("employee_create").
func logJoin(ctx context.Context, q assignmentlog.Execer, a *ProjectAssignment, lc logContext, via string) error {
	return assignmentlog.Insert(ctx, q, assignmentlog.Entry{
		Action: assignmentlog.ActionJoin, EmployeeID: a.EmployeeID, ProjectID: a.ProjectID, AssignmentID: a.ID,
		BatchID: lc.batch, EffectiveDate: &a.JoinDate, After: joinValues(a, via),
		Remark: derefOr(a.Notes), OperatorID: lc.operator,
	})
}
