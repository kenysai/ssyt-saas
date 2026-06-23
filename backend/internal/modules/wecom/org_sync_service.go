package wecom

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OrgSyncService handles organization sync with WeCom
type OrgSyncService struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewOrgSyncService(client *client.Client, pool *pgxpool.Pool) *OrgSyncService {
	return &OrgSyncService{client: client, pool: pool}
}

// SyncDepartments syncs departments from WeCom
func (s *OrgSyncService) SyncDepartments(ctx context.Context) (*OrgSyncRecord, error) {
	record := &OrgSyncRecord{
		SyncType:  "department",
		Status:    "running",
		StartedAt: time.Now(),
	}

	// Create sync record
	err := s.createSyncRecord(ctx, record)
	if err != nil {
		return nil, fmt.Errorf("failed to create sync record: %w", err)
	}

	// Get departments from WeCom
	depts, err := s.client.GetDepartmentList(ctx)
	if err != nil {
		s.markSyncFailed(ctx, record, err.Error())
		return record, fmt.Errorf("failed to get departments from WeCom: %w", err)
	}

	// Sync each department
	syncedCount := 0
	for _, dept := range depts.Department {
		err := s.syncDepartment(ctx, dept)
		if err == nil {
			syncedCount++
		}
	}

	// Mark sync complete
	now := time.Now()
	record.Status = "completed"
	record.CompletedAt = &now
	details := fmt.Sprintf(`{"synced": %d, "total": %d}`, syncedCount, len(depts.Department))
	record.Details = &details
	s.updateSyncRecord(ctx, record)

	return record, nil
}

// SyncEmployees syncs employees from WeCom
func (s *OrgSyncService) SyncEmployees(ctx context.Context) (*OrgSyncRecord, error) {
	record := &OrgSyncRecord{
		SyncType:  "employee",
		Status:    "running",
		StartedAt: time.Now(),
	}

	err := s.createSyncRecord(ctx, record)
	if err != nil {
		return nil, fmt.Errorf("failed to create sync record: %w", err)
	}

	// Get all departments first
	depts, err := s.client.GetDepartmentList(ctx)
	if err != nil {
		s.markSyncFailed(ctx, record, err.Error())
		return record, fmt.Errorf("failed to get departments: %w", err)
	}

	// Sync employees from each department
	syncedCount := 0
	for _, dept := range depts.Department {
		users, err := s.client.GetDepartmentUsers(ctx, dept.ID)
		if err != nil {
			continue
		}

		for _, user := range users.UserList {
			err := s.syncEmployee(ctx, user)
			if err == nil {
				syncedCount++
			}
		}
	}

	// Mark sync complete
	now := time.Now()
	record.Status = "completed"
	record.CompletedAt = &now
	details := fmt.Sprintf(`{"synced": %d}`, syncedCount)
	record.Details = &details
	s.updateSyncRecord(ctx, record)

	return record, nil
}

// SyncFull performs full organization sync
func (s *OrgSyncService) SyncFull(ctx context.Context) (*OrgSyncRecord, error) {
	record := &OrgSyncRecord{
		SyncType:  "full",
		Status:    "running",
		StartedAt: time.Now(),
	}

	err := s.createSyncRecord(ctx, record)
	if err != nil {
		return nil, fmt.Errorf("failed to create sync record: %w", err)
	}

	// Sync departments first
	_, err = s.SyncDepartments(ctx)
	if err != nil {
		s.markSyncFailed(ctx, record, err.Error())
		return record, err
	}

	// Then sync employees
	empRecord, err := s.SyncEmployees(ctx)
	if err != nil {
		s.markSyncFailed(ctx, record, err.Error())
		return record, err
	}

	// Mark sync complete
	now := time.Now()
	record.Status = "completed"
	record.CompletedAt = &now
	record.Details = empRecord.Details
	s.updateSyncRecord(ctx, record)

	return record, nil
}

// GetSyncRecord retrieves a sync record
func (s *OrgSyncService) GetSyncRecord(ctx context.Context, id int) (*OrgSyncRecord, error) {
	return s.getSyncRecordByID(ctx, id)
}

