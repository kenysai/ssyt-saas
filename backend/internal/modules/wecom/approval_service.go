package wecom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ApprovalService handles WeCom approval integration.
type ApprovalService struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewApprovalService(client *client.Client, pool *pgxpool.Pool) *ApprovalService {
	return &ApprovalService{client: client, pool: pool}
}

// InitiateApproval starts a WeCom approval process.
func (s *ApprovalService) InitiateApproval(ctx context.Context, req *InitiateApprovalRequest) (*ApprovalRecord, error) {
	// Look up the employee's WeCom user ID.
	userID, err := s.getEmployeeWecomUserID(ctx, req.InitiatorID)
	if err != nil {
		return nil, fmt.Errorf("failed to get employee wecom user id: %w", err)
	}

	// The template ID stored in the request is passed through as a form hint for
	// WeCom; business_type is kept for local routing.
	applyData := s.buildApprovalFormData(req)

	applyReq := &client.ApprovalApplyRequest{
		CreatorUserID: userID,
		TemplateID:    req.TemplateID,
		UseTemplate:   req.TemplateID != "",
		ApplyData:     applyData,
		Summary: []client.ApprovalSummary{
			{
				SummaryInfo: []client.ApprovalTextItem{
					{Text: req.Title, Lang: "zh_CN"},
				},
			},
		},
	}

	resp, err := s.client.ApplyApproval(ctx, applyReq)
	if err != nil {
		return nil, fmt.Errorf("failed to create wecom approval: %w", err)
	}

	// Persist the approval instance. raw_payload stores the form data + WeCom sp_no.
	payload := map[string]interface{}{
		"sp_no":     resp.SpNo,
		"form_data": req.FormData,
	}
	if payloadJSON, err := json.Marshal(payload); err == nil {
		payloadStr := string(payloadJSON)
		record := &ApprovalRecord{
			BusinessType:    req.BusinessType,
			BusinessID:      req.BusinessID,
			WecomInstanceID: &resp.SpNo,
			ApprovalStatus:  ApprovalStatusPending,
			Title:           req.Title,
			InitiatorID:     &req.InitiatorID,
			ApproverUserids: req.ApproverUserids,
			RawPayload:      &payloadStr,
			StartedAt:       time.Now(),
		}

		if err := s.createApprovalRecord(ctx, record); err != nil {
			return nil, fmt.Errorf("failed to save approval record: %w", err)
		}
		return record, nil
	}

	// JSON marshal could fail only for unsupported map values; report it clearly.
	return nil, errors.New("failed to serialize approval form data")
}

// Sentinel errors returned by HandleCallback. The callback endpoint treats
// both as "nothing to do" (acknowledge, don't make WeCom retry):
// sys_approval_change fires for every approval in the corp, not just ones
// initiated by this system.
var (
	ErrApprovalNotFound      = errors.New("approval record not found")
	ErrUnknownApprovalStatus = errors.New("unknown approval status")
)

// HandleCallback processes a WeCom approval status-change callback. It is
// idempotent: WeCom retries deliveries, so a callback whose status equals the
// stored one is a no-op, a late "pending" never overwrites a final state, and
// the update is conditional on the status read so concurrent duplicate
// deliveries apply (and trigger side effects) at most once.
func (s *ApprovalService) HandleCallback(ctx context.Context, req *ApprovalCallbackRequest) error {
	record, err := s.getApprovalByWecomInstanceID(ctx, req.SpNo)
	if err != nil {
		return fmt.Errorf("failed to get approval record: %w", err)
	}
	if record == nil {
		return ErrApprovalNotFound
	}

	status, err := mapSpStatus(req.SpStatus)
	if err != nil {
		return err
	}

	prevStatus := record.ApprovalStatus
	if !approvalTransitionNeeded(prevStatus, status) {
		return nil
	}

	now := time.Now()
	record.ApprovalStatus = status
	record.CallbackReceivedAt = &now
	if isFinalApprovalStatus(status) {
		record.CompletedAt = &now
	}

	// Stash the callback body into raw_payload so the human can audit why it changed.
	if cb, err := json.Marshal(req); err == nil {
		cbStr := string(cb)
		record.RawPayload = &cbStr
	}

	applied, err := s.updateApprovalStatusFrom(ctx, record, prevStatus)
	if err != nil {
		return fmt.Errorf("failed to update approval record: %w", err)
	}
	if !applied {
		// A concurrent delivery already changed the status.
		return nil
	}

	// Trigger business side effects once the request is approved.
	if status == ApprovalStatusApproved {
		if err := s.handleApprovalApproved(ctx, record); err != nil {
			return fmt.Errorf("failed to handle approval approved: %w", err)
		}
	}

	return nil
}

func isFinalApprovalStatus(s ApprovalStatus) bool {
	return s == ApprovalStatusApproved || s == ApprovalStatusRejected || s == ApprovalStatusCancelled
}

