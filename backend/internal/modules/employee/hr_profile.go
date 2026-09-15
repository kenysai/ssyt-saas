package employee

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// HRProfile holds HR-sensitive employee data, isolated in employee_hr_profiles.
// Only reachable through the employee:view-sensitive permission.
type HRProfile struct {
	EmployeeID     int        `json:"employee_id"`
	Salary         *float64   `json:"salary,omitempty"`
	SalaryFrequency *string   `json:"salary_frequency,omitempty"`
	EffectiveDate  *time.Time `json:"effective_date,omitempty"`
	Notes          *string    `json:"notes,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// UpdateHRProfileRequest is the request for PUT /employees/:id/hr-profile
type UpdateHRProfileRequest struct {
	Salary          *float64 `json:"salary"`
	SalaryFrequency *string  `json:"salary_frequency"`
	EffectiveDate   *string  `json:"effective_date"` // YYYY-MM-DD
	Notes           *string  `json:"notes"`
}

// hrProfileRepository methods are implemented on the employee Repository.

// GetHRProfile gets the HR profile for an employee. Returns nil if none exists.
func (r *Repository) GetHRProfile(ctx context.Context, employeeID int) (*HRProfile, error) {
	query := `
		SELECT employee_id, salary, salary_frequency, effective_date, notes, updated_at
		FROM employee_hr_profiles
		WHERE employee_id = $1
	`
	p := &HRProfile{}
	err := r.pool.QueryRow(ctx, query, employeeID).Scan(
		&p.EmployeeID, &p.Salary, &p.SalaryFrequency, &p.EffectiveDate, &p.Notes, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return p, nil
}

// UpsertHRProfile inserts or updates the HR profile for an employee.
func (r *Repository) UpsertHRProfile(ctx context.Context, p *HRProfile) error {
	query := `
		INSERT INTO employee_hr_profiles (employee_id, salary, salary_frequency, effective_date, notes, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (employee_id)
		DO UPDATE SET salary = $2, salary_frequency = $3, effective_date = $4, notes = $5, updated_at = NOW()
	`
	_, err := r.pool.Exec(ctx, query, p.EmployeeID, p.Salary, p.SalaryFrequency, p.EffectiveDate, p.Notes)
	return err
}

// Service layer

// ErrInvalidEffectiveDate is returned when effective_date is not YYYY-MM-DD
var ErrInvalidEffectiveDate = errors.New("invalid effective date format (use YYYY-MM-DD)")

// GetHRProfile returns the HR profile for an employee (nil profile if absent).
func (s *Service) GetHRProfile(ctx context.Context, employeeID int) (*HRProfile, error) {
	emp, err := s.repo.GetByID(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}
	return s.repo.GetHRProfile(ctx, employeeID)
}

// UpdateHRProfile validates and upserts the HR profile for an employee.
func (s *Service) UpdateHRProfile(ctx context.Context, employeeID int, req *UpdateHRProfileRequest, changedBy string) (*HRProfile, error) {
	emp, err := s.repo.GetByID(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if emp == nil {
		return nil, ErrEmployeeNotFound
	}

	p := &HRProfile{EmployeeID: employeeID, Salary: req.Salary, SalaryFrequency: req.SalaryFrequency, Notes: req.Notes}
	if req.EffectiveDate != nil && *req.EffectiveDate != "" {
		t, err := time.Parse("2006-01-02", *req.EffectiveDate)
		if err != nil {
			return nil, ErrInvalidEffectiveDate
		}
		p.EffectiveDate = &t
	}

	if err := s.repo.UpsertHRProfile(ctx, p); err != nil {
		return nil, err
	}

	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: employeeID,
		Action:     "update",
		FieldName:  "hr_profile",
		ChangedBy:  changedBy,
		ChangedAt:  time.Now(),
		Remark:     "HR profile updated",
	})

	return s.repo.GetHRProfile(ctx, employeeID)
}
