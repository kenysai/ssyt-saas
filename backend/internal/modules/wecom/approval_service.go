package wecom

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ApprovalService handles WeCom approval integration
type ApprovalService struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewApprovalService(client *client.Client, pool *pgxpool.Pool) *ApprovalService {
	return &ApprovalService{client: client, pool: pool}
}

// InitiateApproval starts a WeCom approval process
func (s *ApprovalService) InitiateApproval(ctx context.Context, req *InitiateApprovalRequest) (*ApprovalRecord, error) {
	// Get employee's WeCom user ID
	wxUserID, err := s.getEmployeeWxUserID(ctx, req.InitiatorID)
	if err != nil {
		return nil, fmt.Errorf("failed to get employee wx user id: %w", err)
	}

	// Get template ID for approval type
	templateID, err := s.getTemplateID(req.ApprovalType)
	if err != nil {
		return nil, fmt.Errorf("failed to get template id: %w", err)
	}

	// Build approval form data
	applyData := s.buildApprovalFormData(req)

	// Create WeCom approval
	applyReq := &client.ApprovalApplyRequest{
		CreatorUserID: wxUserID,
		TemplateID:    templateID,
		UseTemplate:   true,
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

	// Save approval record
	formDataJSON, _ := json.Marshal(req.FormData)
	record := &ApprovalRecord{
		ApprovalType:  req.ApprovalType,
		SpNo:          resp.SpNo,
		TemplateID:    templateID,
		InitiatorID:   req.InitiatorID,
		InitiatorWxID: wxUserID,
		Status:        ApprovalStatusPending,
		Title:         req.Title,
		FormData:      string(formDataJSON),
		SubmittedAt:   time.Now(),
	}

	if req.BusinessID > 0 {
		record.BusinessID = &req.BusinessID
	}
	if req.BusinessType != "" {
		record.BusinessType = &req.BusinessType
	}

	err = s.createApprovalRecord(ctx, record)
	if err != nil {
		return nil, fmt.Errorf("failed to save approval record: %w", err)
	}

	return record, nil
}

// HandleCallback processes WeCom approval callback
func (s *ApprovalService) HandleCallback(ctx context.Context, req *ApprovalCallbackRequest) error {
	record, err := s.getApprovalBySpNo(ctx, req.SpNo)
	if err != nil {
		return fmt.Errorf("failed to get approval record: %w", err)
	}
	if record == nil {
		return errors.New("approval record not found")
	}

	// Map WeCom status to our status
	var status ApprovalStatus
	switch req.SpStatus {
	case 1:
		status = ApprovalStatusPending
	case 2:
		status = ApprovalStatusApproved
	case 3:
		status = ApprovalStatusRejected
	case 4:
		status = ApprovalStatusCanceled
	default:
		return fmt.Errorf("unknown approval status: %d", req.SpStatus)
	}

	// Update approval record
	now := time.Now()
	record.Status = status
	record.ApprovedAt = &now

	callbackData, _ := json.Marshal(req)
	callbackDataStr := string(callbackData)
	record.CallbackData = &callbackDataStr

	err = s.updateApprovalRecord(ctx, record)
	if err != nil {
		return fmt.Errorf("failed to update approval record: %w", err)
	}

	// Handle business logic based on approval type
	if status == ApprovalStatusApproved {
		err = s.handleApprovalApproved(ctx, record)
		if err != nil {
			return fmt.Errorf("failed to handle approval approved: %w", err)
		}
	}

	return nil
}

// GetApproval retrieves an approval record
func (s *ApprovalService) GetApproval(ctx context.Context, id int) (*ApprovalRecord, error) {
	return s.getApprovalByID(ctx, id)
}

// GetApprovalBySpNo retrieves an approval by WeCom sp_no
func (s *ApprovalService) GetApprovalBySpNo(ctx context.Context, spNo string) (*ApprovalRecord, error) {
	return s.getApprovalBySpNo(ctx, spNo)
}

// ListApprovals lists approvals with filtering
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

// CancelApproval cancels a pending approval
func (s *ApprovalService) CancelApproval(ctx context.Context, id int) error {
	record, err := s.getApprovalByID(ctx, id)
	if err != nil {
		return err
	}
	if record == nil {
		return errors.New("approval not found")
	}

	if record.Status != ApprovalStatusPending {
		return errors.New("can only cancel pending approvals")
	}

	// Update status
	record.Status = ApprovalStatusCanceled
	now := time.Now()
	record.ApprovedAt = &now

	return s.updateApprovalRecord(ctx, record)
}

// Helper methods

func (s *ApprovalService) getEmployeeWxUserID(ctx context.Context, employeeID int) (string, error) {
	query := `SELECT wx_userid FROM employees WHERE id = $1 AND deleted_at IS NULL`
	var wxUserID sql.NullString
	err := s.pool.QueryRow(ctx, query, employeeID).Scan(&wxUserID)
	if err != nil {
		return "", err
	}
	if !wxUserID.Valid || wxUserID.String == "" {
		return "", errors.New("employee has no WeCom user ID")
	}
	return wxUserID.String, nil
}

func (s *ApprovalService) getTemplateID(approvalType ApprovalType) (string, error) {
	// In production, this should be configurable
	templates := map[ApprovalType]string{
		ApprovalTypeResignation: "resignation_template_id",
		ApprovalTypeLeave:       "leave_template_id",
		ApprovalTypeOvertime:    "overtime_template_id",
		ApprovalTypeExpense:     "expense_template_id",
		ApprovalTypeRecruitment: "recruitment_template_id",
	}

	templateID, ok := templates[approvalType]
	if !ok {
		return "", fmt.Errorf("unknown approval type: %s", approvalType)
	}
	return templateID, nil
}

func (s *ApprovalService) buildApprovalFormData(req *InitiateApprovalRequest) client.ApprovalApplyData {
	contents := make([]client.ApprovalContent, 0)

	// Build form contents based on approval type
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

func (s *ApprovalService) handleApprovalApproved(ctx context.Context, record *ApprovalRecord) error {
	// Handle based on approval type
	switch record.ApprovalType {
	case ApprovalTypeResignation:
		// Process resignation
		return s.processResignationApproval(ctx, record)
	case ApprovalTypeLeave:
		// Process leave request
		return s.processLeaveApproval(ctx, record)
	case ApprovalTypeRecruitment:
		// Process recruitment approval
		return s.processRecruitmentApproval(ctx, record)
	}
	return nil
}

func (s *ApprovalService) processResignationApproval(ctx context.Context, record *ApprovalRecord) error {
	// Update resignation status if business_id is set
	if record.BusinessID != nil {
		query := `UPDATE resignations SET status = 'approved', approved_at = $2 WHERE id = $1`
		_, err := s.pool.Exec(ctx, query, *record.BusinessID, time.Now())
		return err
	}
	return nil
}

func (s *ApprovalService) processLeaveApproval(ctx context.Context, record *ApprovalRecord) error {
	// Handle leave approval logic
	return nil
}

func (s *ApprovalService) processRecruitmentApproval(ctx context.Context, record *ApprovalRecord) error {
	// Handle recruitment approval logic
	return nil
}

// Database operations

func (s *ApprovalService) createApprovalRecord(ctx context.Context, record *ApprovalRecord) error {
	query := `
		INSERT INTO wecom_approvals (approval_type, sp_no, template_id, initiator_id, initiator_wx_id,
			status, business_id, business_type, title, form_data, submitted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := s.pool.QueryRow(ctx, query,
		record.ApprovalType, record.SpNo, record.TemplateID, record.InitiatorID, record.InitiatorWxID,
		record.Status, record.BusinessID, record.BusinessType, record.Title, record.FormData,
		record.SubmittedAt, now,
	).Scan(&record.ID, &record.CreatedAt, &record.UpdatedAt)

	return err
}

func (s *ApprovalService) getApprovalByID(ctx context.Context, id int) (*ApprovalRecord, error) {
	query := `
		SELECT id, approval_type, sp_no, template_id, initiator_id, initiator_wx_id, status,
			business_id, business_type, title, form_data, submitted_at, approved_at,
			callback_data, created_at, updated_at
		FROM wecom_approvals WHERE id = $1
	`

	record := &ApprovalRecord{}
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&record.ID, &record.ApprovalType, &record.SpNo, &record.TemplateID,
		&record.InitiatorID, &record.InitiatorWxID, &record.Status,
		&record.BusinessID, &record.BusinessType, &record.Title, &record.FormData,
		&record.SubmittedAt, &record.ApprovedAt, &record.CallbackData,
		&record.CreatedAt, &record.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return record, nil
}

func (s *ApprovalService) getApprovalBySpNo(ctx context.Context, spNo string) (*ApprovalRecord, error) {
	query := `
		SELECT id, approval_type, sp_no, template_id, initiator_id, initiator_wx_id, status,
			business_id, business_type, title, form_data, submitted_at, approved_at,
			callback_data, created_at, updated_at
		FROM wecom_approvals WHERE sp_no = $1
	`

	record := &ApprovalRecord{}
	err := s.pool.QueryRow(ctx, query, spNo).Scan(
		&record.ID, &record.ApprovalType, &record.SpNo, &record.TemplateID,
		&record.InitiatorID, &record.InitiatorWxID, &record.Status,
		&record.BusinessID, &record.BusinessType, &record.Title, &record.FormData,
		&record.SubmittedAt, &record.ApprovedAt, &record.CallbackData,
		&record.CreatedAt, &record.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return record, nil
}

func (s *ApprovalService) updateApprovalRecord(ctx context.Context, record *ApprovalRecord) error {
	query := `
		UPDATE wecom_approvals SET status = $2, approved_at = $3, callback_data = $4, updated_at = $5
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		record.ID, record.Status, record.ApprovedAt, record.CallbackData, time.Now(),
	)
	return err
}

func (s *ApprovalService) listApprovals(ctx context.Context, filter *ApprovalFilter) ([]*ApprovalRecord, int, error) {
	// Build query conditions
	conditions := make([]string, 0)
	args := make([]any, 0)
	argIndex := 1

	if filter.ApprovalType != "" {
		conditions = append(conditions, fmt.Sprintf("approval_type = $%d", argIndex))
		args = append(args, filter.ApprovalType)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIndex))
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

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM wecom_approvals %s", whereClause)
	var total int
	err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	// List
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
		SELECT id, approval_type, sp_no, template_id, initiator_id, initiator_wx_id, status,
			business_id, business_type, title, form_data, submitted_at, approved_at,
			callback_data, created_at, updated_at
		FROM wecom_approvals %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := s.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	records := make([]*ApprovalRecord, 0)
	for rows.Next() {
		record := &ApprovalRecord{}
		err := rows.Scan(
			&record.ID, &record.ApprovalType, &record.SpNo, &record.TemplateID,
			&record.InitiatorID, &record.InitiatorWxID, &record.Status,
			&record.BusinessID, &record.BusinessType, &record.Title, &record.FormData,
			&record.SubmittedAt, &record.ApprovedAt, &record.CallbackData,
			&record.CreatedAt, &record.UpdatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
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