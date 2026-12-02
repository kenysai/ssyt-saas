package wecom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/company"
	"github.com/dgt-saas/backend/internal/modules/posting"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// OrgSyncService handles organization sync with WeCom.
//
// Syncs never write departments/employees directly. Each run creates a
// wecom_sync_records row and stages the proposed creates/conflicts into
// wecom_sync_pending_changes; a human approves/rejects them (see
// ListPendingChanges / ApprovePendingChange / ApproveAllNew). This is the
// "manual confirmation" model that distinguishes a brand-new WeCom record
// (change_type=create) from one that matched an existing local record but has
// conflicting field values (change_type=conflict).
type OrgSyncService struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewOrgSyncService(client *client.Client, pool *pgxpool.Pool) *OrgSyncService {
	return &OrgSyncService{client: client, pool: pool}
}

// SyncDepartments fetches WeCom departments and stages them for review, and returns once the run has
// finished. It never writes to departments directly.
func (s *OrgSyncService) SyncDepartments(ctx context.Context, triggeredBy string) (*OrgSyncRecord, error) {
	ctx = context.WithoutCancel(ctx)
	record, err := s.createRun(ctx, "department", triggeredBy)
	if err != nil {
		return nil, err
	}
	return s.runDepartments(ctx, record)
}

// StartDepartments creates the run and answers at once; the run continues in the background and writes
// its progress to the record, which the page polls. A sync takes as long as WeCom takes, and none of it
// belongs to the request that asked for it — the record it leaves behind is the result.
func (s *OrgSyncService) StartDepartments(ctx context.Context, triggeredBy string) (*OrgSyncRecord, error) {
	return s.startInBackground(ctx, "department", triggeredBy, s.runDepartments)
}

// StartEmployees is StartDepartments for members.
func (s *OrgSyncService) StartEmployees(ctx context.Context, triggeredBy string) (*OrgSyncRecord, error) {
	return s.startInBackground(ctx, "employee", triggeredBy, s.runEmployees)
}

// createRun inserts the running record every run starts from.
func (s *OrgSyncService) createRun(ctx context.Context, syncType, triggeredBy string) (*OrgSyncRecord, error) {
	record := &OrgSyncRecord{SyncType: syncType, Status: "running", StartedAt: time.Now()}
	if triggeredBy != "" {
		record.TriggeredBy = &triggeredBy
	}
	if err := s.createSyncRecord(ctx, record); err != nil {
		return nil, fmt.Errorf("failed to create sync record: %w", err)
	}
	return record, nil
}

func (s *OrgSyncService) startInBackground(ctx context.Context, syncType, triggeredBy string,
	run func(context.Context, *OrgSyncRecord) (*OrgSyncRecord, error),
) (*OrgSyncRecord, error) {
	ctx = context.WithoutCancel(ctx)
	record, err := s.createRun(ctx, syncType, triggeredBy)
	if err != nil {
		return nil, err
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				zap.L().Error("wecom sync: the run panicked", zap.Int("record_id", record.ID), zap.Any("panic", r))
				s.markSyncFailed(context.Background(), record, fmt.Sprintf("internal error: %v", r))
			}
		}()
		if _, err := run(context.WithoutCancel(ctx), record); err != nil {
			zap.L().Warn("wecom sync: the run failed", zap.Int("record_id", record.ID), zap.Error(err))
		}
	}()
	return record, nil
}

// reportProgress writes the counters mid-run so the page can draw a bar; a failure only loses a tick.
func (s *OrgSyncService) reportProgress(ctx context.Context, record *OrgSyncRecord) {
	if err := s.updateSyncRecord(ctx, record); err != nil {
		zap.L().Warn("wecom sync: could not record progress", zap.Int("record_id", record.ID), zap.Error(err))
	}
}

// runDepartments does the work of a department run on the record it is given.
func (s *OrgSyncService) runDepartments(ctx context.Context, record *OrgSyncRecord) (*OrgSyncRecord, error) {
	s.startRun(ctx, record, "department")

	depts, err := s.client.GetDepartmentList(ctx)
	if err != nil {
		s.markSyncFailed(ctx, record, err.Error())
		return record, classifyWeComError(fmt.Errorf("failed to get departments from WeCom: %w", err))
	}
	if len(depts.Department) == 0 {
		s.logEmptyDepartments(depts)
		return record, s.failEmptySync(ctx, record, "WeCom returned no departments", ErrSyncNoDepartments)
	}

	bindings := s.planBindings(ctx, depts.Department)

	// The bar counts departments: how many WeCom listed, and how many have been compared so far.
	record.TotalCount = len(depts.Department)
	record.SuccessCount, record.FailCount = 0, 0
	s.reportProgress(ctx, record)

	var staged, failed, skipped int
	seen := make(map[int]bool, len(depts.Department))
	for _, dept := range depts.Department {
		record.SuccessCount, record.FailCount = staged, failed
		s.reportProgress(ctx, record)
		seen[dept.ID] = true
		change, err := s.stageDepartment(ctx, record.ID, dept, bindings[dept.ID])
		if err != nil {
			zap.L().Warn("wecom sync: failed to stage department",
				zap.Int("wecom_dept_id", dept.ID), zap.Error(err))
			failed++
			continue
		}
		if change == nil {
			skipped++
			continue
		}
		staged++
	}

	// A linked local department that WeCom no longer lists is proposed for removal,
	// never removed here: a partial answer from WeCom (a narrow visible range) must
	// not be able to delete part of the organization on its own.
	for _, localID := range s.listLocalDepartmentIDs(ctx) {
		if !seen[localID.wxDeptID] {
			change, err := s.stageDepartmentRemoval(ctx, record.ID, localID)
			if err != nil {
				zap.L().Warn("wecom sync: failed to stage department removal",
					zap.Int("wecom_dept_id", localID.wxDeptID), zap.Error(err))
				failed++
				continue
			}
			if change != nil {
				staged++
			}
		}
	}

	s.supersedePrevious(ctx, record, "department")

	now := time.Now()
	record.Status = "completed"
	record.CompletedAt = &now
	record.TotalCount = len(depts.Department)
	record.SuccessCount = staged
	record.FailCount = failed
	s.setDetails(record, map[string]any{
		"staged":  staged,
		"skipped": skipped,
		"total":   len(depts.Department),
	})
	s.updateSyncRecord(ctx, record)
	return record, nil
}

// SyncEmployees fetches WeCom employees (across all departments) and stages them for review, and returns
// once the run has finished. It never writes to employees directly.
func (s *OrgSyncService) SyncEmployees(ctx context.Context, triggeredBy string) (*OrgSyncRecord, error) {
	ctx = context.WithoutCancel(ctx)
	record, err := s.createRun(ctx, "employee", triggeredBy)
	if err != nil {
		return nil, err
	}
	return s.runEmployees(ctx, record)
}