// approvalTransitionNeeded reports whether a callback status should be
// applied over the stored one.
func approvalTransitionNeeded(current, next ApprovalStatus) bool {
	if current == next {
		return false
	}
	if isFinalApprovalStatus(current) && next == ApprovalStatusPending {
		return false
	}
	return true
}

// GetApproval retrieves an approval record by local ID.
func (s *ApprovalService) GetApproval(ctx context.Context, id int) (*ApprovalRecord, error) {
	return s.getApprovalByID(ctx, id)
}

// GetApprovalBySpNo retrieves an approval by WeCom instance ID (sp_no).
func (s *ApprovalService) GetApprovalBySpNo(ctx context.Context, spNo string) (*ApprovalRecord, error) {
	return s.getApprovalByWecomInstanceID(ctx, spNo)
}

// ListApprovals lists approvals with pagination and filtering.
func (s *ApprovalService) ListApprovals(ctx context.Context, filter *ApprovalFilter) (*ApprovalListResponse, error) {
	records, total, err := s.listApprovals(ctx, filter)
	if err != nil {
		return nil, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	return &ApprovalListResponse{
		Items:    records,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// CancelApproval cancels a pending approval.
func (s *ApprovalService) CancelApproval(ctx context.Context, id int) error {
	record, err := s.getApprovalByID(ctx, id)
	if err != nil {
		return err
	}
	if record == nil {
		return errors.New("approval not found")
	}

	if record.ApprovalStatus != ApprovalStatusPending {
		return errors.New("can only cancel pending approvals")
	}

	now := time.Now()
	record.ApprovalStatus = ApprovalStatusCancelled
	record.CompletedAt = &now

	return s.updateApprovalStatus(ctx, record)
}

// Helper methods

// getEmployeeWecomUserID returns the WeCom user ID of the given employee,
// matching the real `employees.wecom_userid` column.
func (s *ApprovalService) getEmployeeWecomUserID(ctx context.Context, employeeID int) (string, error) {
	query := `SELECT wecom_userid FROM employees WHERE id = $1 AND deleted_at IS NULL`
	var userID *string
	err := s.pool.QueryRow(ctx, query, employeeID).Scan(&userID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", errors.New("employee not found")
		}
		return "", err
	}
	if userID == nil || *userID == "" {
		return "", errors.New("employee has no WeCom user ID")
	}
	return *userID, nil
}

func (s *ApprovalService) buildApprovalFormData(req *InitiateApprovalRequest) client.ApprovalApplyData {
	contents := make([]client.ApprovalContent, 0)

	for key, value := range req.FormData {
		content := client.ApprovalContent{
			Control: "Text",
			ID:      key,
			Title: []client.ApprovalTextItem{
				{Text: key, Lang: "zh_CN"},
			},
			Value: map[string]interface{}{
				"text": fmt.Sprintf("%v", value),
			},
		}
		contents = append(contents, content)
	}

	return client.ApprovalApplyData{Contents: contents}
}

// mapSpStatus maps the WeCom callback sp_status enum to our local status.
// 6 (已通过后撤销) is recorded as cancelled: the approval no longer stands.
// Side effects already run by handleApprovalApproved are NOT rolled back —
// raw_payload keeps sp_status=6 so it stays distinguishable from a plain cancel.
// 7 (已删除) and 10 (已支付) are left unmapped and only logged.
func mapSpStatus(spStatus int) (ApprovalStatus, error) {
	switch spStatus {
	case 1:
		return ApprovalStatusPending, nil
	case 2:
		return ApprovalStatusApproved, nil
	case 3:
		return ApprovalStatusRejected, nil
	case 4, 6:
		return ApprovalStatusCancelled, nil
	default:
		return "", fmt.Errorf("%w: %d", ErrUnknownApprovalStatus, spStatus)
	}
}

func (s *ApprovalService) handleApprovalApproved(ctx context.Context, record *ApprovalRecord) error {
	switch record.BusinessType {
	case ApprovalTypeResignation:
		// Resignation is handled by the resignation/employee module, not here. The
		// related business id is kept on the approval_instances row for that flow.
		return nil
	case ApprovalTypeOffer:
		return s.processOfferApproval(ctx, record)
	default:
		return nil
	}
}

func (s *ApprovalService) processOfferApproval(ctx context.Context, record *ApprovalRecord) error {
	// No separate offers table exists yet; the approval row carries business_id so
	// the offer flow can correlate later. Keep this as a no-op for now.
	return nil
}

// Database operations

const approvalColumns = `id, business_type, business_id, wecom_instance_id, approval_status,
	title, initiator_id, approver_userids, raw_payload, started_at, completed_at, callback_received_at`

func (s *ApprovalService) createApprovalRecord(ctx context.Context, record *ApprovalRecord) error {
	query := `
		INSERT INTO approval_instances (business_type, business_id, wecom_instance_id, approval_status,
			title, initiator_id, approver_userids, raw_payload, started_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, started_at
	`

	err := s.pool.QueryRow(ctx, query,
		record.BusinessType, record.BusinessID, record.WecomInstanceID, record.ApprovalStatus,
		record.Title, record.InitiatorID, record.ApproverUserids, record.RawPayload, record.StartedAt,
	).Scan(&record.ID, &record.StartedAt)

	return err
}

func (s *ApprovalService) getApprovalByID(ctx context.Context, id int) (*ApprovalRecord, error) {
	query := fmt.Sprintf(`SELECT %s FROM approval_instances WHERE id = $1`, approvalColumns)

	record := &ApprovalRecord{}
	var businessType string
	var status string
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&record.ID, &businessType, &record.BusinessID, &record.WecomInstanceID, &status,
		&record.Title, &record.InitiatorID, &record.ApproverUserids, &record.RawPayload,
		&record.StartedAt, &record.CompletedAt, &record.CallbackReceivedAt,
	)
	record.BusinessType = ApprovalType(businessType)
	record.ApprovalStatus = ApprovalStatus(status)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return record, nil
}

func (s *ApprovalService) getApprovalByWecomInstanceID(ctx context.Context, spNo string) (*ApprovalRecord, error) {
	query := fmt.Sprintf(`SELECT %s FROM approval_instances WHERE wecom_instance_id = $1`, approvalColumns)

	record := &ApprovalRecord{}
	var businessType string
	var status string
	err := s.pool.QueryRow(ctx, query, spNo).Scan(
		&record.ID, &businessType, &record.BusinessID, &record.WecomInstanceID, &status,
		&record.Title, &record.InitiatorID, &record.ApproverUserids, &record.RawPayload,
		&record.StartedAt, &record.CompletedAt, &record.CallbackReceivedAt,
	)
	record.BusinessType = ApprovalType(businessType)
	record.ApprovalStatus = ApprovalStatus(status)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return record, nil
}

func scanApprovalRow(row pgx.Row) (*ApprovalRecord, error) {
	record := &ApprovalRecord{}
	var businessType string
	var status string
	err := row.Scan(
		&record.ID, &businessType, &record.BusinessID, &record.WecomInstanceID, &status,
		&record.Title, &record.InitiatorID, &record.ApproverUserids, &record.RawPayload,
		&record.StartedAt, &record.CompletedAt, &record.CallbackReceivedAt,
	)
	if err != nil {
		return nil, err
	}
	record.BusinessType = ApprovalType(businessType)
	record.ApprovalStatus = ApprovalStatus(status)
	return record, nil
}

func (s *ApprovalService) updateApprovalStatus(ctx context.Context, record *ApprovalRecord) error {
	query := `
		UPDATE approval_instances
		SET approval_status = $2, completed_at = $3, callback_received_at = $4, raw_payload = $5
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		record.ID, record.ApprovalStatus, record.CompletedAt, record.CallbackReceivedAt, record.RawPayload,
	)
	return err
}

// updateApprovalStatusFrom applies a callback status change only if the row
// still has prevStatus. It reports whether the row was updated.
func (s *ApprovalService) updateApprovalStatusFrom(ctx context.Context, record *ApprovalRecord, prevStatus ApprovalStatus) (bool, error) {
	query := `
		UPDATE approval_instances
		SET approval_status = $2, completed_at = $3, callback_received_at = $4, raw_payload = $5
		WHERE id = $1 AND approval_status = $6
	`
	tag, err := s.pool.Exec(ctx, query,
		record.ID, record.ApprovalStatus, record.CompletedAt, record.CallbackReceivedAt, record.RawPayload, prevStatus,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *ApprovalService) listApprovals(ctx context.Context, filter *ApprovalFilter) ([]*ApprovalRecord, int, error) {
	conditions := make([]string, 0)
	args := make([]any, 0)
	argIndex := 1

	if filter.BusinessType != "" {
		conditions = append(conditions, fmt.Sprintf("business_type = $%d", argIndex))
		args = append(args, filter.BusinessType)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("approval_status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}
	if filter.InitiatorID != nil {
		conditions = append(conditions, fmt.Sprintf("initiator_id = $%d", argIndex))
		args = append(args, *filter.InitiatorID)
		argIndex++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + joinStrings(conditions, " AND ")
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM approval_instances %s", whereClause)
	var total int
	if err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	args = append(args, pageSize, offset)

	listQuery := fmt.Sprintf(`
		SELECT %s
		FROM approval_instances %s ORDER BY started_at DESC LIMIT $%d OFFSET $%d
	`, approvalColumns, whereClause, argIndex, argIndex+1)

	rows, err := s.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	records := make([]*ApprovalRecord, 0)
	for rows.Next() {
		record, err := scanApprovalRow(rows)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return records, total, nil
}

func joinStrings(strs []string, sep string) string {
	result := ""
	for i, s := range strs {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}