// ListSyncRecords lists sync records
func (s *OrgSyncService) ListSyncRecords(ctx context.Context, limit int) ([]*OrgSyncRecord, error) {
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT id, sync_type, status, started_at, completed_at, details, error_msg
		FROM org_sync_records ORDER BY started_at DESC LIMIT $1
	`

	rows, err := s.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]*OrgSyncRecord, 0)
	for rows.Next() {
		record := &OrgSyncRecord{}
		err := rows.Scan(
			&record.ID, &record.SyncType, &record.Status, &record.StartedAt,
			&record.CompletedAt, &record.Details, &record.ErrorMsg,
		)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}

	return records, nil
}

// HandleDepartmentCallback handles department change callback from WeCom
func (s *OrgSyncService) HandleDepartmentCallback(ctx context.Context, deptID int, changeType string) error {
	switch changeType {
	case "create", "update":
		// Fetch department info and sync
		dept, err := s.client.GetDepartment(ctx, deptID)
		if err != nil {
			return err
		}
		return s.syncDepartment(ctx, dept.Department)
	case "delete":
		// Mark department as deleted
		return s.markDepartmentDeleted(ctx, deptID)
	}
	return nil
}

// HandleEmployeeCallback handles employee change callback from WeCom
func (s *OrgSyncService) HandleEmployeeCallback(ctx context.Context, wxUserID string, changeType string) error {
	switch changeType {
	case "create", "update":
		// Fetch user info and sync
		user, err := s.client.GetUser(ctx, wxUserID)
		if err != nil {
			return err
		}
		return s.syncEmployee(ctx, *user)
	case "delete":
		// Mark employee as deleted or unlink WeCom ID
		return s.markEmployeeWxIDDeleted(ctx, wxUserID)
	}
	return nil
}

// Helper methods

func (s *OrgSyncService) syncDepartment(ctx context.Context, dept client.Department) error {
	// Check if department exists by wx_dept_id
	existingID, err := s.getDepartmentByWxID(ctx, dept.ID)
	if err != nil {
		return err
	}

	if existingID > 0 {
		// Update existing department
		return s.updateDepartment(ctx, existingID, dept)
	}

	// Create new department
	return s.createDepartment(ctx, dept)
}

func (s *OrgSyncService) syncEmployee(ctx context.Context, user client.UserResponse) error {
	// Check if employee exists by wx_userid
	existingID, err := s.getEmployeeByWxUserID(ctx, user.UserID)
	if err != nil {
		return err
	}

	if existingID > 0 {
		// Update existing employee's WeCom info
		err := s.updateEmployeeWxInfo(ctx, existingID, user)
		if err != nil {
			return err
		}
		// Sync department relationships
		return s.SyncEmployeeDepartments(ctx, existingID, user.Department, user.IsLeaderIn)
	}

	// Try to find employee by email
	if user.Email != "" {
		existingID, _ = s.getEmployeeByEmail(ctx, user.Email)
		if existingID > 0 {
			err := s.updateEmployeeWxInfo(ctx, existingID, user)
			if err != nil {
				return err
			}
			// Sync department relationships
			return s.SyncEmployeeDepartments(ctx, existingID, user.Department, user.IsLeaderIn)
		}
	}

	// Create new employee from WeCom
	err = s.createEmployeeFromWx(ctx, user)
	if err != nil {
		return err
	}

	// Get the newly created employee ID
	newID, _ := s.getEmployeeByWxUserID(ctx, user.UserID)
	if newID > 0 {
		// Sync department relationships
		return s.SyncEmployeeDepartments(ctx, newID, user.Department, user.IsLeaderIn)
	}

	return nil
}

func (s *OrgSyncService) getDepartmentByWxID(ctx context.Context, wxDeptID int) (int, error) {
	query := `SELECT id FROM departments WHERE wx_dept_id = $1 AND deleted_at IS NULL`
	var id int
	err := s.pool.QueryRow(ctx, query, wxDeptID).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

func (s *OrgSyncService) getEmployeeByWxUserID(ctx context.Context, wxUserID string) (int, error) {
	query := `SELECT id FROM employees WHERE wx_userid = $1 AND deleted_at IS NULL`
	var id int
	err := s.pool.QueryRow(ctx, query, wxUserID).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

func (s *OrgSyncService) getEmployeeByEmail(ctx context.Context, email string) (int, error) {
	query := `SELECT id FROM employees WHERE email = $1 AND deleted_at IS NULL`
	var id int
	err := s.pool.QueryRow(ctx, query, email).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

func (s *OrgSyncService) createDepartment(ctx context.Context, dept client.Department) error {
	departmentLeader := strings.Join(dept.DepartmentLeader, ",")
	hideDept := dept.HideDept == 1

	query := `
		INSERT INTO departments (
			name, parent_id, wx_dept_id, wx_parent_id, sort_order,
			department_leader, hide_dept, created_at, updated_at
		) VALUES ($1, NULL, $2, $3, $4, $5, $6, $7, $7)
	`
	// Note: parent_id needs to be resolved from wx_parent_id after all departments are synced
	_, err := s.pool.Exec(ctx, query,
		dept.Name, dept.ID, dept.ParentID, dept.Order,
		departmentLeader, hideDept, time.Now(),
	)
	return err
}

func (s *OrgSyncService) updateDepartment(ctx context.Context, id int, dept client.Department) error {
	departmentLeader := strings.Join(dept.DepartmentLeader, ",")
	hideDept := dept.HideDept == 1

	query := `
		UPDATE departments SET
			name = $2, wx_parent_id = $3, sort_order = $4,
			department_leader = $5, hide_dept = $6, updated_at = $7
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		id, dept.Name, dept.ParentID, dept.Order,
		departmentLeader, hideDept, time.Now(),
	)
	return err
}