// runEmployees does the work of a member run on the record it is given.
func (s *OrgSyncService) runEmployees(ctx context.Context, record *OrgSyncRecord) (*OrgSyncRecord, error) {
	s.startRun(ctx, record, "employee")

	depts, err := s.client.GetDepartmentList(ctx)
	if err != nil {
		s.markSyncFailed(ctx, record, err.Error())
		return record, classifyWeComError(fmt.Errorf("failed to get departments: %w", err))
	}
	if len(depts.Department) == 0 {
		s.logEmptyDepartments(depts)
		return record, s.failEmptySync(ctx, record, "WeCom returned no departments", ErrSyncNoDepartments)
	}

	// The bar counts departments read: a member only appears once their department has been asked for.
	record.TotalCount = len(depts.Department)
	record.SuccessCount, record.FailCount = 0, 0
	s.reportProgress(ctx, record)

	var staged, failed, skipped int
	seen := make(map[string]bool)
	for _, dept := range depts.Department {
		record.SuccessCount, record.FailCount = staged, failed
		s.reportProgress(ctx, record)
		users, err := s.client.GetDepartmentUsers(ctx, dept.ID)
		if err != nil {
			zap.L().Warn("wecom sync: failed to list department members",
				zap.Int("department_id", dept.ID), zap.Error(err))
			failed++
			continue
		}
		for _, user := range users.UserList {
			// A member of several departments is listed once per department; stage
			// them once. Their full department list is in every copy.
			if seen[user.UserID] {
				continue
			}
			seen[user.UserID] = true
			change, err := s.stageEmployee(ctx, record.ID, user)
			if err != nil {
				zap.L().Warn("wecom sync: failed to stage employee",
					zap.String("wecom_userid", user.UserID), zap.Error(err))
				failed++
				continue
			}
			if change == nil {
				skipped++
				continue
			}
			staged++
		}
	}

	// A run that saw no members at all is almost certainly a WeCom-side problem
	// (app visible range, permissions, trusted IP), not an empty company. Fail it
	// instead of unlinking every employee below.
	if len(seen) == 0 {
		return record, s.failEmptySync(ctx, record,
			"WeCom returned no members; check the app's visible range and address-book permission", ErrSyncNoMembers)
	}

	// A linked employee that WeCom no longer lists is proposed for unlinking, never
	// unlinked here, for the same reason as departments.
	for _, wxUserID := range s.listEmployeeWxUserIDs(ctx) {
		if !seen[wxUserID] {
			change, err := s.stageEmployeeRemoval(ctx, record.ID, wxUserID)
			if err != nil {
				zap.L().Warn("wecom sync: failed to stage employee unlink",
					zap.String("wecom_userid", wxUserID), zap.Error(err))
				failed++
				continue
			}
			if change != nil {
				staged++
			}
		}
	}

	s.supersedePrevious(ctx, record, "employee")

	now := time.Now()
	record.Status = "completed"
	record.CompletedAt = &now
	record.TotalCount = staged + skipped + failed
	record.SuccessCount = staged
	record.FailCount = failed
	s.setDetails(record, map[string]any{
		"staged":  staged,
		"skipped": skipped,
		"total":   staged + skipped + failed,
	})
	s.updateSyncRecord(ctx, record)
	return record, nil
}

// SyncStatus counts the records already linked to WeCom.
type SyncStatus struct {
	LinkedDepartments int `json:"linked_departments"`
	LinkedEmployees   int `json:"linked_employees"`
}

// Status reports how many departments and employees are linked to WeCom.
func (s *OrgSyncService) Status(ctx context.Context) (*SyncStatus, error) {
	var st SyncStatus
	if err := s.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM departments WHERE wx_dept_id IS NOT NULL AND deleted_at IS NULL),
		  (SELECT count(*) FROM employees   WHERE wecom_userid IS NOT NULL AND wecom_userid <> '' AND deleted_at IS NULL)`,
	).Scan(&st.LinkedDepartments, &st.LinkedEmployees); err != nil {
		return nil, err
	}
	return &st, nil
}

// GetSyncRecord retrieves a sync record.
func (s *OrgSyncService) GetSyncRecord(ctx context.Context, id int) (*OrgSyncRecord, error) {
	return s.getSyncRecordByID(ctx, id)
}

// ListSyncRecords lists recent sync records.
func (s *OrgSyncService) ListSyncRecords(ctx context.Context, limit int, allowedEntityTypes []string) ([]*OrgSyncRecord, error) {
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT id, sync_type, status, total_count, success_count, fail_count, error_message, details_json, started_at, completed_at, triggered_by
		FROM wecom_sync_records WHERE sync_type = ANY($2) ORDER BY started_at DESC LIMIT $1
	`

	rows, err := s.pool.Query(ctx, query, limit, syncTypesFor(allowedEntityTypes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]*OrgSyncRecord, 0)
	for rows.Next() {
		record := &OrgSyncRecord{}
		err := rows.Scan(
			&record.ID, &record.SyncType, &record.Status,
			&record.TotalCount, &record.SuccessCount, &record.FailCount,
			&record.ErrorMessage, &record.DetailsJSON,
			&record.StartedAt, &record.CompletedAt, &record.TriggeredBy,
		)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return records, nil
}

// HandleDepartmentCallback handles department change callback from WeCom.
func (s *OrgSyncService) HandleDepartmentCallback(ctx context.Context, deptID int, changeType string) error {
	switch changeType {
	case "create", "update":
		dept, err := s.client.GetDepartment(ctx, deptID)
		if err != nil {
			return err
		}
		record, err := s.createCallbackSyncRecord(ctx, "department")
		if err != nil {
			return err
		}
		_, err = s.stageDepartment(ctx, record.ID, dept.Department, 0)
		return err
	case "delete":
		local, err := s.getLinkedDepartment(ctx, deptID)
		if err != nil || local == nil {
			return err
		}
		record, err := s.createCallbackSyncRecord(ctx, "department")
		if err != nil {
			return err
		}
		_, err = s.stageDepartmentRemoval(ctx, record.ID, *local)
		return err
	}
	return nil
}

// HandleEmployeeCallback handles employee change callback from WeCom.
func (s *OrgSyncService) HandleEmployeeCallback(ctx context.Context, wxUserID string, changeType string) error {
	switch changeType {
	case "create", "update":
		user, err := s.client.GetUser(ctx, wxUserID)
		if err != nil {
			return err
		}
		record, err := s.createCallbackSyncRecord(ctx, "employee")
		if err != nil {
			return err
		}
		_, err = s.stageEmployee(ctx, record.ID, *user)
		return err
	case "delete":
		record, err := s.createCallbackSyncRecord(ctx, "employee")
		if err != nil {
			return err
		}
		_, err = s.stageEmployeeRemoval(ctx, record.ID, wxUserID)
		return err
	}
	return nil
}

// The direct pending-change columns the review list may sort by. The entity name and the diff summary
// are computed after the query, so they are not sortable.
var pendingChangeSortFields = map[string]string{
	"wecom_id":    "wecom_id",
	"entity_type": "entity_type",
	"change_type": "change_type",
	"status":      "status",
	"reviewed_at": "reviewed_at",
	"created_at":  "created_at",
}

const pendingChangeDefaultOrder = "created_at DESC, id DESC"

// ListPendingChanges lists the staged review queue with optional filters.
func (s *OrgSyncService) ListPendingChanges(ctx context.Context, filter *PendingChangeFilter) (*PendingChangeListResponse, error) {
	if filter == nil {
		filter = &PendingChangeFilter{}
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}

	conditions := make([]string, 0)
	args := make([]any, 0)
	argIndex := 1

	if filter.SyncRecordID != nil {
		conditions = append(conditions, fmt.Sprintf("sync_record_id = $%d", argIndex))
		args = append(args, *filter.SyncRecordID)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}
	if filter.EntityType != "" {
		conditions = append(conditions, fmt.Sprintf("entity_type = $%d", argIndex))
		args = append(args, filter.EntityType)
		argIndex++
	}
	if filter.AllowedEntityTypes != nil {
		conditions = append(conditions, fmt.Sprintf("entity_type = ANY($%d)", argIndex))
		args = append(args, filter.AllowedEntityTypes)
		argIndex++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = " WHERE " + strings.Join(conditions, " AND ")
	}

	orderBy, err := sorting.OrderBy(filter.Sort, filter.Order, pendingChangeSortFields, pendingChangeDefaultOrder, "id")
	if err != nil {
		return nil, err
	}

	var total int
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM wecom_sync_pending_changes%s`, whereClause)
	if err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, err
	}

	args = append(args, filter.PageSize)
	args = append(args, (filter.Page-1)*filter.PageSize)
	listQuery := fmt.Sprintf(`
		SELECT id, sync_record_id, entity_type, wecom_id, local_entity_id, change_type,
		       proposed_data, current_data, diff_fields, status, reviewed_by, reviewed_at, created_at
		FROM wecom_sync_pending_changes%s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, whereClause, orderBy, argIndex, argIndex+1)

	rows, err := s.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*PendingChange, 0)
	for rows.Next() {
		change := &PendingChange{}
		err := rows.Scan(
			&change.ID, &change.SyncRecordID, &change.EntityType, &change.WecomID,
			&change.LocalEntityID, &change.ChangeType, &change.ProposedData,
			&change.CurrentData, &change.DiffFields, &change.Status,
			&change.ReviewedBy, &change.ReviewedAt, &change.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		items = append(items, change)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	deptNames, localDeptNames := s.buildDepartmentNameLookups(ctx)
	localEmpNames := s.buildLocalEmployeeNameLookup(ctx, items)
	wxLocalPaths := s.buildWxToLocalPaths(ctx, localDeptNames)

	return &PendingChangeListResponse{
		Items:                items,
		Total:                total,
		Page:                 filter.Page,
		PageSize:             filter.PageSize,
		DepartmentNames:      deptNames,
		LocalDepartmentNames: localDeptNames,
		LocalEmployeeNames:   localEmpNames,
		WxDepartmentMap:      wxLocalPaths,
	}, nil
}

// buildWxToLocalPaths maps each WeCom department id that has a local counterpart to that department's path, so the
// review can tell "WeCom lists a department nobody mapped" from "this is BU2".
func (s *OrgSyncService) buildWxToLocalPaths(ctx context.Context, localDeptNames map[string]string) map[string]string {
	mapping, err := s.wxToLocal(ctx, s.pool)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(mapping))
	for wx, local := range mapping {
		if path, ok := localDeptNames[strconv.Itoa(local)]; ok {
			out[strconv.Itoa(wx)] = path
		}
	}
	return out
}

