package wecom

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NotificationService handles WeCom notifications. Records are persisted to the
// real `notifications` table (see migrations/000006_wecom.up.sql), which stores
// WeCom user/department/tag IDs as text[] and the current user as `created_by`.
type NotificationService struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewNotificationService(client *client.Client, pool *pgxpool.Pool) *NotificationService {
	return &NotificationService{client: client, pool: pool}
}

// SendNotification sends a notification via WeCom and records the outcome.
func (s *NotificationService) SendNotification(ctx context.Context, req *SendNotificationRequest, createdBy *int) (*Notification, error) {
	if len(req.ToUserids) == 0 && len(req.ToPartyids) == 0 && len(req.ToTagids) == 0 {
		return nil, ErrNotificationNoRecipients
	}
	if req.ToUserids == nil {
		req.ToUserids = []string{} // to_userids is NOT NULL: a message to departments or tags only has none
	}
	switch req.NotificationType {
	case "", "text", "markdown", "template_card", "textcard": // the types sent below ("" is text)
	default:
		return nil, ErrNotificationTypeInvalid
	}
	nType := req.NotificationType
	if nType == "" {
		nType = "text"
	}

	notification := &Notification{
		NotificationType: nType,
		ToUsers:          req.ToUserids,
		ToParties:        req.ToPartyids,
		ToTags:           req.ToTagids,
		Content:          req.Content,
		SendStatus:       "pending",
		CreatedBy:        createdBy,
	}
	if req.Title != "" {
		notification.Title = &req.Title
	}

	if err := s.createNotificationRecord(ctx, notification); err != nil {
		return nil, fmt.Errorf("failed to create notification record: %w", err)
	}

	// Numeric entries are internal employee IDs; resolve them to WeCom user IDs.
	wxUserIDs := s.convertToWxUserIDs(ctx, req.ToUserids)

	var sendErr error
	switch nType {
	case "markdown":
		sendErr = s.sendMarkdownMessage(ctx, wxUserIDs, req.ToPartyids, req.ToTagids, req.Title, req.Content)
	case "template_card", "textcard":
		sendErr = s.sendCardMessage(ctx, wxUserIDs, req.ToPartyids, req.ToTagids, req.Title, req.Content)
	default:
		sendErr = s.sendTextMessage(ctx, wxUserIDs, req.ToPartyids, req.ToTagids, req.Content)
	}

	now := time.Now()
	if sendErr != nil {
		notification.SendStatus = "failed"
		errMsg := sendErr.Error()
		notification.ErrorMessage = &errMsg
	} else {
		notification.SendStatus = "sent"
		notification.SentAt = &now
	}

	if err := s.updateNotificationRecord(ctx, notification); err != nil {
		return nil, fmt.Errorf("failed to update notification record: %w", err)
	}

	return notification, classifyWeComError(sendErr)
}

// GetNotification retrieves a notification
func (s *NotificationService) GetNotification(ctx context.Context, id int) (*Notification, error) {
	return s.getNotificationByID(ctx, id)
}

// ListNotifications lists notifications
func (s *NotificationService) ListNotifications(ctx context.Context, page, pageSize int) ([]*Notification, int, error) {
	return s.listNotifications(ctx, page, pageSize)
}

// Helper methods

func (s *NotificationService) convertToWxUserIDs(ctx context.Context, userIDs []string) []string {
	wxIDs := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		if isNumeric(id) {
			wxID, err := s.getEmployeeWxUserID(ctx, parseInt(id))
			if err == nil && wxID != "" {
				wxIDs = append(wxIDs, wxID)
			}
			continue
		}
		wxIDs = append(wxIDs, id)
	}
	return wxIDs
}

func (s *NotificationService) getEmployeeWxUserID(ctx context.Context, employeeID int) (string, error) {
	query := `
		SELECT COALESCE(
			NULLIF(e.wecom_userid, ''),
			(SELECT pc.wecom_id FROM wecom_sync_pending_changes pc
			 WHERE pc.entity_type = 'employee' AND pc.local_entity_id = e.id AND pc.change_type <> 'delete'
			 ORDER BY pc.id DESC LIMIT 1)
		)
		FROM employees e
		WHERE e.id = $1 AND e.deleted_at IS NULL
	`
	var wxUserID *string
	err := s.pool.QueryRow(ctx, query, employeeID).Scan(&wxUserID)
	if err != nil || wxUserID == nil {
		return "", err
	}
	return *wxUserID, nil
}