func (s *OrgSyncService) markDepartmentDeleted(ctx context.Context, wxDeptID int) error {
	query := `UPDATE departments SET deleted_at = $2 WHERE wx_dept_id = $1`
	_, err := s.pool.Exec(ctx, query, wxDeptID, time.Now())
	return err
}

func (s *OrgSyncService) updateEmployeeWxInfo(ctx context.Context, id int, user client.UserResponse) error {
	query := `
		UPDATE employees SET
			wx_userid = $2,
			name = $3,
			english_name = $4,
			alias = $5,
			position = $6,
			external_position = $7,
			phone = $8,
			telephone = $9,
			email = $10,
			avatar = $11,
			thumb_avatar = $12,
			qrcode = $13,
			gender = $14,
			main_department_id = $15,
			hide_mobile = $16,
			wecom_status = $17,
			updated_at = $18
		WHERE id = $1
	`
	gender := convertWeComGender(user.Gender)
	hideMobile := user.HideMobile == 1

	_, err := s.pool.Exec(ctx, query,
		id,
		user.UserID,
		user.Name,
		user.EnglishName,
		user.Alias,
		user.Position,
		user.ExternalPosition,
		user.Mobile,
		user.Telephone,
		user.Email,
		user.Avatar,
		user.ThumbAvatar,
		user.QRCode,
		gender,
		user.MainDepartment,
		hideMobile,
		user.Status,
		time.Now(),
	)
	return err
}

func (s *OrgSyncService) createEmployeeFromWx(ctx context.Context, user client.UserResponse) error {
	// Generate employee_no from WeCom user ID if not available
	employeeNo := user.UserID
	if employeeNo == "" {
		employeeNo = fmt.Sprintf("WX%d", time.Now().Unix())
	}

	gender := convertWeComGender(user.Gender)
	hideMobile := user.HideMobile == 1

	query := `
		INSERT INTO employees (
			name, employee_no, wx_userid, english_name, alias, position, external_position,
			phone, telephone, email, avatar, thumb_avatar, qrcode, gender,
			main_department_id, hide_mobile, wecom_status, status, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, 'active', $18, $18
		)
	`
	_, err := s.pool.Exec(ctx, query,
		user.Name,
		employeeNo,
		user.UserID,
		user.EnglishName,
		user.Alias,
		user.Position,
		user.ExternalPosition,
		user.Mobile,
		user.Telephone,
		user.Email,
		user.Avatar,
		user.ThumbAvatar,
		user.QRCode,
		gender,
		user.MainDepartment,
		hideMobile,
		user.Status,
		time.Now(),
	)
	return err
}