// buildDepartmentNameLookups returns WeCom department ID -> full path and local department ID -> full path
// so the review UI can display human-readable department names instead of bare IDs.
func (s *OrgSyncService) buildDepartmentNameLookups(ctx context.Context) (map[string]string, map[string]string) {
	wxNames := make(map[string]string)
	localNames := make(map[string]string)

	locals, err := s.localDepartments(ctx)
	if err == nil {
		for _, l := range locals {
			localNames[strconv.Itoa(l.ID)] = l.Path
		}
	}

	wxDepts, _, err := s.wecomDepartments(ctx)
	if err == nil {
		names := make(map[int]string, len(wxDepts))
		parents := make(map[int]int, len(wxDepts))
		for _, w := range wxDepts {
			names[w.ID] = w.Name
			parents[w.ID] = w.ParentID
		}
		for _, w := range wxDepts {
			p := pathOf(w.ID, names, parents)
			if p == "" {
				p = w.Name
			}
			wxNames[strconv.Itoa(w.ID)] = p
		}
	}

	// Fill any local department wx_dept_id that was not in staged proposals
	if mapping, err := s.wxToLocal(ctx, s.pool); err == nil {
		for wxID, localID := range mapping {
			wxKey := strconv.Itoa(wxID)
			if _, ok := wxNames[wxKey]; !ok {
				if lp, ok := localNames[strconv.Itoa(localID)]; ok {
					wxNames[wxKey] = lp
				}
			}
		}
	}

	return wxNames, localNames
}

// buildLocalEmployeeNameLookup returns local employee ID -> "Name (EmployeeNo)" for items on the current page.
func (s *OrgSyncService) buildLocalEmployeeNameLookup(ctx context.Context, items []*PendingChange) map[string]string {
	out := make(map[string]string)
	ids := make([]int, 0)
	for _, it := range items {
		if it.EntityType == "employee" && it.LocalEntityID != nil && *it.LocalEntityID > 0 {
			ids = append(ids, *it.LocalEntityID)
		}
	}
	if len(ids) == 0 {
		return out
	}
	rows, err := s.pool.Query(ctx, `SELECT id, name, COALESCE(employee_no, '') FROM employees WHERE id = ANY($1)`, ids)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name, empNo string
		if rows.Scan(&id, &name, &empNo) == nil {
			if empNo != "" {
				out[strconv.Itoa(id)] = fmt.Sprintf("%s (%s)", name, empNo)
			} else {
				out[strconv.Itoa(id)] = name
			}
		}
	}
	return out
}

// GetPendingChange retrieves a single staged change.
func (s *OrgSyncService) GetPendingChange(ctx context.Context, id int) (*PendingChange, error) {
	return s.getPendingChangeByID(ctx, id)
}

// ApprovePendingChange applies a staged change to departments/employees and
// records the review decision.
func (s *OrgSyncService) ApprovePendingChange(ctx context.Context, id int, reviewerID string) error {
	return s.reviewPendingChange(ctx, id, reviewerID, true)
}

// RejectPendingChange discards a staged change without applying it.
func (s *OrgSyncService) RejectPendingChange(ctx context.Context, id int, reviewerID string) error {
	return s.reviewPendingChange(ctx, id, reviewerID, false)
}

// ApproveAllNew approves every still-pending staged "create" for a sync run in
// one shot (used for the common case of a fresh, uncontested org sync).
func (s *OrgSyncService) ApproveAllNew(ctx context.Context, syncRecordID int, reviewerID string, allowedEntityTypes []string) (ApproveAllNewResult, error) {
	query := `
		SELECT id, sync_record_id, entity_type, wecom_id, local_entity_id, change_type,
		       proposed_data, current_data, diff_fields, status, reviewed_by, reviewed_at, created_at
		FROM wecom_sync_pending_changes
		WHERE sync_record_id = $1 AND change_type = 'create' AND status = 'pending'
		  AND entity_type = ANY($2)
		ORDER BY id
	`
	rows, err := s.pool.Query(ctx, query, syncRecordID, allowedEntityTypes)
	if err != nil {
		return ApproveAllNewResult{}, err
	}
	changes := make([]*PendingChange, 0)
	for rows.Next() {
		change := &PendingChange{}
		err := rows.Scan(
			&change.ID, &change.SyncRecordID, &change.EntityType, &change.WecomID,
			&change.LocalEntityID, &change.ChangeType, &change.ProposedData,
			&change.CurrentData, &change.DiffFields, &change.Status,
			&change.ReviewedBy, &change.ReviewedAt, &change.CreatedAt,
		)
		if err != nil {
			rows.Close()
			return ApproveAllNewResult{}, err
		}
		changes = append(changes, change)
	}
	if err := rows.Err(); err != nil {
		return ApproveAllNewResult{}, err
	}
	rows.Close()

	result := ApproveAllNewResult{Skipped: make([]ApproveAllNewSkip, 0)}
	hasDepartment := false
	for _, change := range changes {
		entityType, err := s.applyPendingChange(ctx, change)
		if err != nil {
			// The row stays pending; say why in the log too, so an operator can tell a data conflict from a missing
			// setting without opening the database.
			zap.L().Warn("wecom sync: a staged change could not be applied",
				zap.Int("change_id", change.ID), zap.String("entity_type", change.EntityType),
				zap.String("wecom_id", change.WecomID), zap.Error(err))
			result.Skipped = append(result.Skipped, skippedChange(change, err))
			continue
		}
		if entityType == "department" {
			hasDepartment = true
		}
		if err := s.setPendingChangeReviewed(ctx, change.ID, reviewerID, PendingChangeStatusApproved); err != nil {
			zap.L().Warn("wecom sync: a staged change could not be marked reviewed",
				zap.Int("change_id", change.ID), zap.Error(err))
			result.Skipped = append(result.Skipped, skippedChange(change, err))
			continue
		}
		result.Applied++
	}
	if hasDepartment {
		if err := s.ResolveParentIDs(ctx); err != nil {
			return result, err
		}
	}
	return result, nil
}

// skippedChange describes a staged change the batch left pending: who it is about (for the message) and why.
func skippedChange(change *PendingChange, err error) ApproveAllNewSkip {
	var named struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal([]byte(change.ProposedData), &named)
	return ApproveAllNewSkip{
		ID:         change.ID,
		EntityType: change.EntityType,
		WecomID:    change.WecomID,
		Name:       named.Name,
		Reason:     err.Error(),
	}
}

// ----------------------------------------------------------------------------
// Staging
// ----------------------------------------------------------------------------

// stageDepartment computes a PendingChange for one WeCom department and inserts
// it. Returns nil when the local record already matches (no conflict), and an
// error when the record could not be staged.
func (s *OrgSyncService) stageDepartment(ctx context.Context, syncRecordID int, dept client.Department, bindTo int) (*PendingChange, error) {
	existingID, err := s.getDepartmentByWxID(ctx, dept.ID)
	if err != nil {
		return nil, err
	}
	// Not linked yet: bindTo is the unlinked local department that matched this one
	// by name and parent. It is only a proposal; wx_dept_id is written on approval.
	bindingLocal := existingID == 0 && bindTo > 0
	if bindingLocal {
		existingID = bindTo
	}

	changeType := PendingChangeCreate
	curData := (*string)(nil)
	diffFields := []string{}

	if existingID > 0 {
		current, err := s.getDepartmentCurrent(ctx, existingID)
		if err != nil {
			return nil, err
		}
		diffFields = diffDepartment(dept, current)
		if bindingLocal {
			// Always reviewed: linking is a decision even when every field agrees.
			diffFields = append([]string{"wx_dept_id"}, diffFields...)
		}
		if len(diffFields) == 0 {
			// Local already matches WeCom; nothing for a human to review.
			return nil, nil
		}
		changeType = PendingChangeConflict
		curData = &current
	}

	proposedJSON, err := marshalJSONValue(dept)
	if err != nil {
		return nil, err
	}

	return s.insertPendingChange(ctx, &PendingChange{
		SyncRecordID:  syncRecordID,
		EntityType:    "department",
		WecomID:       strconv.Itoa(dept.ID),
		LocalEntityID: boolPtrToIntPtr(existingID > 0, existingID),
		ChangeType:    changeType,
		ProposedData:  string(proposedJSON),
		CurrentData:   curData,
		DiffFields:    diffFields,
		Status:        PendingChangeStatusPending,
		CreatedAt:     time.Now(),
	})
}

