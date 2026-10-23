package employee

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// UpsertHRProfileTx is Repository.UpsertHRProfile inside the caller's transaction (the repository one uses the
// pool, so it cannot take part in one).
func UpsertHRProfileTx(ctx context.Context, tx pgx.Tx, p *HRProfile) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO employee_hr_profiles (employee_id, salary, salary_frequency, effective_date, notes, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (employee_id)
		DO UPDATE SET salary = $2, salary_frequency = $3, effective_date = $4, notes = $5, updated_at = NOW()`,
		p.EmployeeID, p.Salary, p.SalaryFrequency, p.EffectiveDate, p.Notes)
	return err
}

// LogHRProfileWritten writes the audit row of an HR profile written outside UpdateHRProfile (same field name).
func (s *Service) LogHRProfileWritten(ctx context.Context, employeeID int, changedBy, remark string) {
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID,
		Action:     "update",
		FieldName:  "hr_profile",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     remark,
	})
}