func (s *NotificationService) sendTextMessage(ctx context.Context, toUsers, toParties, toTags []string, content string) error {
	req := map[string]interface{}{
		"msgtype": "text",
		"text":    map[string]string{"content": content},
	}
	applyWeComTarget(req, toUsers, toParties, toTags)
	return s.postMessage(ctx, req)
}

func (s *NotificationService) sendMarkdownMessage(ctx context.Context, toUsers, toParties, toTags []string, title, content string) error {
	md := content
	if title != "" {
		md = fmt.Sprintf("**%s**\n\n%s", title, content)
	}
	req := map[string]interface{}{
		"msgtype":  "markdown",
		"markdown": map[string]string{"content": md},
	}
	applyWeComTarget(req, toUsers, toParties, toTags)
	return s.postMessage(ctx, req)
}

func (s *NotificationService) sendCardMessage(ctx context.Context, toUsers, toParties, toTags []string, title, content string) error {
	req := map[string]interface{}{
		"msgtype": "textcard",
		"textcard": map[string]string{
			"title":       title,
			"description": content,
		},
	}
	applyWeComTarget(req, toUsers, toParties, toTags)
	return s.postMessage(ctx, req)
}

func applyWeComTarget(req map[string]interface{}, toUsers, toParties, toTags []string) {
	if len(toUsers) > 0 {
		req["touser"] = strings.Join(toUsers, "|")
	}
	if len(toParties) > 0 {
		req["toparty"] = strings.Join(toParties, "|")
	}
	if len(toTags) > 0 {
		req["totag"] = strings.Join(toTags, "|")
	}
}

func (s *NotificationService) postMessage(ctx context.Context, req map[string]interface{}) error {
	var result client.APIResponse
	if err := s.client.Post(ctx, "/message/send", req, &result); err != nil {
		return err
	}
	if !result.IsSuccess() {
		return errors.New(result.Error())
	}
	return nil
}

// Database operations

func (s *NotificationService) createNotificationRecord(ctx context.Context, notification *Notification) error {
	query := `
		INSERT INTO notifications (notification_type, to_userids, to_partyids, to_tagids,
			content, title, send_status, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at
	`

	return s.pool.QueryRow(ctx, query,
		notification.NotificationType, notification.ToUsers, notification.ToParties,
		notification.ToTags, notification.Content, notification.Title,
		notification.SendStatus, notification.CreatedBy, time.Now(),
	).Scan(&notification.ID, &notification.CreatedAt)
}

func (s *NotificationService) getNotificationByID(ctx context.Context, id int) (*Notification, error) {
	query := `
		SELECT id, notification_type, to_userids, to_partyids, to_tagids, content, title,
			send_status, error_message, sent_at, created_by, created_at
		FROM notifications WHERE id = $1
	`

	notification := &Notification{}
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&notification.ID, &notification.NotificationType, &notification.ToUsers,
		&notification.ToParties, &notification.ToTags, &notification.Content,
		&notification.Title, &notification.SendStatus, &notification.ErrorMessage,
		&notification.SentAt, &notification.CreatedBy, &notification.CreatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return notification, nil
}

func (s *NotificationService) updateNotificationRecord(ctx context.Context, notification *Notification) error {
	query := `UPDATE notifications SET send_status = $2, sent_at = $3, error_message = $4 WHERE id = $1`
	_, err := s.pool.Exec(ctx, query,
		notification.ID, notification.SendStatus, notification.SentAt, notification.ErrorMessage,
	)
	return err
}

func (s *NotificationService) listNotifications(ctx context.Context, page, pageSize int) ([]*Notification, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM notifications").Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	query := `
		SELECT id, notification_type, to_userids, to_partyids, to_tagids, content, title,
			send_status, error_message, sent_at, created_by, created_at
		FROM notifications ORDER BY created_at DESC LIMIT $1 OFFSET $2
	`

	rows, err := s.pool.Query(ctx, query, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	notifications := make([]*Notification, 0)
	for rows.Next() {
		notification := &Notification{}
		if err := rows.Scan(
			&notification.ID, &notification.NotificationType, &notification.ToUsers,
			&notification.ToParties, &notification.ToTags, &notification.Content,
			&notification.Title, &notification.SendStatus, &notification.ErrorMessage,
			&notification.SentAt, &notification.CreatedBy, &notification.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		notifications = append(notifications, notification)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return notifications, total, nil
}

// Utility functions

func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}

func parseInt(s string) int {
	var result int
	for _, c := range s {
		result = result*10 + int(c-'0')
	}
	return result
}
