package report

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dgt-saas/backend/internal/modules/recruit"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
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
		conds = append(conds, fmt.Sprintf("(p.owner_id = $%d OR p.project_manager_id = $%d)", len(args), len(args)))
	}
	if selfEmpID, self := datascope.IsSelf(ctx); self {
		args = append(args, selfEmpID)
		idx := len(args)
		conds = append(conds, fmt.Sprintf(`(
			p.owner_id = $%d OR p.project_manager_id = $%d OR EXISTS (
				SELECT 1 FROM project_assignments pa
				WHERE pa.project_id = p.id AND pa.employee_id = $%d AND pa.deleted_at IS NULL
			)
		)`, idx, idx, idx))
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

// CountMetric returns a non-allocation trend metric for the month starting at monthStart.
func (r *Repository) CountMetric(ctx context.Context, metric string, monthStart time.Time) (int, error) {
	var query string
	var args []any
	switch metric {
	case MetricActiveEmployees:
		query = `SELECT COUNT(*) FROM employees e WHERE e.deleted_at IS NULL AND e.status = 'active'`
		if scope, scoped := datascope.From(ctx); scoped {
			query += " AND " + datascope.ConditionFor(ctx, "e.id", 1)
			args = []any{scope}
		}
	case MetricActiveProjects:
		query = `SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active'`
	case MetricNewCandidates:
		// event: resumes added in the month, the talent pool included (no recruit.PipelineOnly), so moving a
		// person to the pool later does not change a month already reported
		from, to := recruitMonth(monthStart)
		query = `SELECT COUNT(*) FROM candidates c WHERE ` + recruit.NotDeleted("c") + ` AND c.created_at >= $1 AND c.created_at < $2`
		args = []any{from, to}
	case MetricHiredCount:
		// event: people whose status became 已入职 in the month. There is no "hired at" column; the timeline
		// records the move, and a person who was moved there twice is counted once
		from, to := recruitMonth(monthStart)
		query = `SELECT COUNT(DISTINCT e.candidate_id)
			FROM candidate_timeline_events e JOIN candidates c ON c.id = e.candidate_id
			WHERE ` + recruit.NotDeleted("c") + ` AND e.event_type = '状态变更' AND e.to_value = '已入职'
			  AND e.created_at >= $1 AND e.created_at < $2`
		args = []any{from, to}
	default:
		return 0, ErrInvalidMetric
	}
	var n int
	err := r.pool.QueryRow(ctx, query, args...).Scan(&n)
	return n, err
}

// recruitMonth is the month starting at monthStart as the half-open UTC range of the business time zone's
// month, for timestamptz comparisons.
func recruitMonth(monthStart time.Time) (time.Time, time.Time) {
	from := time.Date(monthStart.Year(), monthStart.Month(), 1, 0, 0, 0, 0, bizdate.Zone)
	return from, from.AddDate(0, 1, 0)
}

// DashboardStats counts people and what they work on. A department-scoped request (see package datascope) counts only
// the people of its departments, and leaves out what has no department: projects, clients, vacancies, approvals.
func (r *Repository) DashboardStats(ctx context.Context) (DashboardStats, error) {
	var s DashboardStats
	scope, scoped := datascope.From(ctx)
	var args []any
	peopleScope := ""
	if scoped {
		args = []any{scope}
		peopleScope = " AND " + datascope.ConditionFor(ctx, "e.id", 1)
	}

	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE e.status = 'active')
		FROM employees e WHERE e.deleted_at IS NULL`+peopleScope, args...).Scan(&s.TotalEmployees, &s.ActiveEmployees); err != nil {
		return s, err
	}

	// the total allocation of each active employee, then how many are over, idle or under
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE total > 100),
		       COUNT(*) FILTER (WHERE total = 0),
		       COUNT(*) FILTER (WHERE total > 0 AND total < 100)
		FROM (
		  SELECT COALESCE(SUM(a.allocation_pct), 0) AS total
		  FROM employees e
		  LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		  WHERE e.deleted_at IS NULL AND e.status = 'active'`+peopleScope+`
		  GROUP BY e.id) x`, args...).Scan(&s.AllocationOver, &s.AllocationIdle, &s.AllocationUnder); err != nil {
		return s, err
	}
	s.AllocationIssues = s.AllocationOver + s.AllocationIdle + s.AllocationUnder
	if scoped {
		return s, nil
	}

	err := r.pool.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL),
		  (SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active'),
		  (SELECT COUNT(*) FROM clients WHERE deleted_at IS NULL),
		  (SELECT COUNT(*) FROM job_vacancies WHERE status = '招聘中'),
		  (SELECT COUNT(*) FROM approval_instances WHERE approval_status = 'pending')`).
		Scan(&s.TotalProjects, &s.ActiveProjects, &s.TotalClients, &s.OpenPositions, &s.PendingApprovals)
	return s, err
}

// DashboardAttention counts what is about to go wrong. today is the business day.
func (r *Repository) DashboardAttention(ctx context.Context, today time.Time) (DashboardAttention, error) {
	var a DashboardAttention
	err := r.pool.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM projects
		    WHERE deleted_at IS NULL AND status = 'active' AND estimated_end_date BETWEEN $1::date AND $1::date + 30),
		  -- an asset still out on a loan whose latest hand-over was a loan past its due date
		  (SELECT COUNT(*) FROM assets s
		    WHERE s.deleted_at IS NULL AND s.status = 'assigned'
		      AND (SELECT ev.assign_type = 'borrow' AND ev.borrow_due_date < $1::date
		           FROM asset_lifecycle_events ev
		           WHERE ev.asset_id = s.id AND ev.event_type = 'assign'
		           ORDER BY ev.occurred_at DESC, ev.id DESC LIMIT 1))`, today).
		Scan(&a.ProjectsEndingSoon, &a.AssetsBorrowOverdue)
	return a, err
}

func (r *Repository) AllocationSummary(ctx context.Context) ([]AllocationSummaryItem, error) {
	// a department-scoped request lists only the departments of its scope
	where := ""
	var args []any
	if scope, scoped := datascope.From(ctx); scoped {
		if _, self := datascope.IsSelf(ctx); self {
			where = " AND d.id IN (SELECT ed2.department_id FROM employee_departments ed2 WHERE ed2.employee_id = ANY($1))"
		} else {
			where = " AND d.id = ANY($1)"
		}
		args = []any{scope}
	}
	rows, err := r.pool.Query(ctx, `
		SELECT d.name, COUNT(DISTINCT ed.employee_id) AS employee_count, COALESCE(SUM(a.allocation_pct), 0)::float8
		FROM departments d
		LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
		LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
		LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		WHERE d.deleted_at IS NULL`+where+`
		GROUP BY d.id, d.name
		ORDER BY employee_count DESC, d.id
		LIMIT 10`, args...)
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

// RecruitmentPipeline is a stock figure: who stands at which stage now, in the hiring pipeline only.
// This company-wide count is a dashboard number, not a candidate list, so it does not apply the
// recruitment owner scope (the dashboard is authorised by dashboard:view / report:view).
func (r *Repository) RecruitmentPipeline(ctx context.Context) ([]StatusCount, error) {
	return r.statusCounts(ctx, `
		SELECT c.current_status, COUNT(*) FROM candidates c
		WHERE `+recruit.NotDeleted("c")+` AND `+recruit.PipelineOnly("c")+`
		GROUP BY c.current_status
		ORDER BY array_position(ARRAY['待审','待约面','面试中','待录用','待入职','已入职','淘汰'], c.current_status)`)
}
