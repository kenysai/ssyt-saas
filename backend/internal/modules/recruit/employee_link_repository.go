package recruit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const constraintCandidateEmployee = "uq_candidates_employee"

// linkRow is what the employee link needs of a candidate.
type linkRow struct {
	ID         int
	Name       string
	Phone      string
	Email      *string
	Status     Status
	Scope      Scope
	BaseCity   string
	JobTitle   string
	ProjectID  *int // the project of the vacancy's project team
	EmployeeID *int
}

// linkRow reads a live candidate within the request's owner scope (ErrCandidateNotFound otherwise). Inside a
// transaction that holds the candidate lock it reads the locked row.
func (r *Repository) linkRow(ctx context.Context, q Querier, id int) (*linkRow, error) {
	var a sqlArgs
	conds := []string{"c.id = " + a.Add(id), ownerCond(ctx, "c", &a), NotDeleted("c")}
	row := &linkRow{}
	err := q.QueryRow(ctx, `
		SELECT c.id, c.name, c.phone, c.email, c.current_status, c.candidate_scope, COALESCE(c.base_city, ''),
		       COALESCE(j.title, ''), t.project_id, c.employee_id
		FROM candidates c
		LEFT JOIN job_vacancies j ON j.id = c.job_id
		LEFT JOIN recruit_project_teams t ON t.id = j.project_team_id`+where(conds...), a.vals...).
		Scan(&row.ID, &row.Name, &row.Phone, &row.Email, &row.Status, &row.Scope, &row.BaseCity,
			&row.JobTitle, &row.ProjectID, &row.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read candidate for the employee link: %w", err)
	}
	return row, nil
}

// hireOffer is the latest accepted offer of a candidate, as far as the employee draft uses it.
type hireOffer struct {
	ID          int
	Position    string
	Base        string
	CompanyID   int
	WorkplaceID *int
	OnboardDate *time.Time
	SalaryValue *int // yuan per month
}

// acceptedOffer is the candidate's latest accepted offer, nil when there is none (the same pick as the
// onboarding overview).
func (r *Repository) acceptedOffer(ctx context.Context, q Querier, candidateID int) (*hireOffer, error) {
	o := &hireOffer{}
	err := q.QueryRow(ctx, `
		SELECT id, position, base, company_id, workplace_id, onboard_date, salary_value
		FROM offers WHERE candidate_id = $1 AND status = '已接受' ORDER BY id DESC LIMIT 1`, candidateID).
		Scan(&o.ID, &o.Position, &o.Base, &o.CompanyID, &o.WorkplaceID, &o.OnboardDate, &o.SalaryValue)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the accepted offer: %w", err)
	}
	return o, nil
}

// employeeBrief is an employee as the link shows it; Deleted is a soft-deleted one.
type employeeBrief struct {
	ID      int
	No      string
	Name    string
	Status  string
	Deleted bool
}

// employeeBrief reads an employee, live or deleted; nil when there is no such row.
func (r *Repository) employeeBrief(ctx context.Context, q Querier, id int) (*employeeBrief, error) {
	e := &employeeBrief{ID: id}
	err := q.QueryRow(ctx, `SELECT employee_no, name, COALESCE(status, ''), deleted_at IS NOT NULL FROM employees WHERE id = $1`, id).
		Scan(&e.No, &e.Name, &e.Status, &e.Deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read employee for the link: %w", err)
	}
	return e, nil
}

// employeeHeldByOther reports whether another candidate (trashed ones included) points at the employee.
func (r *Repository) employeeHeldByOther(ctx context.Context, q Querier, employeeID, candidateID int) (bool, error) {
	var held bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM candidates WHERE employee_id = $1 AND id <> $2)`, employeeID, candidateID).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("check the employee link: %w", err)
	}
	return held, nil
}

// setEmployee points the candidate at an employee (nil clears it). A second candidate for the same employee
// breaks uq_candidates_employee: ErrEmployeeTaken.
func (r *Repository) setEmployee(ctx context.Context, q Querier, candidateID int, employeeID *int) error {
	_, err := q.Exec(ctx, `UPDATE candidates SET employee_id = $2, updated_at = now() WHERE id = $1`, candidateID, employeeID)
	if isUniqueViolation(err, constraintCandidateEmployee) {
		return ErrEmployeeTaken
	}
	if err != nil {
		return fmt.Errorf("set the candidate's employee: %w", err)
	}
	return nil
}

// duplicateCandidates are the live employees that may be the candidate: a phone that ends with the number, the
// same email, or the same company (the name rules are applied in Go, see findDuplicates).
func (r *Repository) duplicateCandidates(ctx context.Context, q Querier, s linkSubject) ([]linkEmployee, error) {
	email := strings.ToLower(strings.TrimSpace(s.Email))
	rows, err := q.Query(ctx, `
		SELECT id, employee_no, name, COALESCE(status, ''), COALESCE(phone, ''), COALESCE(email, ''), COALESCE(company_id, 0)
		FROM employees
		WHERE deleted_at IS NULL AND (
		      ($1::text <> '' AND regexp_replace(COALESCE(phone, ''), '\D', '', 'g') LIKE '%' || $1::text)
		   OR ($2::text <> '' AND lower(btrim(COALESCE(email, ''))) = $2::text)
		   OR ($3::int <> 0 AND company_id = $3::int))
		ORDER BY id`, s.Phone, email, s.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("find possible duplicate employees: %w", err)
	}
	defer rows.Close()
	var out []linkEmployee
	for rows.Next() {
		var e linkEmployee
		if err := rows.Scan(&e.ID, &e.No, &e.Name, &e.Status, &e.Phone, &e.Email, &e.CompanyID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// companyUsable, workplaceUsable and projectUsable say whether the draft may carry the offer's value over:
// the thing exists and the employee form would accept it.
func (r *Repository) companyUsable(ctx context.Context, q Querier, id int) (bool, error) {
	return r.exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM companies WHERE id = $1 AND deleted_at IS NULL)`, id)
}

func (r *Repository) workplaceUsable(ctx context.Context, q Querier, id int) (bool, error) {
	return r.exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM workplaces WHERE id = $1 AND is_active AND deleted_at IS NULL)`, id)
}

func (r *Repository) projectUsable(ctx context.Context, q Querier, id int) (bool, error) {
	return r.exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND deleted_at IS NULL AND COALESCE(status, '') NOT IN ('completed', 'cancelled'))`, id)
}

func (r *Repository) exists(ctx context.Context, q Querier, sql string, args ...any) (bool, error) {
	var ok bool
	if err := q.QueryRow(ctx, sql, args...).Scan(&ok); err != nil {
		return false, err
	}
	return ok, nil
}

// HasLiveEmployee says whether the candidate is linked to an employee that still exists (a deleted one leaves a
// stale link on the candidate).
func (r *Repository) HasLiveEmployee(ctx context.Context, q Querier, candidateID int) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM candidates c JOIN employees e ON e.id = c.employee_id
		WHERE c.id = $1 AND e.deleted_at IS NULL)`, candidateID).Scan(&ok)
	return ok, err
}