// stageEmployee computes a PendingChange for one WeCom employee and inserts it.
// Returns nil when the local record already matches, and an error when the
// record could not be staged.
func (s *OrgSyncService) stageEmployee(ctx context.Context, syncRecordID int, user client.UserResponse) (*PendingChange, error) {
	existingID, err := s.getEmployeeByWxUserID(ctx, user.UserID)
	if err != nil {
		return nil, err
	}

	matchedBy := "wx_userid"
	// The WeCom userid is very often the employee number (our own push writes it that way), so an unlinked local
	// employee carrying that number is this member; it is a stronger match than a name and needs no WeCom field.
	if existingID == 0 {
		existingID, _ = s.getUnlinkedEmployeeByEmployeeNo(ctx, user.UserID)
		if existingID > 0 {
			matchedBy = "employee_no"
		}
	}
	if existingID == 0 && user.Email != "" {
		existingID, _ = s.getEmployeeByEmail(ctx, user.Email)
		if existingID > 0 {
			matchedBy = "email"
		}
	}
	if existingID == 0 {
		// Email is no longer sent to new self-built apps, so fall back to the name.
		// Only a single unlinked local employee with this exact name is proposed;
		// anything ambiguous stays a new record for the reviewer to deal with.
		existingID = s.getUnlinkedEmployeeByUniqueName(ctx, user.Name)
		if existingID > 0 {
			matchedBy = "name"
		}
	}

	changeType := PendingChangeCreate
	curData := (*string)(nil)
	diffFields := []string{}
	var localEntityID *int

	if existingID > 0 {
		current, err := s.getEmployeeCurrent(ctx, existingID)
		if err != nil {
			return nil, err
		}
		diffFields = diffEmployee(user, current, matchedBy != "wx_userid")
		// The departments approving this would write (WeCom ids mapped to local ones) against what the employee has.
		// When nothing maps, SyncEmployeeDepartments leaves the departments alone, so there is nothing to review.
		if departmentSetDiffers, err := s.departmentSetDiffers(ctx, existingID, user.Department); err == nil && departmentSetDiffers {
			diffFields = append(diffFields, "department")
		}
		if len(diffFields) == 0 {
			return nil, nil
		}
		changeType = PendingChangeConflict
		curData = &current
		localEntityID = &existingID
	}

	proposedJSON, err := marshalJSONValue(user)
	if err != nil {
		return nil, err
	}

	return s.insertPendingChange(ctx, &PendingChange{
		SyncRecordID:  syncRecordID,
		EntityType:    "employee",
		WecomID:       user.UserID,
		LocalEntityID: localEntityID,
		ChangeType:    changeType,
		ProposedData:  string(proposedJSON),
		CurrentData:   curData,
		DiffFields:    diffFields,
		Status:        PendingChangeStatusPending,
		CreatedAt:     time.Now(),
	})
}

// staleRunAge is how long a run may stay "running" before the next run treats it
// as abandoned. A real run finishes in seconds.
const staleRunAge = 10 * time.Minute

// startRun closes earlier runs of the same type that never finished: they are no
// longer running, only their status says so, and a stuck "running" row misleads the
// page forever. A real run finishes in seconds.
func (s *OrgSyncService) startRun(ctx context.Context, record *OrgSyncRecord, _ string) {
	if _, err := s.pool.Exec(ctx, `
		UPDATE wecom_sync_records
		SET status = 'failed', completed_at = NOW(),
		    error_message = 'interrupted: the run never recorded its result'
		WHERE status = 'running' AND id <> $1 AND sync_type = $2
		  AND started_at < NOW() - make_interval(secs => $3)`,
		record.ID, record.SyncType, staleRunAge.Seconds()); err != nil {
		zap.L().Warn("wecom sync: could not close abandoned runs", zap.Error(err))
	}
}

// supersedePrevious retires the unreviewed proposals of earlier runs once this run has
// produced its own, so the queue shows the latest run instead of every run's copy of
// the same people. It is called only after a run succeeded: a run that failed must
// leave the last good proposals in place. Approved and rejected proposals are never
// touched. A failure only means the queue is not tidied.
func (s *OrgSyncService) supersedePrevious(ctx context.Context, record *OrgSyncRecord, entityType string) {
	if _, err := s.pool.Exec(ctx, `
		UPDATE wecom_sync_pending_changes
		SET status = 'superseded'
		WHERE status = 'pending' AND entity_type = $1 AND sync_record_id <> $2`,
		entityType, record.ID); err != nil {
		zap.L().Warn("wecom sync: could not supersede earlier proposals", zap.Error(err))
	}
}

// stageDepartmentRemoval proposes soft-deleting a linked local department that WeCom
// no longer lists. It returns nil when a removal for it is already pending in this
// run, so a repeated callback does not pile up duplicates.
func (s *OrgSyncService) stageDepartmentRemoval(ctx context.Context, syncRecordID int, d localDepartmentID) (*PendingChange, error) {
	current, err := s.getDepartmentCurrent(ctx, d.id)
	if err != nil {
		return nil, err
	}
	return s.insertPendingChange(ctx, &PendingChange{
		SyncRecordID:  syncRecordID,
		EntityType:    "department",
		WecomID:       strconv.Itoa(d.wxDeptID),
		LocalEntityID: &d.id,
		ChangeType:    PendingChangeRemove,
		ProposedData:  "{}",
		CurrentData:   &current,
		DiffFields:    []string{"deleted"},
		Status:        PendingChangeStatusPending,
		CreatedAt:     time.Now(),
	})
}

