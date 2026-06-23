package wecom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NotificationService handles WeCom notifications
type NotificationService struct {
	client *client.Client
	pool   *pgxpool.Pool
}

func NewNotificationService(client *client.Client, pool *pgxpool.Pool) *NotificationService {
	return &NotificationService{client: client, pool: pool}
}

// SendNotification sends a notification via WeCom
func (s *NotificationService) SendNotification(ctx context.Context, req *SendNotificationRequest) (*Notification, error) {
	notification := &Notification{
		Type:      req.Type,
		ToUsers:   req.ToUsers,
		ToParties: req.ToParties,
		Title:     req.Title,
		Content:   req.Content,
		Status:    "pending",
	}

	if req.URL != "" {
		notification.URL = &req.URL
	}

	// Save notification record
	err := s.createNotificationRecord(ctx, notification)
	if err != nil {
		return nil, fmt.Errorf("failed to create notification record: %w", err)
	}

	// Convert employee IDs to WeCom user IDs if needed
	wxUserIDs := s.convertToWxUserIDs(ctx, req.ToUsers)

	// Send via WeCom
	var sendErr error
	switch req.Type {
	case "message":
		sendErr = s.sendTextMessage(ctx, wxUserIDs, req.ToParties, req.Content)
	case "card":
		sendErr = s.sendCardMessage(ctx, wxUserIDs, req.ToParties, req.Title, req.Content, req.URL)
	case "announcement":
		sendErr = s.sendAnnouncement(ctx, wxUserIDs, req.ToParties, req.Title, req.Content)
	default:
		sendErr = s.sendTextMessage(ctx, wxUserIDs, req.ToParties, req.Content)
	}

	// Update notification status
	now := time.Now()
	if sendErr != nil {
		notification.Status = "failed"
		errMsg := sendErr.Error()
		notification.ErrorMsg = &errMsg
	} else {
		notification.Status = "sent"
		notification.SentAt = &now
	}

	s.updateNotificationRecord(ctx, notification)

	return notification, sendErr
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
	wxIDs := make([]string, 0)
	for _, id := range userIDs {
		// If it looks like an employee ID (numeric), convert to wx_userid
		if isNumeric(id) {
			employeeID := parseInt(id)
			wxID, err := s.getEmployeeWxUserID(ctx, employeeID)
			if err == nil {
				wxIDs = append(wxIDs, wxID)
			}
		} else {
			// Already a WeCom user ID
			wxIDs = append(wxIDs, id)
		}
	}
	return wxIDs
}

func (s *NotificationService) getEmployeeWxUserID(ctx context.Context, employeeID int) (string, error) {
	query := `SELECT wx_userid FROM employees WHERE id = $1 AND deleted_at IS NULL`
	var wxUserID string
	err := s.pool.QueryRow(ctx, query, employeeID).Scan(&wxUserID)
	if err != nil {
		return "", err
	}
	return wxUserID, nil
}

func (s *NotificationService) sendTextMessage(ctx context.Context, toUsers []string, toParties []int, content string) error {
	req := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]string{
			"content": content,
		},
	}

	if len(toUsers) > 0 {
		req["touser"] = strings.Join(toUsers, "|")
	}
	if len(toParties) > 0 {
		req["toparty"] = joinInts(toParties, "|")
	}

	var result client.APIResponse
	err := s.client.Post(ctx, "/message/send", req, &result)
	if err != nil {
		return err
	}
	if !result.IsSuccess() {
		return errors.New(result.Error())
	}
	return nil
}

