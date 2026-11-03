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

// EmployeeMetaByIDs returns employee_no, base_level and primary department for the given employees.
func (r *Repository) EmployeeMetaByIDs(ctx context.Context, ids []int) (map[int]EmployeeMeta, error) {
	out := make(map[int]EmployeeMeta, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.employee_no, e.base_level, ed.department_id, d.name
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
		if err := rows.Scan(&id, &m.EmployeeNo, &m.BaseLevel, &m.DepartmentID, &m.DepartmentName); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

// projectScope binds the request's data scope to args (see package datascope) and returns the condition a project
// row has to meet under it, or "" when the request is not limited: a person-scoped one sees the projects it leads or
// staffs, a department-scoped one the projects its own people lead, manage or staff. assignments is the alias to
// probe in project_assignments. Only the project's own columns are read, so every figure of a listed row stays the
// whole project's, as on the project pages.
func projectScope(ctx context.Context, args *[]any, assignments string) string {
	if selfEmpID, self := datascope.IsSelf(ctx); self {
		*args = append(*args, selfEmpID)
		return projectScopeCond(ctx, assignments, len(*args))
	}
	ids, scoped := datascope.From(ctx)
	if !scoped {
		return ""
	}
	*args = append(*args, ids)
	return projectScopeCond(ctx, assignments, len(*args))
}

// projectScopeCond is the SQL behind projectScope, at the placeholder holding its argument.
func projectScopeCond(ctx context.Context, assignments string, argIndex int) string {
	if _, self := datascope.IsSelf(ctx); self {
		return fmt.Sprintf(`(p.owner_id = $%[1]d OR p.project_manager_id = $%[1]d OR EXISTS (
			SELECT 1 FROM project_assignments %[2]s
			WHERE %[2]s.project_id = p.id AND %[2]s.employee_id = $%[1]d AND %[2]s.deleted_at IS NULL))`, argIndex, assignments)
	}
	people := fmt.Sprintf(`IN (SELECT sed.employee_id FROM employee_departments sed WHERE sed.department_id = ANY($%d))`, argIndex)
	return fmt.Sprintf(`(p.bu_id = ANY($%[3]d) OR p.owner_id %[1]s OR p.project_manager_id %[1]s OR EXISTS (
		SELECT 1 FROM project_assignments %[2]s
		WHERE %[2]s.project_id = p.id AND %[2]s.employee_id %[1]s AND %[2]s.deleted_at IS NULL))`, people, assignments, argIndex)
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
	if cond := projectScope(ctx, &args, "pa"); cond != "" {
		conds = append(conds, cond)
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
	// A scope-limited request counts only its own people, the departments themselves all staying listed (as in
	// ListHeadcountStructure): the report's tree needs the nodes, but no figure may be another department's.
	empCond := "TRUE"
	var args []any
	if ids, scoped := datascope.From(ctx); scoped {
		args = append(args, ids)
		empCond = datascope.ConditionFor(ctx, "e.id", len(args))
	}
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT d.id, d.name, d.parent_id,
		       COUNT(DISTINCT CASE WHEN %[1]s THEN ed.employee_id END) AS employee_count,
		       COUNT(DISTINCT CASE WHEN p.status = 'active' THEN p.id END) AS active_project_count,
		       COALESCE(SUM(a.allocation_pct), 0) AS total_allocation,
		       (CASE WHEN COUNT(DISTINCT CASE WHEN %[1]s THEN ed.employee_id END) > 0
		             THEN COALESCE(SUM(a.allocation_pct), 0) / COUNT(DISTINCT CASE WHEN %[1]s THEN ed.employee_id END)
		             ELSE 0 END)::float8 AS avg_allocation
		FROM departments d
		LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
		LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND e.status = 'active' AND (%[1]s)
		LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		LEFT JOIN projects p ON a.project_id = p.id
		WHERE d.deleted_at IS NULL
		GROUP BY d.id, d.name, d.parent_id, d.sort_order
		ORDER BY d.sort_order, d.name, d.id`, empCond), args...)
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

	// The total allocation each active project resource holds today, then how many are over, idle or under. The
	// allocation page is where each count opens (?state=) and lists project resources only; and a project someone joins
	// later is not an allocation yet, so a person whose only join date is in the future is idle now.
	today := bizdate.Today(time.Now()).Format("2006-01-02")
	joinArg := len(args) + 1
	args = append(args, today)
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FILTER (WHERE total > 100),
		       COUNT(*) FILTER (WHERE total = 0),
		       COUNT(*) FILTER (WHERE total > 0 AND total < 100)
		FROM (
		  SELECT COALESCE(SUM(a.allocation_pct), 0) AS total
		  FROM employees e
		  LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
		    AND a.join_date <= $%d::date
		  WHERE e.deleted_at IS NULL AND e.status = 'active' AND e.is_project_resource = TRUE%s
		  GROUP BY e.id) x`, joinArg, peopleScope), args...).Scan(&s.AllocationOver, &s.AllocationIdle, &s.AllocationUnder); err != nil {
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
	if err != nil {
		return a, err
	}
	if err = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active' AND estimated_end_date IS NULL`).
		Scan(&a.ProjectsMissingEnd); err != nil {
		return a, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, to_char(estimated_end_date, 'YYYY-MM-DD') FROM projects
		WHERE deleted_at IS NULL AND status = 'active' AND estimated_end_date BETWEEN $1::date AND $1::date + 30
		ORDER BY estimated_end_date, id LIMIT $2`, today, EndingProjectsLimit)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	a.EndingProjects = []EndingProject{}
	for rows.Next() {
		var p EndingProject
		if err := rows.Scan(&p.ID, &p.Name, &p.EstimatedEndDate); err != nil {
			return a, err
		}
		a.EndingProjects = append(a.EndingProjects, p)
	}
	return a, rows.Err()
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

// activePeople is the condition that limits the employees e of a structure query to the caller's departments (empty
// when not scoped) and the arguments it binds, which start at $1.
func activePeople(ctx context.Context) (string, []any) {
	if scope, scoped := datascope.From(ctx); scoped {
		return " AND " + datascope.ConditionFor(ctx, "e.id", 1), []any{scope}
	}
	return "", nil
}

func (r *Repository) labelCounts(ctx context.Context, query string, args ...any) ([]LabelCount, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LabelCount{}
	for rows.Next() {
		var it LabelCount
		if err := rows.Scan(&it.Label, &it.Count); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// PositionStructure counts the active staff by position, largest first; an empty position is one group.
func (r *Repository) PositionStructure(ctx context.Context) ([]LabelCount, error) {
	cond, args := activePeople(ctx)
	return r.labelCounts(ctx, `
		SELECT COALESCE(e.position, ''), COUNT(*) FROM employees e
		WHERE e.deleted_at IS NULL AND e.status = 'active'`+cond+`
		GROUP BY 1 ORDER BY 2 DESC, 1`, args...)
}

// LevelStructure counts the active staff by company level, from junior up.
func (r *Repository) LevelStructure(ctx context.Context) ([]LabelCount, error) {
	cond, args := activePeople(ctx)
	return r.labelCounts(ctx, `
		SELECT COALESCE(e.base_level, ''), COUNT(*) FROM employees e
		WHERE e.deleted_at IS NULL AND e.status = 'active'`+cond+`
		GROUP BY 1 ORDER BY COALESCE(array_position(ARRAY['intern','junior','mid','senior','staff','expert'], COALESCE(e.base_level, '')), 99), 1`, args...)
}

// UnitStructure counts the active staff by the top-level department of their primary department, split into those
// working on a project today, project resources with none (idle, as in DashboardStats), and the rest.
func (r *Repository) UnitStructure(ctx context.Context, today time.Time) ([]UnitStructureItem, error) {
	cond, args := activePeople(ctx)
	args = append(args, today.Format("2006-01-02"))
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		WITH RECURSIVE tree AS (
		  SELECT id, id AS root FROM departments WHERE deleted_at IS NULL AND (parent_id IS NULL OR parent_id = 0)
		  UNION ALL
		  SELECT d.id, tree.root FROM departments d JOIN tree ON d.parent_id = tree.id WHERE d.deleted_at IS NULL
		), staff AS (
		  SELECT e.id, e.is_project_resource, tree.root,
		         EXISTS (SELECT 1 FROM project_assignments a WHERE a.employee_id = e.id AND a.status = 'active'
		                 AND a.deleted_at IS NULL AND a.join_date <= $%d::date) AS busy
		  FROM employees e
		  LEFT JOIN employee_departments ed ON ed.employee_id = e.id AND ed.is_primary = TRUE
		  LEFT JOIN tree ON tree.id = ed.department_id
		  WHERE e.deleted_at IS NULL AND e.status = 'active'%s
		)
		SELECT COALESCE(d.name, ''),
		       COUNT(*) FILTER (WHERE s.is_project_resource AND s.busy),
		       COUNT(*) FILTER (WHERE s.is_project_resource AND NOT s.busy),
		       COUNT(*) FILTER (WHERE NOT s.is_project_resource)
		FROM staff s LEFT JOIN departments d ON d.id = s.root
		GROUP BY d.id, d.name
		ORDER BY COUNT(*) DESC, d.id`, len(args), cond), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnitStructureItem{}
	for rows.Next() {
		var it UnitStructureItem
		if err := rows.Scan(&it.Name, &it.Busy, &it.Idle, &it.Other); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ClientShare adds up, per client, the allocation of the active staff on its running assignments today.
func (r *Repository) ClientShare(ctx context.Context, today time.Time) ([]ClientShareItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.name, COALESCE(SUM(a.allocation_pct), 0)::float8 / 100
		FROM project_assignments a
		JOIN employees e ON e.id = a.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
		JOIN projects p ON p.id = a.project_id AND p.deleted_at IS NULL
		JOIN clients c ON c.id = p.client_id AND c.deleted_at IS NULL
		WHERE a.status = 'active' AND a.deleted_at IS NULL AND a.join_date <= $1::date
		GROUP BY c.id, c.name
		ORDER BY 2 DESC, c.id`, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClientShareItem{}
	for rows.Next() {
		var it ClientShareItem
		if err := rows.Scan(&it.Name, &it.FTE); err != nil {
			return nil, err
		}
		it.FTE = round2(it.FTE)
		out = append(out, it)
	}
	return out, rows.Err()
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

// projectMetaRow holds metadata for client/project man-month matrix.
type projectMetaRow struct {
	ProjectID   int
	ProjectName string
	ProjectCode *string
	ClientID    *int
	ClientName  *string
	BillingType string
	Status      string
}

func (r *Repository) ListProjectsForManmonth(ctx context.Context, clientID, projectID int) ([]projectMetaRow, error) {
	query := `
		SELECT p.id, p.name, p.code, p.client_id, c.name, COALESCE(p.billing_type, 'TM'), p.status
		FROM projects p
		LEFT JOIN clients c ON p.client_id = c.id
		WHERE p.deleted_at IS NULL`
	var conds []string
	var args []any
	if clientID > 0 {
		args = append(args, clientID)
		conds = append(conds, fmt.Sprintf("p.client_id = $%d", len(args)))
	}
	if projectID > 0 {
		args = append(args, projectID)
		conds = append(conds, fmt.Sprintf("p.id = $%d", len(args)))
	}
	if cond := projectScope(ctx, &args, "pa"); cond != "" {
		conds = append(conds, cond)
	}
	if len(conds) > 0 {
		query += " AND " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY COALESCE(c.name, ''), p.name, p.id"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []projectMetaRow
	for rows.Next() {
		var x projectMetaRow
		if err := rows.Scan(&x.ProjectID, &x.ProjectName, &x.ProjectCode, &x.ClientID, &x.ClientName, &x.BillingType, &x.Status); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type headcountDeptRow struct {
	ID       int
	ParentID *int
	Item     HeadcountStructureItem
}

func (r *Repository) ListHeadcountStructure(ctx context.Context, periodStart, periodEnd time.Time) ([]headcountDeptRow, error) {
	empCond := "TRUE"
	args := []any{periodStart, periodEnd}
	if ids, scoped := datascope.From(ctx); scoped {
		args = append(args, ids)
		empCond = datascope.ConditionFor(ctx, "e.id", len(args))
	}
	query := fmt.Sprintf(`
		SELECT d.id, d.name, d.parent_id,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' THEN e.id END) AS active_headcount,
		       COUNT(DISTINCT CASE WHEN e.hire_date >= $1 AND e.hire_date < $2 THEN e.id END) AS new_hires,
		       COUNT(DISTINCT CASE WHEN e.status = 'resigned' AND (
		           (e.resign_date IS NOT NULL AND e.resign_date >= $1 AND e.resign_date < $2)
		           OR (e.resign_date IS NULL AND e.updated_at >= $1 AND e.updated_at < $2)
		       ) THEN e.id END) AS resignations,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' AND e.base_level = 'intern' THEN e.id END) AS intern_count,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' AND COALESCE(e.base_level, 'junior') = 'junior' THEN e.id END) AS junior_count,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' AND e.base_level = 'mid' THEN e.id END) AS mid_count,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' AND e.base_level = 'senior' THEN e.id END) AS senior_count,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' AND e.base_level = 'staff' THEN e.id END) AS staff_count,
		       COUNT(DISTINCT CASE WHEN e.status = 'active' AND e.base_level = 'expert' THEN e.id END) AS expert_count
		FROM departments d
		LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
		LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND (%s)
		WHERE d.deleted_at IS NULL
		GROUP BY d.id, d.name, d.parent_id, d.sort_order
		ORDER BY d.sort_order, d.name, d.id`, empCond)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []headcountDeptRow
	for rows.Next() {
		var x headcountDeptRow
		it := &x.Item
		if err := rows.Scan(&it.DepartmentID, &it.DepartmentName, &x.ParentID,
			&it.ActiveHeadcount, &it.NewHires, &it.Resignations,
			&it.InternCount, &it.JuniorCount, &it.MidCount, &it.SeniorCount, &it.StaffCount, &it.ExpertCount); err != nil {
			return nil, err
		}
		x.ID = it.DepartmentID
		it.NetChange = it.NewHires - it.Resignations
		denom := it.ActiveHeadcount + it.Resignations
		if denom > 0 {
			it.TurnoverRate = round2(float64(it.Resignations) * 100.0 / float64(denom))
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) ListCertificationCoverage(ctx context.Context, f *CertificationCoverageFilter) ([]CertificationCoverageItem, error) {
	query := `
		SELECT p.id, p.name, p.code, p.client_id, c.name, p.status, COALESCE(p.cert_levels, ARRAY[]::text[])
		FROM projects p
		LEFT JOIN clients c ON p.client_id = c.id
		WHERE p.deleted_at IS NULL`
	var conds []string
	var args []any
	if f.ClientID > 0 {
		args = append(args, f.ClientID)
		conds = append(conds, fmt.Sprintf("p.client_id = $%d", len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("p.status = $%d", len(args)))
	}
	if cond := projectScope(ctx, &args, "pa"); cond != "" {
		conds = append(conds, cond)
	}
	if len(conds) > 0 {
		query += " AND " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY COALESCE(c.name, ''), p.name, p.id"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []CertificationCoverageItem
	var projectIDs []int
	for rows.Next() {
		var it CertificationCoverageItem
		if err := rows.Scan(&it.ProjectID, &it.ProjectName, &it.ProjectCode, &it.ClientID, &it.ClientName, &it.Status, &it.RequiredCertLevels); err != nil {
			return nil, err
		}
		if it.RequiredCertLevels == nil {
			it.RequiredCertLevels = []string{}
		}
		it.UncertifiedMembers = []UncertifiedMember{}
		projects = append(projects, it)
		projectIDs = append(projectIDs, it.ProjectID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return projects, nil
	}

	// Query active members and whether they hold any valid project or client certification for the project.
	memberArgs := []any{projectIDs}
	empScopeCond := "TRUE"
	if ids, scoped := datascope.From(ctx); scoped {
		memberArgs = append(memberArgs, ids)
		empScopeCond = datascope.ConditionFor(ctx, "e.id", len(memberArgs))
	}
	memberQuery := fmt.Sprintf(`
		SELECT DISTINCT ON (pa.project_id, e.id)
		       pa.project_id, p.client_id, p.cert_levels,
		       e.id, e.name, e.employee_no, pa.project_level,
		       EXISTS (
		           SELECT 1 FROM employee_project_certifications epc
		           WHERE epc.employee_id = e.id AND epc.project_id = pa.project_id AND epc.deleted_at IS NULL
		             AND (COALESCE(array_length(p.cert_levels, 1), 0) = 0 OR epc.level = ANY(p.cert_levels))
		       ) OR (
		           p.client_id IS NOT NULL AND EXISTS (
		               SELECT 1 FROM employee_client_certifications ecc
		               WHERE ecc.employee_id = e.id AND ecc.client_id = p.client_id AND ecc.deleted_at IS NULL
		                 AND (COALESCE(array_length(p.cert_levels, 1), 0) = 0 OR ecc.level = ANY(p.cert_levels))
		           )
		       ) AS is_certified
		FROM project_assignments pa
		JOIN projects p ON p.id = pa.project_id
		JOIN employees e ON e.id = pa.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
		WHERE pa.project_id = ANY($1) AND pa.status = 'active' AND pa.deleted_at IS NULL AND (%s)
		ORDER BY pa.project_id, e.id`, empScopeCond)

	mRows, err := r.pool.Query(ctx, memberQuery, memberArgs...)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()

	byProj := make(map[int]int, len(projects))
	for i := range projects {
		byProj[projects[i].ProjectID] = i
	}
	for mRows.Next() {
		var projID int
		var clientID *int
		var certLevels []string
		var empID int
		var empName, empNo string
		var projLevel *string
		var isCertified bool
		if err := mRows.Scan(&projID, &clientID, &certLevels, &empID, &empName, &empNo, &projLevel, &isCertified); err != nil {
			return nil, err
		}
		idx, ok := byProj[projID]
		if !ok {
			continue
		}
		it := &projects[idx]
		it.ActiveMemberCount++
		if isCertified {
			it.CertifiedCount++
		} else {
			it.UncertifiedCount++
			it.UncertifiedMembers = append(it.UncertifiedMembers, UncertifiedMember{
				EmployeeID:   empID,
				EmployeeName: empName,
				EmployeeNo:   empNo,
				ProjectLevel: projLevel,
			})
		}
	}
	if err := mRows.Err(); err != nil {
		return nil, err
	}

	for i := range projects {
		it := &projects[i]
		if it.ActiveMemberCount > 0 {
			it.CoverageRate = round2(float64(it.CertifiedCount) * 100.0 / float64(it.ActiveMemberCount))
		} else {
			it.CoverageRate = 100.0
		}
	}
	return projects, nil
}

func (r *Repository) ListProjectChurn(ctx context.Context, f *ProjectChurnFilter, periodStart, periodEnd time.Time) ([]ProjectChurnItem, error) {
	empScopeCond := "TRUE"
	logScopeCond := "TRUE"
	args := []any{periodStart, periodEnd}
	if ids, scoped := datascope.From(ctx); scoped {
		args = append(args, ids)
		empScopeCond = datascope.ConditionFor(ctx, "pa.employee_id", len(args))
		logScopeCond = datascope.ConditionFor(ctx, "l.employee_id", len(args))
	}

	var projConds []string
	if f.ClientID > 0 {
		args = append(args, f.ClientID)
		projConds = append(projConds, fmt.Sprintf("p.client_id = $%d", len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		projConds = append(projConds, fmt.Sprintf("p.status = $%d", len(args)))
	}
	if cond := projectScope(ctx, &args, "pa2"); cond != "" {
		projConds = append(projConds, cond)
	}
	projWhere := "p.deleted_at IS NULL"
	if len(projConds) > 0 {
		projWhere += " AND " + strings.Join(projConds, " AND ")
	}

	query := fmt.Sprintf(`
		WITH active_counts AS (
			SELECT pa.project_id, COUNT(DISTINCT pa.employee_id) AS current_members
			FROM project_assignments pa
			JOIN employees e ON e.id = pa.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
			WHERE pa.status = 'active' AND pa.deleted_at IS NULL AND (%s)
			GROUP BY pa.project_id
		),
		event_counts AS (
			SELECT p_id AS project_id,
			       COUNT(*) FILTER (WHERE action = 'join') AS joined_count,
			       COUNT(*) FILTER (WHERE action = 'leave') AS left_count,
			       COUNT(*) FILTER (WHERE action = 'transfer_in') AS transferred_in,
			       COUNT(*) FILTER (WHERE action = 'transfer_out') AS transferred_out,
			       COUNT(*) FILTER (WHERE action = 'rebalance') AS rebalanced_count
			FROM (
				SELECT l.project_id AS p_id, l.action
				FROM assignment_change_logs l
				WHERE l.project_id IS NOT NULL
				  AND l.action IN ('join', 'leave', 'rebalance')
				  AND COALESCE(l.effective_date::timestamp, l.occurred_at) >= $1
				  AND COALESCE(l.effective_date::timestamp, l.occurred_at) < $2
				  AND (%s)
				UNION ALL
				SELECT l.project_id AS p_id, 'transfer_out' AS action
				FROM assignment_change_logs l
				WHERE l.project_id IS NOT NULL
				  AND l.action = 'transfer'
				  AND COALESCE(l.effective_date::timestamp, l.occurred_at) >= $1
				  AND COALESCE(l.effective_date::timestamp, l.occurred_at) < $2
				  AND (%s)
				UNION ALL
				SELECT l.to_project_id AS p_id, 'transfer_in' AS action
				FROM assignment_change_logs l
				WHERE l.to_project_id IS NOT NULL
				  AND l.action = 'transfer'
				  AND COALESCE(l.effective_date::timestamp, l.occurred_at) >= $1
				  AND COALESCE(l.effective_date::timestamp, l.occurred_at) < $2
				  AND (%s)
			) ev
			GROUP BY p_id
		)
		SELECT p.id, p.name, p.code, p.client_id, c.name, p.status,
		       COALESCE(ac.current_members, 0),
		       COALESCE(ec.joined_count, 0),
		       COALESCE(ec.left_count, 0),
		       COALESCE(ec.transferred_in, 0),
		       COALESCE(ec.transferred_out, 0),
		       COALESCE(ec.rebalanced_count, 0)
		FROM projects p
		LEFT JOIN clients c ON p.client_id = c.id
		LEFT JOIN active_counts ac ON ac.project_id = p.id
		LEFT JOIN event_counts ec ON ec.project_id = p.id
		WHERE %s
		ORDER BY COALESCE(c.name, ''), p.name, p.id`,
		empScopeCond, logScopeCond, logScopeCond, logScopeCond, projWhere)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectChurnItem
	for rows.Next() {
		var it ProjectChurnItem
		if err := rows.Scan(&it.ProjectID, &it.ProjectName, &it.ProjectCode, &it.ClientID, &it.ClientName, &it.Status,
			&it.CurrentMembers, &it.JoinedCount, &it.LeftCount, &it.TransferredIn, &it.TransferredOut, &it.RebalancedCount); err != nil {
			return nil, err
		}
		totalDepartures := it.LeftCount + it.TransferredOut
		denom := it.CurrentMembers + totalDepartures
		if denom > 0 {
			it.ChurnRate = round2(float64(totalDepartures) * 100.0 / float64(denom))
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
