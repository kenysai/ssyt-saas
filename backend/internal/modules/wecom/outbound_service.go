package wecom

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/modules/company"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OutboundService previews (and later applies) the push of local employees into the WeCom address book.
//
// Two credentials are involved, and they are not interchangeable: even with the address-book sync permission, WeCom
// refuses to let the address-book sync secret read contact details from a new IP (48009), while that secret is the
// only one that may write. So reads go through the application secret (reader) and writes through the sync secret
// (writer). The preview only reads.
type OutboundService struct {
	reader *client.Client
	writer *client.Client
	pool   *pgxpool.Pool
	echo   *PushEcho
}

// memberFetchWorkers is how many department member lists are in flight at once. WeCom allows far more per minute;
// eight keeps a 75-department preview at a few seconds without hammering the endpoint.
const memberFetchWorkers = 8

func NewOutboundService(reader, writer *client.Client, pool *pgxpool.Pool, echo *PushEcho) *OutboundService {
	return &OutboundService{reader: reader, writer: writer, pool: pool, echo: echo}
}

// PreviewEmployees reports what pushing the employees of the WeCom-synced company would change. It writes nothing:
// it reads the WeCom directory with the application credential and compares it with the local records.
func (s *OutboundService) PreviewEmployees(ctx context.Context) (*OutboundPreview, error) {
	preview, _, err := s.load(ctx)
	return preview, err
}

// load reads both sides and computes the preview. Apply runs it again right before writing, so that it writes what is
// true now rather than what a page showed earlier.
func (s *OutboundService) load(ctx context.Context) (*OutboundPreview, []OutboundEmployee, error) {
	companyID, err := company.SyncedCompanyID(ctx, s.pool)
	if err != nil {
		return nil, nil, err
	}
	if companyID == 0 {
		return nil, nil, ErrNoSyncedCompany
	}

	members, failures, err := s.listMembers(ctx)
	if err != nil {
		return nil, nil, err
	}
	locals, err := s.listEmployees(ctx, companyID)
	if err != nil {
		return nil, nil, err
	}

	preview := buildOutboundPreview(locals, members)
	preview.Summary.ReadFailures = failures
	if failures > 0 {
		preview.Problems = append(preview.Problems, fmt.Sprintf(
			"%d 个部门的成员读取失败，预览可能不完整：检查应用的可见范围和通讯录权限", failures))
	}
	preview.GeneratedAt = time.Now().Format(time.RFC3339)
	return preview, locals, nil
}

// listMembers reads every member of the directory. A department a member belongs to is listed once per department;
// the member is staged once. An empty directory is refused rather than read as "everyone must be created": it is
// almost always the app's visible range or permissions, and acting on it would duplicate the whole company.
func (s *OutboundService) listMembers(ctx context.Context) ([]client.UserResponse, int, error) {
	depts, err := s.reader.GetDepartmentList(ctx)
	if err != nil {
		return nil, 0, classifyWeComError(fmt.Errorf("failed to get departments from WeCom: %w", err))
	}
	if len(depts.Department) == 0 {
		return nil, 0, ErrSyncNoDepartments
	}

	// A company has dozens of departments and every member list is its own call; one at a time made the preview take
	// half a minute. A few in flight cut that to seconds while staying well inside WeCom's rate limits.
	type fetched struct {
		index int
		users []client.UserResponse
		err   error
	}
	jobs := make(chan int)
	results := make(chan fetched, len(depts.Department))
	var wg sync.WaitGroup
	for w := 0; w < memberFetchWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				users, err := s.reader.GetDepartmentUsers(ctx, depts.Department[index].ID)
				var list []client.UserResponse
				if users != nil {
					list = users.UserList
				}
				results <- fetched{index: index, users: list, err: err}
			}
		}()
	}
	go func() {
		for index := range depts.Department {
			jobs <- index
		}
		close(jobs)
	}()
	wg.Wait()
	close(results)

	perDepartment := make([][]client.UserResponse, len(depts.Department))
	failures := 0
	for r := range results {
		if r.err != nil {
			// One department the app may not read must not fail the whole preview; it is reported instead, because
			// the members it holds would look like creates.
			failures++
			zap.L().Warn("wecom outbound preview: failed to list members of a department",
				zap.Int("department_id", depts.Department[r.index].ID), zap.Error(r.err))
			continue
		}
		perDepartment[r.index] = r.users
	}

	seen := make(map[string]bool)
	members := make([]client.UserResponse, 0, len(depts.Department))
	for _, list := range perDepartment {
		for _, user := range list {
			if seen[user.UserID] {
				continue
			}
			seen[user.UserID] = true
			members = append(members, user)
		}
	}
	if len(members) == 0 {
		return nil, failures, ErrSyncNoMembers
	}
	return members, failures, nil
}