func (s *NotificationService) sendCardMessage(ctx context.Context, toUsers []string, toParties []int, title, content, url string) error {
	req := map[string]interface{}{
		"msgtype": "textcard",
		"textcard": map[string]string{
			"title":       title,
			"description": content,
			"url":         url,
			"btntxt":      "查看详情",
		},
	}

	if len(toUsers) > 0 {
		req["touser"] = strings.Join(toUsers, "|")
	}
	if len(toParties) > 0 {
		req["toparty"] = joinInts(toParties, "|")
	}

	var result client.APIResponse
	err := s.client.Post(ctx, "/message/send", req, &result)
	if err != nil {
		return err
	}
	if !result.IsSuccess() {
		return errors.New(result.Error())
	}
	return nil
}

func (s *NotificationService) sendAnnouncement(ctx context.Context, toUsers []string, toParties []int, title, content string) error {
	// Announcement uses text message with formatted content
	fullContent := fmt.Sprintf("【%s】\n\n%s", title, content)
	return s.sendTextMessage(ctx, toUsers, toParties, fullContent)
}

// Database operations

func (s *NotificationService) createNotificationRecord(ctx context.Context, notification *Notification) error {
	toUsersJSON, _ := json.Marshal(notification.ToUsers)
	toPartiesJSON, _ := json.Marshal(notification.ToParties)

	query := `
		INSERT INTO wecom_notifications (type, to_users, to_parties, title, content, url, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at
	`

	err := s.pool.QueryRow(ctx, query,
		notification.Type, toUsersJSON, toPartiesJSON, notification.Title,
		notification.Content, notification.URL, notification.Status, time.Now(),
	).Scan(&notification.ID, &notification.CreatedAt)

	return err
}

func (s *NotificationService) getNotificationByID(ctx context.Context, id int) (*Notification, error) {
	query := `
		SELECT id, type, to_users, to_parties, title, content, url, sent_at, status, error_msg, created_at
		FROM wecom_notifications WHERE id = $1
	`

	notification := &Notification{}
	var toUsersJSON, toPartiesJSON []byte
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&notification.ID, &notification.Type, &toUsersJSON, &toPartiesJSON,
		&notification.Title, &notification.Content, &notification.URL,
		&notification.SentAt, &notification.Status, &notification.ErrorMsg, &notification.CreatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	json.Unmarshal(toUsersJSON, &notification.ToUsers)
	json.Unmarshal(toPartiesJSON, &notification.ToParties)

	return notification, nil
}

func (s *NotificationService) updateNotificationRecord(ctx context.Context, notification *Notification) error {
	query := `UPDATE wecom_notifications SET status = $2, sent_at = $3, error_msg = $4 WHERE id = $1`
	_, err := s.pool.Exec(ctx, query,
		notification.ID, notification.Status, notification.SentAt, notification.ErrorMsg,
	)
	return err
}

func (s *NotificationService) listNotifications(ctx context.Context, page, pageSize int) ([]*Notification, int, error) {
	// Count
	var total int
	err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM wecom_notifications").Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	// List
	offset := (page - 1) * pageSize
	query := `
		SELECT id, type, to_users, to_parties, title, content, url, sent_at, status, error_msg, created_at
		FROM wecom_notifications ORDER BY created_at DESC LIMIT $1 OFFSET $2
	`

	rows, err := s.pool.Query(ctx, query, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	notifications := make([]*Notification, 0)
	for rows.Next() {
		notification := &Notification{}
		var toUsersJSON, toPartiesJSON []byte
		err := rows.Scan(
			&notification.ID, &notification.Type, &toUsersJSON, &toPartiesJSON,
			&notification.Title, &notification.Content, &notification.URL,
			&notification.SentAt, &notification.Status, &notification.ErrorMsg, &notification.CreatedAt,
		)
		if err != nil {
			return nil, 0, err
		}

		json.Unmarshal(toUsersJSON, &notification.ToUsers)
		json.Unmarshal(toPartiesJSON, &notification.ToParties)
		notifications = append(notifications, notification)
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

func joinInts(ints []int, sep string) string {
	var parts []string
	for _, i := range ints {
		parts = append(parts, fmt.Sprintf("%d", i))
	}
	return strings.Join(parts, sep)
}