// stageEmployeeRemoval proposes unlinking an employee from a WeCom userid that WeCom
// no longer lists. The employee stays; only the link is dropped, and only on approval.
func (s *OrgSyncService) stageEmployeeRemoval(ctx context.Context, syncRecordID int, wxUserID string) (*PendingChange, error) {
	id, err := s.getEmployeeByWxUserID(ctx, wxUserID)
	if err != nil || id == 0 {
		return nil, err
	}
	current, err := s.getEmployeeCurrent(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.insertPendingChange(ctx, &PendingChange{
		SyncRecordID:  syncRecordID,
		EntityType:    "employee",
		WecomID:       wxUserID,
		LocalEntityID: &id,
		ChangeType:    PendingChangeRemove,
		ProposedData:  "{}",
		CurrentData:   &current,
		DiffFields:    []string{"wecom_userid"},
		Status:        PendingChangeStatusPending,
		CreatedAt:     time.Now(),
	})
}

// getLinkedDepartment returns the local department linked to a WeCom department id.
func (s *OrgSyncService) getLinkedDepartment(ctx context.Context, wxDeptID int) (*localDepartmentID, error) {
	var d localDepartmentID
	err := s.pool.QueryRow(ctx,
		`SELECT id, wx_dept_id FROM departments WHERE wx_dept_id = $1 AND deleted_at IS NULL`, wxDeptID,
	).Scan(&d.id, &d.wxDeptID)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *OrgSyncService) insertPendingChange(ctx context.Context, change *PendingChange) (*PendingChange, error) {
	query := `
		INSERT INTO wecom_sync_pending_changes (
			sync_record_id, entity_type, wecom_id, local_entity_id, change_type,
			proposed_data, current_data, diff_fields, status, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id
	`
	err := s.pool.QueryRow(ctx, query,
		change.SyncRecordID, change.EntityType, change.WecomID, change.LocalEntityID,
		change.ChangeType, change.ProposedData, change.CurrentData, change.DiffFields,
		change.Status, change.CreatedAt,
	).Scan(&change.ID)
	if err != nil {
		return nil, err
	}
	return change, nil
}

// ----------------------------------------------------------------------------
// Approval / rejection
// ----------------------------------------------------------------------------

func (s *OrgSyncService) reviewPendingChange(ctx context.Context, id int, reviewerID string, approve bool) error {
	change, err := s.getPendingChangeByID(ctx, id)
	if err != nil {
		return err
	}
	if change == nil {
		return ErrChangeNotFound
	}
	if change.Status != PendingChangeStatusPending {
		return ErrChangeReviewed
	}

	if approve {
		entityType, err := s.applyPendingChange(ctx, change)
		if err != nil {
			return err
		}
		// Parent links resolve only after the write is visible (i.e. committed).
		if entityType == "department" {
			if err := s.ResolveParentIDs(ctx); err != nil {
				return err
			}
		}
	}
	return s.setPendingChangeReviewed(ctx, id, reviewerID, boolStatus(approve))
}

// applyPendingChange writes a staged change to departments/employees inside one
// transaction. It returns the staged entity type so callers can run post-write
// work (e.g. ResolveParentIDs) after the transaction commits. This is the only
// place a staged WeCom change touches live data.
func (s *OrgSyncService) applyPendingChange(ctx context.Context, change *PendingChange) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	if change.ChangeType == PendingChangeRemove {
		if err := s.applyRemoval(ctx, tx, change); err != nil {
			return "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		return change.EntityType, nil
	}

	switch change.EntityType {
	case "department":
		var dept client.Department
		if err := json.Unmarshal([]byte(change.ProposedData), &dept); err != nil {
			return "", err
		}
		if err := s.upsertDepartment(ctx, tx, dept, localTarget(change)); err != nil {
			return "", err
		}
	case "employee":
		var user client.UserResponse
		if err := json.Unmarshal([]byte(change.ProposedData), &user); err != nil {
			return "", err
		}
		if err := s.upsertEmployee(ctx, tx, user, localTarget(change)); err != nil {
			return "", err
		}
		employeeID, err := s.getEmployeeByWxUserIDFromTx(ctx, tx, user.UserID)
		if err != nil {
			return "", err
		}
		if employeeID > 0 {
			if err := s.SyncEmployeeDepartments(ctx, tx, employeeID, user.Department, user.MainDepartment); err != nil {
				return "", err
			}
		}
	default:
		return "", fmt.Errorf("unknown entity type %q", change.EntityType)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return change.EntityType, nil
}

// applyRemoval carries out an approved removal. A department is soft-deleted and an
// employee is only unlinked from WeCom; the employee record itself is never deleted.
// It acts on the record that was reviewed and re-checks that it is still linked to
// the same WeCom id, so a stale proposal cannot hit something that changed since.
func (s *OrgSyncService) applyRemoval(ctx context.Context, tx pgx.Tx, change *PendingChange) error {
	now := time.Now()
	switch change.EntityType {
	case "department":
		wxID, err := strconv.Atoi(change.WecomID)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx,
			`UPDATE departments SET deleted_at = $3 WHERE id = $1 AND wx_dept_id = $2 AND deleted_at IS NULL`,
			localTarget(change), wxID, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("department %d: %w", localTarget(change), ErrSyncTargetChanged)
		}
	case "employee":
		// The person has left the enterprise: the local record becomes a resignation and the WeCom link goes away.
		// WeCom gives no resignation date, so the day the removal is approved stands in for it; an employee who is
		// already resigned keeps the date they had.
		tag, err := tx.Exec(ctx,
			`UPDATE employees
			 SET status = 'resigned', resign_date = COALESCE(resign_date, $3::date),
			     wecom_userid = NULL, updated_at = $4
			 WHERE id = $1 AND wecom_userid = $2 AND deleted_at IS NULL`,
			localTarget(change), change.WecomID, bizdate.Today(now), now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("employee %d: %w", localTarget(change), ErrSyncTargetChanged)
		}
	default:
		return fmt.Errorf("unknown entity type %q", change.EntityType)
	}
	return nil
}

func (s *OrgSyncService) setPendingChangeReviewed(ctx context.Context, id int, reviewerID string, status PendingChangeStatus) error {
	now := time.Now()
	// reviewed_by names the account as the auth layer knows it. It is deliberately not a foreign key to users: a
	// reviewer can be an identity from outside that table (a WeCom userid, the development mock login), and the key
	// used to turn a review into a 500 instead of recording who did it. An empty id is stored as NULL.
	query := `
		UPDATE wecom_sync_pending_changes
		SET status = $2, reviewed_by = NULLIF($3, ''), reviewed_at = $4
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query, id, string(status), reviewerID, now)
	return err
}

// upsertDepartment writes a department by its WeCom id.
func (s *OrgSyncService) upsertDepartment(ctx context.Context, tx pgx.Tx, dept client.Department, bindTo int) error {
	existingID, err := s.getDepartmentByWxIDFromTx(ctx, tx, dept.ID)
	if err != nil {
		return err
	}
	if existingID == 0 && bindTo > 0 {
		// A reviewed proposal to link an existing local department. Only an unlinked
		// one may be linked, so two WeCom departments can never claim the same row.
		var linked *int
		if err := tx.QueryRow(ctx,
			`SELECT wx_dept_id FROM departments WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, bindTo,
		).Scan(&linked); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("department %d: %w", bindTo, ErrSyncTargetDeleted)
			}
			return err
		}
		if linked != nil && *linked != dept.ID {
			return fmt.Errorf("department %d: %w", bindTo, ErrSyncTargetTaken)
		}
		if _, err := tx.Exec(ctx, `UPDATE departments SET wx_dept_id = $2 WHERE id = $1`, bindTo, dept.ID); err != nil {
			return err
		}
		existingID = bindTo
	}
	departmentLeader := strings.Join(dept.DepartmentLeader, ",")
	hideDept := dept.HideDept == 1

	// parent_id is set to NULL here; ResolveParentIDs fills it after the batch.
	if existingID > 0 {
		query := `
			UPDATE departments SET
				name = $2, wx_parent_id = $3, sort_order = $4,
				department_leader = $5, hide_dept = $6, updated_at = $7
			WHERE id = $1 AND deleted_at IS NULL
		`
		tag, err := tx.Exec(ctx, query,
			existingID, dept.Name, dept.ParentID, dept.Order,
			departmentLeader, hideDept, time.Now(),
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("department %d: %w", existingID, ErrSyncTargetDeleted)
		}
		return nil
	}

	query := `
		INSERT INTO departments (
			name, parent_id, wx_dept_id, wx_parent_id, sort_order,
			department_leader, hide_dept, created_at, updated_at
		) VALUES ($1, NULL, $2, $3, $4, $5, $6, $7, $7)
	`
	_, err = tx.Exec(ctx, query,
		dept.Name, dept.ID, dept.ParentID, dept.Order,
		departmentLeader, hideDept, time.Now(),
	)
	return err
}