func (s *OrgSyncService) markEmployeeWxIDDeleted(ctx context.Context, wxUserID string) error {
	// Clear wx_userid instead of deleting employee
	query := `UPDATE employees SET wx_userid = NULL, updated_at = $2 WHERE wx_userid = $1`
	_, err := s.pool.Exec(ctx, query, wxUserID, time.Now())
	return err
}

// Database operations

func (s *OrgSyncService) createSyncRecord(ctx context.Context, record *OrgSyncRecord) error {
	query := `
		INSERT INTO org_sync_records (sync_type, status, started_at)
		VALUES ($1, $2, $3)
		RETURNING id, started_at
	`
	return s.pool.QueryRow(ctx, query,
		record.SyncType, record.Status, record.StartedAt,
	).Scan(&record.ID, &record.StartedAt)
}

func (s *OrgSyncService) getSyncRecordByID(ctx context.Context, id int) (*OrgSyncRecord, error) {
	query := `
		SELECT id, sync_type, status, started_at, completed_at, details, error_msg
		FROM org_sync_records WHERE id = $1
	`

	record := &OrgSyncRecord{}
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&record.ID, &record.SyncType, &record.Status, &record.StartedAt,
		&record.CompletedAt, &record.Details, &record.ErrorMsg,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return record, nil
}

func (s *OrgSyncService) updateSyncRecord(ctx context.Context, record *OrgSyncRecord) error {
	query := `
		UPDATE org_sync_records SET status = $2, completed_at = $3, details = $4, error_msg = $5
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		record.ID, record.Status, record.CompletedAt, record.Details, record.ErrorMsg,
	)
	return err
}

func (s *OrgSyncService) markSyncFailed(ctx context.Context, record *OrgSyncRecord, errMsg string) {
	now := time.Now()
	record.Status = "failed"
	record.CompletedAt = &now
	record.ErrorMsg = &errMsg
	s.updateSyncRecord(ctx, record)
}

// ResolveParentIDs resolves parent_id from wx_parent_id after sync
func (s *OrgSyncService) ResolveParentIDs(ctx context.Context) error {
	query := `
		UPDATE departments d1 SET parent_id = (
			SELECT id FROM departments d2 WHERE d2.wx_dept_id = d1.wx_parent_id AND d2.deleted_at IS NULL LIMIT 1
		)
		WHERE d1.wx_parent_id > 0 AND d1.parent_id IS NULL
	`
	_, err := s.pool.Exec(ctx, query)
	return err
}

// SyncEmployeeDepartments syncs employee department relationships from WeCom
func (s *OrgSyncService) SyncEmployeeDepartments(ctx context.Context, employeeID int, departments []int, isLeaderIn []int) error {
	// First, remove existing department relationships
	_, err := s.pool.Exec(ctx, `DELETE FROM employee_departments WHERE employee_id = $1`, employeeID)
	if err != nil {
		return err
	}

	// Add new department relationships
	for _, deptWxID := range departments {
		// Find local department ID from WeCom department ID
		var localDeptID int
		err := s.pool.QueryRow(ctx, `SELECT id FROM departments WHERE wx_dept_id = $1 AND deleted_at IS NULL`, deptWxID).Scan(&localDeptID)
		if err != nil {
			continue // Skip if department not found
		}

		isLeader := false
		for _, leaderDeptID := range isLeaderIn {
			if leaderDeptID == deptWxID {
				isLeader = true
				break
			}
		}

		// Insert relationship
		_, err = s.pool.Exec(ctx, `
			INSERT INTO employee_departments (employee_id, department_id, is_leader, is_primary, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, employeeID, localDeptID, isLeader, false, time.Now())
		if err != nil {
			continue
		}
	}

	return nil
}

// convertWeComGender converts WeCom gender code to internal value
func convertWeComGender(gender string) string {
	switch gender {
	case "1":
		return "male"
	case "2":
		return "female"
	default:
		return ""
	}
}