// listEmployees reads the local employees of the synced company, each with the departments it belongs to.
func (s *OutboundService) listEmployees(ctx context.Context, companyID int) ([]OutboundEmployee, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.employee_no, e.name, COALESCE(e.wecom_userid, ''), e.status,
		       COALESCE(e.email, ''), COALESCE(e.phone, ''), COALESCE(e.telephone, ''),
		       COALESCE(e.position, ''), COALESCE(e.alias, ''), COALESCE(e.english_name, ''),
		       COALESCE(e.gender, ''), COALESCE(e.wecom_pushed_fingerprint, '')
		FROM employees e
		WHERE e.company_id = $1 AND e.deleted_at IS NULL
		ORDER BY e.employee_no, e.id
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	employees := make([]OutboundEmployee, 0)
	byID := make(map[int]int, len(employees))
	for rows.Next() {
		var e OutboundEmployee
		if err := rows.Scan(&e.ID, &e.EmployeeNo, &e.Name, &e.WeComUserID, &e.Status,
			&e.Email, &e.Phone, &e.Telephone, &e.Position, &e.Alias, &e.EnglishName, &e.Gender, &e.PushedFingerprint); err != nil {
			return nil, err
		}
		byID[e.ID] = len(employees)
		employees = append(employees, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(employees) == 0 {
		return employees, nil
	}

	ids := make([]int, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	// A local department stands for a WeCom department in two places: the explicit mapping (wecom_department_map, made on
	// the department mapping page) and the wx_dept_id the sync itself writes. The explicit mapping wins; several explicit
	// mappings for one department are ambiguous, and the push must not guess which one it means.
	deptRows, err := s.pool.Query(ctx, `
		SELECT ed.employee_id, d.id, d.name, d.wx_dept_id, m.explicit_count, m.explicit_wx,
		       ed.is_primary, COALESCE(d.leader_id = ed.employee_id, false)
		FROM employee_departments ed
		JOIN departments d ON d.id = ed.department_id AND d.deleted_at IS NULL
		LEFT JOIN LATERAL (
			SELECT count(*) AS explicit_count, min(wx_dept_id) AS explicit_wx
			FROM wecom_department_map WHERE department_id = d.id
		) m ON true
		WHERE ed.employee_id = ANY($1)
		ORDER BY d.id
	`, ids)
	if err != nil {
		return nil, err
	}
	defer deptRows.Close()
	for deptRows.Next() {
		var employeeID, explicitCount int
		var d OutboundDepartment
		var syncedWx, explicitWx *int
		if err := deptRows.Scan(&employeeID, &d.ID, &d.Name, &syncedWx, &explicitCount, &explicitWx,
			&d.Primary, &d.Leader); err != nil {
			return nil, err
		}
		switch {
		case explicitCount == 1 && explicitWx != nil:
			d.WxDeptID = *explicitWx
		case explicitCount > 1:
			d.Ambiguous = true
		case syncedWx != nil && *syncedWx > 0:
			d.WxDeptID = *syncedWx
		}
		if i, ok := byID[employeeID]; ok {
			employees[i].Departments = append(employees[i].Departments, d)
		}
	}
	return employees, deptRows.Err()
}
