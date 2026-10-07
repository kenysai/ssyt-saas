package report

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository holds the read-only report queries.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// EmployeeMetaByIDs returns employee_no and primary department for the given employees.
func (r *Repository) EmployeeMetaByIDs(ctx context.Context, ids []int) (map[int]EmployeeMeta, error) {
	out := make(map[int]EmployeeMeta, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.employee_no, ed.department_id, d.name
		FROM employees e
		LEFT JOIN employee_departments ed ON ed.employee_id = e.id AND ed.is_primary = TRUE
		LEFT JOIN departments d ON ed.department_id = d.id
		WHERE e.id = ANY($1) AND e.deleted_at IS NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var m EmployeeMeta
		if err := rows.Scan(&id, &m.EmployeeNo, &m.DepartmentID, &m.DepartmentName); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

func (r *Repository) ListProjectSummary(ctx context.Context, f *ProjectSummaryFilter) ([]ProjectSummaryReport, error) {
	query := `
		SELECT p.id, p.name, p.code, c.name, p.status, p.phase, e.name,
		       to_char(p.start_date, 'YYYY-MM-DD'), to_char(p.end_date, 'YYYY-MM-DD'),
		       NULLIF(p.contract_amount, 0)::float8,
		       COUNT(DISTINCT a.employee_id), COALESCE(SUM(a.allocation_pct), 0)
		FROM projects p
		LEFT JOIN clients c ON p.client_id = c.id
		LEFT JOIN employees e ON p.owner_id = e.id
		LEFT JOIN project_assignments a ON a.project_id = p.id AND a.status = 'active' AND a.deleted_at IS NULL
		WHERE p.deleted_at IS NULL`
	var conds []string
	var args []any
	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("p.status = $%d", len(args)))
	}
	if f.ClientID > 0 {
		args = append(args, f.ClientID)
		conds = append(conds, fmt.Sprintf("p.client_id = $%d", len(args)))
	}
	if f.OwnerID > 0 {
		args = append(args, f.OwnerID)
		conds = append(conds, fmt.Sprintf("p.owner_id = $%d", len(args)))
	}
	if len(conds) > 0 {
		query += " AND " + strings.Join(conds, " AND ")
	}
	query += `
		GROUP BY p.id, p.name, p.code, c.name, p.status, p.phase, e.name, p.start_date, p.end_date, p.contract_amount
		ORDER BY p.name, p.id`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectSummaryReport{}
	for rows.Next() {
		var x ProjectSummaryReport
		if err := rows.Scan(&x.ProjectID, &x.ProjectName, &x.ProjectCode, &x.ClientName, &x.Status, &x.Phase,
			&x.OwnerName, &x.StartDate, &x.EndDate, &x.ContractAmount, &x.EmployeeCount, &x.TotalAllocation); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) ListDepartmentSummary(ctx context.Context) ([]deptRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.id, d.name, d.parent_id,
		       COUNT(DISTINCT ed.employee_id) AS employee_count,
		       COUNT(DISTINCT CASE WHEN p.status = 'active' THEN p.id END) AS active_project_count,
		       COALESCE(SUM(a.allocation_pct), 0) AS total_allocation,
		       (CASE WHEN COUNT(ed.employee_id) > 0 THEN COALESCE(SUM(a.allocation_pct), 0) / COUNT(ed.employee_id) ELSE 0 END)::float8 AS avg_allocation
		FROM departments d
		LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
		LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
		LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		LEFT JOIN projects p ON a.project_id = p.id
		WHERE d.deleted_at IS NULL
		GROUP BY d.id, d.name, d.parent_id, d.sort_order
		ORDER BY d.sort_order, d.name, d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []deptRow
	for rows.Next() {
		var x deptRow
		rp := &x.Report
		if err := rows.Scan(&rp.DepartmentID, &rp.DepartmentName, &x.ParentID, &rp.EmployeeCount,
			&rp.ActiveProjectCount, &rp.TotalAllocation, &rp.AvgAllocation); err != nil {
			return nil, err
		}
		x.ID = rp.DepartmentID
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) ListRecruitmentFunnel(ctx context.Context, f *RecruitmentFunnelFilter) ([]RecruitmentFunnelReport, error) {
	query := `
		SELECT j.id, j.title, d.name, COALESCE(j.status, ''), COALESCE(j.headcount, 0), COALESCE(j.filled_count, 0),
		       COUNT(DISTINCT CASE WHEN c.status = 'resume_uploaded' THEN c.id END),
		       COUNT(DISTINCT CASE WHEN c.status = 'screening' THEN c.id END),
		       COUNT(DISTINCT CASE WHEN c.status IN ('hr_intview', 'internal_intview', 'project_intview') THEN c.id END),
		       COUNT(DISTINCT CASE WHEN c.status = 'offer' THEN c.id END),
		       COUNT(DISTINCT CASE WHEN c.status = 'hired' THEN c.id END),
		       COUNT(DISTINCT CASE WHEN c.status = 'rejected' THEN c.id END)
		FROM jobs j
		LEFT JOIN departments d ON j.department_id = d.id
		LEFT JOIN applications a ON a.job_id = j.id AND a.deleted_at IS NULL
		LEFT JOIN candidates c ON a.candidate_id = c.id AND c.deleted_at IS NULL
		WHERE j.deleted_at IS NULL`
	var conds []string
	var args []any
	if f.DepartmentID > 0 {
		args = append(args, f.DepartmentID)
		conds = append(conds, fmt.Sprintf("j.department_id = $%d", len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("j.status = $%d", len(args)))
	}
	if len(conds) > 0 {
		query += " AND " + strings.Join(conds, " AND ")
	}
	query += `
		GROUP BY j.id, j.title, d.name, j.status, j.headcount, j.filled_count
		ORDER BY MAX(j.created_at) DESC, j.id DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecruitmentFunnelReport{}
	for rows.Next() {
		var x RecruitmentFunnelReport
		if err := rows.Scan(&x.JobID, &x.JobTitle, &x.DepartmentName, &x.Status, &x.Headcount, &x.FilledCount,
			&x.CandidatesNew, &x.CandidatesScreening, &x.CandidatesInterview, &x.CandidatesOffered,
			&x.CandidatesHired, &x.CandidatesRejected); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// CountMetric returns a non-allocation trend metric for the month starting at monthStart.
func (r *Repository) CountMetric(ctx context.Context, metric string, monthStart time.Time) (int, error) {
	var query string
	var args []any
	switch metric {
	case MetricActiveEmployees:
		query = `SELECT COUNT(*) FROM employees WHERE deleted_at IS NULL AND status = 'active'`
	case MetricActiveProjects:
		query = `SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active'`
	case MetricNewCandidates:
		query = `SELECT COUNT(*) FROM candidates WHERE deleted_at IS NULL AND created_at >= $1 AND created_at < $2`
		args = []any{monthStart, monthStart.AddDate(0, 1, 0)}
	case MetricHiredCount:
		query = `SELECT COUNT(*) FROM candidates WHERE deleted_at IS NULL AND status = 'hired' AND updated_at >= $1 AND updated_at < $2`
		args = []any{monthStart, monthStart.AddDate(0, 1, 0)}
	default:
		return 0, ErrInvalidMetric
	}
	var n int
	err := r.pool.QueryRow(ctx, query, args...).Scan(&n)
	return n, err
}

func (r *Repository) DashboardStats(ctx context.Context) (DashboardStats, error) {
	var s DashboardStats
	err := r.pool.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM employees WHERE deleted_at IS NULL),
		  (SELECT COUNT(*) FROM employees WHERE deleted_at IS NULL AND status = 'active'),
		  (SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL),
		  (SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active'),
		  (SELECT COUNT(*) FROM clients WHERE deleted_at IS NULL),
		  (SELECT COUNT(*) FROM jobs WHERE deleted_at IS NULL AND status = 'open'),
		  (SELECT COUNT(*) FROM approval_instances WHERE approval_status = 'pending'),
		  (SELECT COUNT(*) FROM (
		      SELECT e.id FROM employees e
		      LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		      WHERE e.deleted_at IS NULL AND e.status = 'active'
		      GROUP BY e.id
		      HAVING COALESCE(SUM(a.allocation_pct), 0) != 100) x)`).
		Scan(&s.TotalEmployees, &s.ActiveEmployees, &s.TotalProjects, &s.ActiveProjects, &s.TotalClients,
			&s.OpenPositions, &s.PendingApprovals, &s.AllocationIssues)
	return s, err
}

func (r *Repository) AllocationSummary(ctx context.Context) ([]AllocationSummaryItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.name, COUNT(DISTINCT ed.employee_id) AS employee_count, COALESCE(SUM(a.allocation_pct), 0)::float8
		FROM departments d
		LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
		LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
		LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		WHERE d.deleted_at IS NULL
		GROUP BY d.id, d.name
		ORDER BY employee_count DESC, d.id
		LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AllocationSummaryItem{}
	for rows.Next() {
		var it AllocationSummaryItem
		var total float64
		if err := rows.Scan(&it.Name, &it.EmployeeCount, &total); err != nil {
			return nil, err
		}
		n := it.EmployeeCount
		if n < 1 {
			n = 1
		}
		it.AvgAllocation = round2(total / float64(n))
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Repository) statusCounts(ctx context.Context, query string) ([]StatusCount, error) {
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatusCount{}
	for rows.Next() {
		var s StatusCount
		var st *string
		if err := rows.Scan(&st, &s.Count); err != nil {
			return nil, err
		}
		if st != nil {
			s.Status = *st
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ProjectStatusDistribution(ctx context.Context) ([]StatusCount, error) {
	return r.statusCounts(ctx, `SELECT status, COUNT(*) FROM projects WHERE deleted_at IS NULL GROUP BY status ORDER BY status`)
}

func (r *Repository) RecruitmentPipeline(ctx context.Context) ([]StatusCount, error) {
	return r.statusCounts(ctx, `SELECT status, COUNT(*) FROM candidates WHERE deleted_at IS NULL GROUP BY status ORDER BY status`)
}
