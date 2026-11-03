package employee

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SalaryRecord is one row of an employee's pay history (employee_salary_records). Rows are added and deleted, never
// edited. Status is derived from the effective date: the latest row not in the future is the current pay, a later one
// is pending, the rest are past.
type SalaryRecord struct {
	ID              int       `json:"id"`
	EmployeeID      int       `json:"employee_id"`
	Kind            string    `json:"kind"` // onboarding | adjustment
	Salary          float64   `json:"salary"`
	SalaryFrequency string    `json:"salary_frequency"`
	EffectiveDate   time.Time `json:"effective_date"`
	Reason          string    `json:"reason"`
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	Status          string    `json:"status"` // current | pending | past
}

// CreateSalaryRecordRequest is the request for POST /employees/:id/salary-records. The kind is not sent: the first
// record of an employee is the onboarding pay, the ones after it are adjustments.
type CreateSalaryRecordRequest struct {
	Salary          float64 `json:"salary" binding:"required,gt=0,lt=100000000"`
	SalaryFrequency string  `json:"salary_frequency"`
	EffectiveDate   string  `json:"effective_date" binding:"required"` // YYYY-MM-DD
	Reason          string  `json:"reason" binding:"max=500"`
}

const salaryRecordColumns = `id, employee_id, kind, salary::float8, salary_frequency, effective_date, reason, created_by, created_at`

func scanSalaryRecord(row pgx.Row) (*SalaryRecord, error) {
	r := &SalaryRecord{}
	if err := row.Scan(&r.ID, &r.EmployeeID, &r.Kind, &r.Salary, &r.SalaryFrequency, &r.EffectiveDate, &r.Reason, &r.CreatedBy, &r.CreatedAt); err != nil {
		return nil, err
	}
	return r, nil
}

// ListSalaryRecords returns the history, newest effective date first.
func (r *Repository) ListSalaryRecords(ctx context.Context, employeeID int) ([]*SalaryRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+salaryRecordColumns+` FROM employee_salary_records
		WHERE employee_id = $1 ORDER BY effective_date DESC, id DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*SalaryRecord, 0)
	for rows.Next() {
		rec, err := scanSalaryRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// InsertSalaryRecord adds a record; the first one of the employee is the onboarding pay. A second row on the same
// effective date is ErrSalaryDateTaken.
func (r *Repository) InsertSalaryRecord(ctx context.Context, rec *SalaryRecord) error {
	return insertSalaryRecord(ctx, r.pool, rec)
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertSalaryRecord(ctx context.Context, q queryRower, rec *SalaryRecord) error {
	row := q.QueryRow(ctx, `
		INSERT INTO employee_salary_records (employee_id, kind, salary, salary_frequency, effective_date, reason, created_by)
		VALUES ($1,
			CASE WHEN EXISTS (SELECT 1 FROM employee_salary_records WHERE employee_id = $1) THEN 'adjustment' ELSE 'onboarding' END,
			$2, $3, $4, $5, $6)
		RETURNING `+salaryRecordColumns,
		rec.EmployeeID, rec.Salary, rec.SalaryFrequency, rec.EffectiveDate, rec.Reason, rec.CreatedBy)
	saved, err := scanSalaryRecord(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrSalaryDateTaken
		}
		return err
	}
	*rec = *saved
	return nil
}

// DeleteSalaryRecord removes one record of the employee; false when there is none.
func (r *Repository) DeleteSalaryRecord(ctx context.Context, employeeID, recordID int) (*SalaryRecord, error) {
	rec, err := scanSalaryRecord(r.pool.QueryRow(ctx, `DELETE FROM employee_salary_records WHERE id = $1 AND employee_id = $2
		RETURNING `+salaryRecordColumns, recordID, employeeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return rec, err
}

// markSalaryStatus sets Status on records sorted newest effective date first.
func markSalaryStatus(records []*SalaryRecord, today time.Time) {
	currentFound := false
	for _, rec := range records {
		switch {
		case rec.EffectiveDate.After(today):
			rec.Status = "pending"
		case !currentFound:
			rec.Status = "current"
			currentFound = true
		default:
			rec.Status = "past"
		}
	}
}

func today() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ListSalaryRecords returns the pay history of an employee with each row's status.
func (s *Service) ListSalaryRecords(ctx context.Context, employeeID int) ([]*SalaryRecord, error) {
	emp, err := s.repo.GetByID(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}
	records, err := s.repo.ListSalaryRecords(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	markSalaryStatus(records, today())
	return records, nil
}

// CreateSalaryRecord validates and adds a record, and writes the audit row (without the amount: the audit log is
// readable by people who may not read the pay).
func (s *Service) CreateSalaryRecord(ctx context.Context, employeeID int, req *CreateSalaryRecordRequest, changedBy string) (*SalaryRecord, error) {
	emp, err := s.repo.GetByID(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}
	freq := req.SalaryFrequency
	if freq == "" {
		freq = "monthly"
	}
	if err := checkSalaryFrequency(&freq); err != nil {
		return nil, err
	}
	date, err := time.Parse("2006-01-02", req.EffectiveDate)
	if err != nil {
		return nil, ErrInvalidEffectiveDate
	}
	rec := &SalaryRecord{EmployeeID: employeeID, Salary: req.Salary, SalaryFrequency: freq, EffectiveDate: date, Reason: req.Reason, CreatedBy: changedBy}
	if err := s.repo.InsertSalaryRecord(ctx, rec); err != nil {
		return nil, err
	}
	s.logSalaryRecord(ctx, employeeID, changedBy, fmt.Sprintf("新增%s记录 #%d", salaryKindLabel(rec.Kind), rec.ID))
	rec.Status = "past"
	return rec, nil
}

// DeleteSalaryRecord removes a record the operator entered wrongly; the audit row says which one.
func (s *Service) DeleteSalaryRecord(ctx context.Context, employeeID, recordID int, changedBy string) error {
	rec, err := s.repo.DeleteSalaryRecord(ctx, employeeID, recordID)
	if err != nil {
		return err
	}
	if rec == nil {
		return ErrSalaryRecordNotFound
	}
	s.logSalaryRecord(ctx, employeeID, changedBy, fmt.Sprintf("删除%s记录 #%d", salaryKindLabel(rec.Kind), rec.ID))
	return nil
}

func salaryKindLabel(kind string) string {
	if kind == "onboarding" {
		return "入职薪资"
	}
	return "调薪"
}

func (s *Service) logSalaryRecord(ctx context.Context, employeeID int, changedBy, remark string) {
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID, Action: "update", FieldName: "salary_record", ChangedBy: changedBy, ChangedAt: time.Now(), Remark: remark,
	})
}

// InsertSalaryRecordTx adds a record inside the caller's transaction (the candidate-to-employee flow writes the
// offer's pay with the employee row). Same kind rule and date check as InsertSalaryRecord.
func InsertSalaryRecordTx(ctx context.Context, tx pgx.Tx, rec *SalaryRecord) error {
	return insertSalaryRecord(ctx, tx, rec)
}

// LogSalaryRecordWritten writes the audit row of a record written outside CreateSalaryRecord (same field name).
func (s *Service) LogSalaryRecordWritten(ctx context.Context, employeeID int, changedBy, remark string) {
	s.logSalaryRecord(ctx, employeeID, changedBy, remark)
}