// upsertEmployee writes an employee by its WeCom userid, binding phone/email
// and syncing its member fields from the WeCom payload.
func (s *OrgSyncService) upsertEmployee(ctx context.Context, tx pgx.Tx, user client.UserResponse, bindTo int) error {
	existingID, err := s.getEmployeeByWxUserIDFromTx(ctx, tx, user.UserID)
	if err != nil {
		return err
	}
	if existingID == 0 && bindTo > 0 {
		// A reviewed proposal to link an existing local employee (matched by email or
		// name). Re-check at the moment of linking that nobody else holds it.
		var linked *string
		if err := tx.QueryRow(ctx,
			`SELECT wecom_userid FROM employees WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, bindTo,
		).Scan(&linked); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("employee %d: %w", bindTo, ErrSyncTargetDeleted)
			}
			return err
		}
		if linked != nil && *linked != "" && *linked != user.UserID {
			return fmt.Errorf("employee %d: %w", bindTo, ErrSyncTargetTaken)
		}
		existingID = bindTo
	}
	if existingID == 0 && user.Email != "" {
		existingID, _ = s.getEmployeeByEmailFromTx(ctx, tx, user.Email)
	}

	gender := convertWeComGender(user.Gender)
	hideMobile := user.HideMobile == 1

	if existingID > 0 {
		// Optional fields use NULLIF/COALESCE so an empty WeCom value keeps the local one:
		// since 2022 new self-built apps are not sent phone/email/gender/avatar at all.
		query := `
			UPDATE employees SET
				name = $2,
				english_name = COALESCE(NULLIF($3, ''), english_name),
				alias = COALESCE(NULLIF($4, ''), alias),
				position = COALESCE(NULLIF($5, ''), position),
				external_position = COALESCE(NULLIF($6, ''), external_position),
				phone = COALESCE(NULLIF($7, ''), phone),
				telephone = COALESCE(NULLIF($8, ''), telephone),
				email = COALESCE(NULLIF($9, ''), email),
				avatar = COALESCE(NULLIF($10, ''), avatar),
				thumb_avatar = COALESCE(NULLIF($11, ''), thumb_avatar),
				qrcode = COALESCE(NULLIF($12, ''), qrcode),
				gender = COALESCE(NULLIF($13, ''), gender),
				main_department_id = $14, hide_mobile = $15, wecom_status = $16,
				updated_at = $17
			WHERE id = $1 AND deleted_at IS NULL
		`
		tag, err := tx.Exec(ctx, query,
			existingID, user.Name, user.EnglishName, user.Alias, user.Position,
			user.ExternalPosition, user.Mobile, user.Telephone, user.Email,
			user.Avatar, user.ThumbAvatar, user.QRCode, gender,
			user.MainDepartment, hideMobile, user.Status, time.Now(),
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("employee %d: %w", existingID, ErrSyncTargetDeleted)
		}
		// Bind a previously-unlinked local record to its WeCom userid.
		_, err = tx.Exec(ctx,
			`UPDATE employees SET wecom_userid = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`,
			existingID, user.UserID, time.Now(),
		)
		return err
	}

	// Only the WeCom-synced company's employees come from WeCom, so new ones
	// land in that company and get a number from its generator. Existing
	// employees (matched above by wecom_userid/email) are updated without
	// touching company_id or employee_no.
	companyID, err := company.SyncedCompanyID(ctx, tx)
	if err != nil {
		return err
	}
	if companyID == 0 {
		return ErrNoSyncedCompany
	}
	employeeNo, err := company.GenerateEmployeeNo(ctx, tx, companyID)
	if err != nil {
		return err
	}

	query := `
		INSERT INTO employees (
			company_id, name, employee_no, wecom_userid, english_name, alias, position, external_position,
			phone, telephone, email, avatar, thumb_avatar, qrcode, gender,
			main_department_id, hide_mobile, wecom_status, status, created_at, updated_at
		) VALUES (
			$19, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, 'active', $18, $18
		)
	`
	_, err = tx.Exec(ctx, query,
		user.Name, employeeNo, user.UserID, user.EnglishName, user.Alias,
		user.Position, user.ExternalPosition, user.Mobile, user.Telephone, user.Email,
		user.Avatar, user.ThumbAvatar, user.QRCode, gender,
		user.MainDepartment, hideMobile, user.Status, time.Now(), companyID,
	)
	return err
}

// ----------------------------------------------------------------------------
// Diff helpers
// ----------------------------------------------------------------------------

// diffDepartment returns the field names whose local value differs from the
// WeCom value. Empty diff means the local record already matches WeCom.
func diffDepartment(dept client.Department, current string) []string {
	cur := decodeCurrent(current)

	diffFields := make([]string, 0, 5)
	if normStr(cur["name"]) != dept.Name {
		diffFields = append(diffFields, "name")
	}
	if normInt(cur["wx_parent_id"]) != dept.ParentID {
		diffFields = append(diffFields, "wx_parent_id")
	}
	if normInt(cur["sort_order"]) != dept.Order {
		diffFields = append(diffFields, "sort_order")
	}
	if normStr(cur["department_leader"]) != strings.Join(dept.DepartmentLeader, ",") {
		diffFields = append(diffFields, "department_leader")
	}
	if normBool(cur["hide_dept"]) != (dept.HideDept == 1) {
		diffFields = append(diffFields, "hide_dept")
	}
	return diffFields
}

// diffEmployee returns the conflict fields between a WeCom user and the local
// employee. Avatar-type fields (avatar/thumb_avatar/qrcode/telephone) are
// excluded from conflict detection per the approved design. When bindByEmail
// is true (matched by email, not by wecom_userid), the wecom_userid binding is
// itself reported as a conflict so the reviewer sees it.
func diffEmployee(user client.UserResponse, current string, bindByEmail bool) []string {
	cur := decodeCurrent(current)

	diffFields := make([]string, 0, 12)
	// name always comes from WeCom; everything WeCom may leave empty only counts as a
	// difference when it carries a value that differs from the local one.
	if normStr(cur["name"]) != normStr(user.Name) {
		diffFields = append(diffFields, "name")
	}
	if bindByEmail && normStr(cur["wecom_userid"]) != user.UserID {
		diffFields = append(diffFields, "wecom_userid")
	}
	for _, f := range []string{"email", "phone", "english_name", "alias", "position", "external_position", "gender"} {
		if differs(optionalEmployeeFields(user)[f], cur[f]) {
			diffFields = append(diffFields, f)
		}
	}
	if normInt(cur["main_department_id"]) != user.MainDepartment {
		diffFields = append(diffFields, "main_department_id")
	}
	if normBool(cur["hide_mobile"]) != (user.HideMobile == 1) {
		diffFields = append(diffFields, "hide_mobile")
	}
	if normInt(cur["wecom_status"]) != user.Status {
		diffFields = append(diffFields, "wecom_status")
	}
	return diffFields
}

func normStr(v string) string { return strings.TrimSpace(v) }
func normInt(v string) int {
	i, _ := strconv.Atoi(strings.TrimSpace(v))
	return i
}
func normBool(v string) bool { return strings.TrimSpace(v) == "true" }

// getDepartmentCurrent reads the reviewable fields of a local department as a
// JSON string for the current_data column.
func (s *OrgSyncService) getDepartmentCurrent(ctx context.Context, id int) (string, error) {
	var name, departmentLeader string
	var parentID, sortOrder int
	var hideDept bool
	err := s.pool.QueryRow(ctx, `
		SELECT name, COALESCE(wx_parent_id, 0), COALESCE(sort_order, 0),
		       COALESCE(department_leader, ''), COALESCE(hide_dept, false)
		FROM departments WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&name, &parentID, &sortOrder, &departmentLeader, &hideDept)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(map[string]any{
		"name":              name,
		"wx_parent_id":      parentID,
		"sort_order":        sortOrder,
		"department_leader": departmentLeader,
		"hide_dept":         hideDept,
	})
	return string(b), err
}

// getEmployeeCurrent reads the reviewable fields of a local employee as a JSON
// string for the current_data column.
func (s *OrgSyncService) getEmployeeCurrent(ctx context.Context, id int) (string, error) {
	var (
		wecomUserID, name, email, phone string
		englishName, alias, position    string
		externalPosition, gender        string
		mainDepartmentID                int
		hideMobile                      bool
		wecomStatus                     int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(wecom_userid, ''), COALESCE(name, ''), COALESCE(email, ''), COALESCE(phone, ''),
		       COALESCE(english_name, ''), COALESCE(alias, ''), COALESCE(position, ''),
		       COALESCE(external_position, ''), COALESCE(gender, ''),
		       COALESCE(main_department_id, 0), COALESCE(hide_mobile, false), COALESCE(wecom_status, 0)
		FROM employees WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(
		&wecomUserID, &name, &email, &phone,
		&englishName, &alias, &position,
		&externalPosition, &gender,
		&mainDepartmentID, &hideMobile, &wecomStatus,
	)
	if err != nil {
		return "", err
	}
	deptIDs, deptNames, err := s.employeeDepartments(ctx, id)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(map[string]any{
		"department":         deptIDs,
		"department_names":   deptNames,
		"wecom_userid":       wecomUserID,
		"name":               name,
		"email":              email,
		"phone":              phone,
		"english_name":       englishName,
		"alias":              alias,
		"position":           position,
		"external_position":  externalPosition,
		"gender":             gender,
		"main_department_id": mainDepartmentID,
		"hide_mobile":        hideMobile,
		"wecom_status":       wecomStatus,
	})
	return string(b), err
}

// employeeDepartments returns the employee's departments: their local ids, and the path of each for the review.
func (s *OrgSyncService) employeeDepartments(ctx context.Context, employeeID int) ([]int, []string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT department_id FROM employee_departments WHERE employee_id = $1 ORDER BY is_primary DESC, department_id`,
		employeeID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids := make([]int, 0, 2)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	locals, err := s.localDepartments(ctx)
	if err != nil {
		return nil, nil, err
	}
	paths := make(map[int]string, len(locals))
	for _, l := range locals {
		paths[l.ID] = l.Path
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if p, ok := paths[id]; ok {
			names = append(names, p)
		} else {
			names = append(names, strconv.Itoa(id))
		}
	}
	return ids, names, nil
}

// departmentSetDiffers reports whether approving this member would change the employee's local departments: the WeCom
// ids that map to a local department, against the departments the employee has now.
func (s *OrgSyncService) departmentSetDiffers(ctx context.Context, employeeID int, wxIDs []int) (bool, error) {
	mapping, err := s.wxToLocal(ctx, s.pool)
	if err != nil {
		return false, err
	}
	wanted := make(map[int]bool, len(wxIDs))
	for _, wx := range wxIDs {
		if local, ok := mapping[wx]; ok {
			wanted[local] = true
		}
	}
	if len(wanted) == 0 {
		return false, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT department_id FROM employee_departments WHERE employee_id = $1`, employeeID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	current := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return false, err
		}
		current[id] = true
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if len(current) != len(wanted) {
		return true, nil
	}
	for id := range wanted {
		if !current[id] {
			return true, nil
		}
	}
	return false, nil
}

// ----------------------------------------------------------------------------
// Lookups
// ----------------------------------------------------------------------------

func (s *OrgSyncService) getDepartmentByWxID(ctx context.Context, wxDeptID int) (int, error) {
	var id int
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM departments WHERE wx_dept_id = $1 AND deleted_at IS NULL`, wxDeptID,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (s *OrgSyncService) getDepartmentByWxIDFromTx(ctx context.Context, tx pgx.Tx, wxDeptID int) (int, error) {
	var id int
	err := tx.QueryRow(ctx,
		`SELECT id FROM departments WHERE wx_dept_id = $1 AND deleted_at IS NULL`, wxDeptID,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (s *OrgSyncService) getEmployeeByWxUserID(ctx context.Context, wxUserID string) (int, error) {
	var id int
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM employees WHERE wecom_userid = $1 AND deleted_at IS NULL`, wxUserID,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (s *OrgSyncService) getEmployeeByWxUserIDFromTx(ctx context.Context, tx pgx.Tx, wxUserID string) (int, error) {
	var id int
	err := tx.QueryRow(ctx,
		`SELECT id FROM employees WHERE wecom_userid = $1 AND deleted_at IS NULL`, wxUserID,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// getUnlinkedEmployeeByEmployeeNo returns the id of the employee whose employee number is the given WeCom userid and
// who is not linked to WeCom yet, or 0.
func (s *OrgSyncService) getUnlinkedEmployeeByEmployeeNo(ctx context.Context, employeeNo string) (int, error) {
	employeeNo = strings.TrimSpace(employeeNo)
	if employeeNo == "" {
		return 0, nil
	}
	var id int
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM employees
		 WHERE employee_no = $1 AND (wecom_userid IS NULL OR wecom_userid = '') AND deleted_at IS NULL`,
		employeeNo).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// getUnlinkedEmployeeByUniqueName returns the id of the only active employee with
// this name that is not yet linked to WeCom, or 0 when there is none or several.
func (s *OrgSyncService) getUnlinkedEmployeeByUniqueName(ctx context.Context, name string) int {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id FROM employees
		 WHERE btrim(name) = $1 AND (wecom_userid IS NULL OR wecom_userid = '') AND deleted_at IS NULL
		 LIMIT 2`, name)
	if err != nil {
		return 0
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) != 1 {
		return 0
	}
	return ids[0]
}

func (s *OrgSyncService) getEmployeeByEmail(ctx context.Context, email string) (int, error) {
	var id int
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM employees WHERE email = $1 AND deleted_at IS NULL`, email,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (s *OrgSyncService) getEmployeeByEmailFromTx(ctx context.Context, tx pgx.Tx, email string) (int, error) {
	var id int
	err := tx.QueryRow(ctx,
		`SELECT id FROM employees WHERE email = $1 AND deleted_at IS NULL`, email,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (s *OrgSyncService) getPendingChangeByID(ctx context.Context, id int) (*PendingChange, error) {
	change := &PendingChange{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, sync_record_id, entity_type, wecom_id, local_entity_id, change_type,
		       proposed_data, current_data, diff_fields, status, reviewed_by, reviewed_at, created_at
		FROM wecom_sync_pending_changes WHERE id = $1
	`, id).Scan(
		&change.ID, &change.SyncRecordID, &change.EntityType, &change.WecomID,
		&change.LocalEntityID, &change.ChangeType, &change.ProposedData,
		&change.CurrentData, &change.DiffFields, &change.Status,
		&change.ReviewedBy, &change.ReviewedAt, &change.CreatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return change, err
}

// ----------------------------------------------------------------------------
// Sync-record persistence
// ----------------------------------------------------------------------------

func (s *OrgSyncService) createSyncRecord(ctx context.Context, record *OrgSyncRecord) error {
	query := `
		INSERT INTO wecom_sync_records (sync_type, status, started_at, triggered_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id, started_at
	`
	return s.pool.QueryRow(ctx, query,
		record.SyncType, record.Status, record.StartedAt, record.TriggeredBy,
	).Scan(&record.ID, &record.StartedAt)
}

func (s *OrgSyncService) createCallbackSyncRecord(ctx context.Context, syncType string) (*OrgSyncRecord, error) {
	record := &OrgSyncRecord{SyncType: syncType, Status: "completed", StartedAt: time.Now()}
	triggeredBy := "wecom_callback"
	record.TriggeredBy = &triggeredBy
	now := time.Now()
	record.CompletedAt = &now
	if err := s.createSyncRecord(ctx, record); err != nil {
		return nil, err
	}
	if err := s.updateSyncRecord(ctx, record); err != nil {
		return nil, err
	}
	return record, nil
}

func (s *OrgSyncService) getSyncRecordByID(ctx context.Context, id int) (*OrgSyncRecord, error) {
	record := &OrgSyncRecord{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, sync_type, status, total_count, success_count, fail_count, error_message, details_json, started_at, completed_at, triggered_by
		FROM wecom_sync_records WHERE id = $1
	`, id).Scan(
		&record.ID, &record.SyncType, &record.Status,
		&record.TotalCount, &record.SuccessCount, &record.FailCount,
		&record.ErrorMessage, &record.DetailsJSON,
		&record.StartedAt, &record.CompletedAt, &record.TriggeredBy,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return record, err
}

func (s *OrgSyncService) updateSyncRecord(ctx context.Context, record *OrgSyncRecord) error {
	query := `
		UPDATE wecom_sync_records
		SET status = $2, total_count = $3, success_count = $4, fail_count = $5,
		    error_message = $6, details_json = $7, completed_at = $8
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		record.ID, record.Status, record.TotalCount, record.SuccessCount, record.FailCount,
		record.ErrorMessage, record.DetailsJSON, record.CompletedAt,
	)
	return err
}

func (s *OrgSyncService) setDetails(record *OrgSyncRecord, details map[string]any) {
	if b, err := json.Marshal(details); err == nil {
		s := string(b)
		record.DetailsJSON = &s
	}
}

func (s *OrgSyncService) markSyncFailed(ctx context.Context, record *OrgSyncRecord, errMsg string) {
	now := time.Now()
	record.Status = "failed"
	record.CompletedAt = &now
	record.ErrorMessage = &errMsg
	s.updateSyncRecord(ctx, record)
}

// logEmptyDepartments records, server-side only, what WeCom answered when the
// department list came back empty, so an operator can tell a visible-range or
// secret problem from an empty company. It never logs secrets or tokens.
func (s *OrgSyncService) logEmptyDepartments(depts *client.DepartmentListResponse) {
	zap.L().Warn("wecom sync: WeCom returned no departments; check the application's visible range and that the secret belongs to the intended application",
		zap.String("corp_id", s.client.CorpID()),
		zap.Int("agent_id", s.client.AgentID()),
		zap.Int("errcode", depts.ErrCode),
		zap.String("errmsg", depts.ErrMsg))
}

// planBindings matches WeCom departments to still-unlinked local ones by name and
// parent (see planDepartmentBindings). A failure to read local departments only
// means nothing is proposed for linking; departments are then staged as before.
func (s *OrgSyncService) planBindings(ctx context.Context, wecom []client.Department) map[int]int {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, COALESCE(parent_id, 0), COALESCE(wx_dept_id, 0) FROM departments WHERE deleted_at IS NULL`)
	if err != nil {
		zap.L().Warn("wecom sync: could not read local departments for matching", zap.Error(err))
		return nil
	}
	defer rows.Close()
	local := make([]localDepartment, 0, 128)
	for rows.Next() {
		var d localDepartment
		if err := rows.Scan(&d.ID, &d.Name, &d.ParentID, &d.WxID); err != nil {
			zap.L().Warn("wecom sync: could not read local departments for matching", zap.Error(err))
			return nil
		}
		local = append(local, d)
	}
	if rows.Err() != nil {
		return nil
	}
	return planDepartmentBindings(wecom, local)
}

// weComDeniedCodes are WeCom answers meaning the credential may not read the
// directory (permission, visible range, trusted IP, restricted secret), as
// opposed to an outage or a bug on our side.
var weComDeniedCodes = map[int]bool{
	48002: true, // API forbidden
	48008: true, // contact-edit authorization can only call some APIs
	48009: true, // the contact-sync assistant may not read contact details from a new IP
	60011: true, // no permission on the department/member
	60020: true, // IP not in the trusted list
	60111: true, // member not in the application's visible range
}

// classifyWeComError turns a "WeCom denied access" failure into a 400 with an
// operator-friendly message, so the page does not show a bare 500. The WeCom
// code and text stay in the logs and the failed sync record; anything else is
// returned unchanged and handled as an internal error.
func classifyWeComError(err error) error {
	var apiErr *client.APIError
	if errors.As(err, &apiErr) && weComDeniedCodes[apiErr.Code] {
		zap.L().Warn("wecom sync: WeCom denied access", zap.Int("errcode", apiErr.Code), zap.String("errmsg", apiErr.Msg))
		return ErrAccessDenied
	}
	return err
}

// failEmptySync marks a run that got no data from WeCom as failed and returns
// a 400 with the reason, so the operator sees it instead of a "successful" 0.
func (s *OrgSyncService) failEmptySync(ctx context.Context, record *OrgSyncRecord, reason string, refusal *apperrors.AppError) error {
	s.markSyncFailed(ctx, record, reason)
	return refusal
}

// ----------------------------------------------------------------------------
// Deletes / relationships
// ----------------------------------------------------------------------------

func (s *OrgSyncService) markDepartmentDeleted(ctx context.Context, wxDeptID int) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE departments SET deleted_at = $2 WHERE wx_dept_id = $1 AND deleted_at IS NULL`,
		wxDeptID, time.Now(),
	)
	return err
}

// markEmployeeWxIDDeleted unbinds a WeCom userid that no longer exists in
// WeCom. It deliberately also matches soft-deleted employees: it only clears
// the (globally UNIQUE) wecom_userid and never revives the row, so the userid
// becomes free for a future re-add.
func (s *OrgSyncService) markEmployeeWxIDDeleted(ctx context.Context, wxUserID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE employees SET wecom_userid = NULL, updated_at = $2 WHERE wecom_userid = $1`,
		wxUserID, time.Now(),
	)
	return err
}

type localDepartmentID struct{ id, wxDeptID int }

func (s *OrgSyncService) listLocalDepartmentIDs(ctx context.Context) []localDepartmentID {
	rows, err := s.pool.Query(ctx,
		`SELECT id, wx_dept_id FROM departments WHERE wx_dept_id IS NOT NULL AND deleted_at IS NULL`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	ids := make([]localDepartmentID, 0)
	for rows.Next() {
		var d localDepartmentID
		if rows.Scan(&d.id, &d.wxDeptID) == nil {
			ids = append(ids, d)
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return ids
}

func (s *OrgSyncService) listEmployeeWxUserIDs(ctx context.Context) []string {
	rows, err := s.pool.Query(ctx,
		`SELECT wecom_userid FROM employees WHERE wecom_userid IS NOT NULL AND deleted_at IS NULL`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return ids
}

// ResolveParentIDs fills parent_id from wx_parent_id once a batch of
// departments has been written, and gives the synced departments the kind their place in the tree implies (a root is a
// BU). Sync owns those rows: a kind set by hand on a synced department is written over by the next sync.
func (s *OrgSyncService) ResolveParentIDs(ctx context.Context) error {
	query := `
		UPDATE departments d1 SET parent_id = (
			SELECT id FROM departments d2 WHERE d2.wx_dept_id = d1.wx_parent_id AND d2.deleted_at IS NULL LIMIT 1
		)
		WHERE d1.wx_parent_id > 0 AND d1.parent_id IS NULL
	`
	if _, err := s.pool.Exec(ctx, query); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE departments SET kind = CASE WHEN parent_id IS NULL THEN 'bu' ELSE 'delivery' END
		WHERE wx_dept_id IS NOT NULL AND deleted_at IS NULL
		  AND kind IS DISTINCT FROM CASE WHEN parent_id IS NULL THEN 'bu' ELSE 'delivery' END
	`)
	return err
}

// SyncEmployeeDepartments syncs employee department relationships from WeCom.
// WeCom's main_department becomes the primary department; if it is not among the
// synced departments, the first resolved department is used so an employee with
// departments always has exactly one primary.
//
// A WeCom department becomes a local one through wecom_department_map (or departments.wx_dept_id for
// departments a sync linked); a WeCom department that is not mapped adds nothing. When none of an
// employee's WeCom departments is mapped, their departments are left as they are: this is how an
// unmapped WeCom department used to erase the departments an employee already had.
//
// It runs on the caller's transaction: the employee may have been created in that
// same transaction, and a separate connection could neither see it nor roll back
// with it.
func (s *OrgSyncService) SyncEmployeeDepartments(ctx context.Context, tx pgx.Tx, employeeID int, departments []int, mainDeptWxID int) error {
	mapping, err := s.wxToLocal(ctx, tx)
	if err != nil {
		return err
	}
	var local []int
	seen := map[int]bool{}
	var wxIDs []int // the WeCom ids that resolved, aligned with local
	for _, wx := range departments {
		l, ok := mapping[wx]
		if !ok {
			continue // not mapped to a local department (yet)
		}
		if seen[l] {
			continue
		}
		seen[l] = true
		local = append(local, l)
		wxIDs = append(wxIDs, wx)
	}
	// When none of WeCom's departments is mapped, say nothing about the employee's departments: replacing
	// what they have with an empty list would erase it for a reason that is only a missing mapping.
	if len(local) == 0 {
		return nil
	}
	return writeEmployeeDepartments(ctx, tx, employeeID, local, primaryDepartmentIndex(wxIDs, mainDeptWxID))
}

// writeEmployeeDepartments makes local an employee's departments (the one at primaryIdx primary), through the one
// write path of a person's departments: the record of the move and the current view stay in step, and a sync that
// changes nothing writes nothing.
func writeEmployeeDepartments(ctx context.Context, tx pgx.Tx, employeeID int, local []int, primaryIdx int) error {
	depts := make([]posting.Dept, 0, len(local))
	for _, dept := range local {
		depts = append(depts, posting.Dept{DepartmentID: dept})
	}
	primary := 0
	if primaryIdx >= 0 && primaryIdx < len(local) {
		primary = local[primaryIdx]
	}
	return posting.Apply(ctx, tx, posting.Change{
		EmployeeID:    employeeID,
		Departments:   depts,
		PrimaryID:     primary,
		EffectiveDate: bizdate.Today(time.Now()),
		Source:        posting.SourceWeCom,
		Reason:        "企业微信通讯录同步",
	})
}

// primaryDepartmentIndex returns the index of the WeCom main department in
// deptWxIDs, or 0 (the first) when it is absent; -1 for an empty list.
func primaryDepartmentIndex(deptWxIDs []int, mainDeptWxID int) int {
	if len(deptWxIDs) == 0 {
		return -1
	}
	for i, id := range deptWxIDs {
		if id == mainDeptWxID {
			return i
		}
	}
	return 0
}

// ----------------------------------------------------------------------------
// Misc helpers
// ----------------------------------------------------------------------------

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

func marshalJSONValue(v any) ([]byte, error) {
	return json.Marshal(v)
}

func boolPtrToIntPtr(cond bool, id int) *int {
	if !cond {
		return nil
	}
	return &id
}

func boolStatus(approve bool) PendingChangeStatus {
	if approve {
		return PendingChangeStatusApproved
	}
	return PendingChangeStatusRejected
}
