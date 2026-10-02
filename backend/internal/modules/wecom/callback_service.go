package wecom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CallbackService handles WeCom callback processing with idempotency
type CallbackService struct {
	pool             *pgxpool.Pool
	approvalService  *ApprovalService
	orgSyncService   *OrgSyncService
}

func NewCallbackService(pool *pgxpool.Pool, approvalService *ApprovalService, orgSyncService *OrgSyncService) *CallbackService {
	return &CallbackService{
		pool:            pool,
		approvalService: approvalService,
		orgSyncService:  orgSyncService,
	}
}

// CallbackEvent represents a WeCom callback event
type CallbackEvent struct {
	ID            int        `json:"id"`
	EventID       *string    `json:"event_id,omitempty"` // WeCom event ID for deduplication
	EventType     string     `json:"event_type"`
	EventKey      *string    `json:"event_key,omitempty"`
	RawPayload    string     `json:"raw_payload"`
	ProcessStatus string     `json:"process_status"` // pending, processing, processed, failed
	ErrorMessage  *string    `json:"error_message,omitempty"`
	RetryCount    int        `json:"retry_count"`
	ReceivedAt    time.Time  `json:"received_at"`
	ProcessedAt   *time.Time `json:"processed_at,omitempty"`
}

// ProcessCallback handles a WeCom callback with idempotency check
func (s *CallbackService) ProcessCallback(ctx context.Context, eventType, eventID string, payload []byte) error {
	// Check for duplicate event (idempotency)
	if eventID != "" {
		existing, err := s.getCallbackEventByEventID(ctx, eventID)
		if err != nil {
			return fmt.Errorf("failed to check for duplicate event: %w", err)
		}
		if existing != nil {
			// Event already processed or being processed
			if existing.ProcessStatus == "processed" {
				// Already successfully processed, skip
				return nil
			}
			if existing.ProcessStatus == "processing" {
				// Currently being processed, skip to avoid race condition
				return errors.New("event is being processed")
			}
			if existing.ProcessStatus == "failed" && existing.RetryCount >= 3 {
				// Failed too many times, skip
				return errors.New("event failed after max retries")
			}
			// Retry failed event
			return s.retryEvent(ctx, existing, payload)
		}
	}

	// Create new callback event record
	event := &CallbackEvent{
		EventType:     eventType,
		RawPayload:    string(payload),
		ProcessStatus: "pending",
		ReceivedAt:    time.Now(),
	}
	if eventID != "" {
		event.EventID = &eventID
	}

	err := s.createCallbackEvent(ctx, event)
	if err != nil {
		return fmt.Errorf("failed to create callback event: %w", err)
	}

	// Process the event
	return s.processEvent(ctx, event, payload)
}

// processEvent processes the callback event based on type
func (s *CallbackService) processEvent(ctx context.Context, event *CallbackEvent, payload []byte) error {
	// Mark as processing
	event.ProcessStatus = "processing"
	s.updateCallbackEventStatus(ctx, event)

	var err error

	switch event.EventType {
	case "approval_status_change":
		err = s.handleApprovalCallback(ctx, payload)
	case "change_contact":
		err = s.handleContactChange(ctx, payload)
	case "change_external_contact":
		err = s.handleExternalContactChange(ctx, payload)
	default:
		// Unknown event type, mark as processed but log
		event.ProcessStatus = "processed"
		now := time.Now()
		event.ProcessedAt = &now
		s.updateCallbackEventStatus(ctx, event)
		return nil
	}

	now := time.Now()
	event.ProcessedAt = &now

	if err != nil {
		event.ProcessStatus = "failed"
		errMsg := err.Error()
		event.ErrorMessage = &errMsg
		event.RetryCount++
	} else {
		event.ProcessStatus = "processed"
	}

	s.updateCallbackEventStatus(ctx, event)
	return err
}

// retryEvent retries a failed event
func (s *CallbackService) retryEvent(ctx context.Context, event *CallbackEvent, payload []byte) error {
	event.RetryCount++
	s.updateCallbackEventStatus(ctx, event)
	return s.processEvent(ctx, event, []byte(event.RawPayload))
}

// handleApprovalCallback handles approval status change callback
func (s *CallbackService) handleApprovalCallback(ctx context.Context, payload []byte) error {
	var req ApprovalCallbackRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return fmt.Errorf("failed to parse approval callback: %w", err)
	}
	return s.approvalService.HandleCallback(ctx, &req)
}

// handleContactChange handles contact change callback (department/user sync)
func (s *CallbackService) handleContactChange(ctx context.Context, payload []byte) error {
	// Parse change type
	var changeReq struct {
		ChangeType string `json:"ChangeType"`
	}
	if err := json.Unmarshal(payload, &changeReq); err != nil {
		return fmt.Errorf("failed to parse contact change: %w", err)
	}

	switch changeReq.ChangeType {
	case "create_user", "update_user", "delete_user":
		// Sync user changes
		_, err := s.orgSyncService.SyncEmployees(ctx, "wecom_callback")
		return err
	case "create_party", "update_party", "delete_party":
		// Sync department changes
		_, err := s.orgSyncService.SyncDepartments(ctx, "wecom_callback")
		return err
	}

	return nil
}

// handleExternalContactChange handles external contact change callback
func (s *CallbackService) handleExternalContactChange(ctx context.Context, payload []byte) error {
	// Handle external contact changes if needed
	return nil
}

// Database operations

func (s *CallbackService) createCallbackEvent(ctx context.Context, event *CallbackEvent) error {
	query := `
		INSERT INTO wecom_callback_events (event_id, event_type, event_key, raw_payload, process_status, error_message, retry_count, received_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, received_at
	`

	err := s.pool.QueryRow(ctx, query,
		event.EventID, event.EventType, event.EventKey, event.RawPayload,
		event.ProcessStatus, event.ErrorMessage, event.RetryCount, event.ReceivedAt,
	).Scan(&event.ID, &event.ReceivedAt)

	if err != nil {
		return fmt.Errorf("failed to create callback event: %w", err)
	}
	return nil
}

func (s *CallbackService) getCallbackEventByEventID(ctx context.Context, eventID string) (*CallbackEvent, error) {
	query := `
		SELECT id, event_id, event_type, event_key, raw_payload, process_status, error_message, retry_count, received_at, processed_at
		FROM wecom_callback_events
		WHERE event_id = $1
	`

	event := &CallbackEvent{}
	err := s.pool.QueryRow(ctx, query, eventID).Scan(
		&event.ID, &event.EventID, &event.EventType, &event.EventKey,
		&event.RawPayload, &event.ProcessStatus, &event.ErrorMessage,
		&event.RetryCount, &event.ReceivedAt, &event.ProcessedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get callback event: %w", err)
	}
	return event, nil
}

func (s *CallbackService) updateCallbackEventStatus(ctx context.Context, event *CallbackEvent) error {
	query := `
		UPDATE wecom_callback_events
		SET process_status = $2, error_message = $3, retry_count = $4, processed_at = $5
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		event.ID, event.ProcessStatus, event.ErrorMessage, event.RetryCount, event.ProcessedAt,
	)
	return err
}

// GetCallbackEvent retrieves a callback event by ID
func (s *CallbackService) GetCallbackEvent(ctx context.Context, id int) (*CallbackEvent, error) {
	query := `
		SELECT id, event_id, event_type, event_key, raw_payload, process_status, error_message, retry_count, received_at, processed_at
		FROM wecom_callback_events
		WHERE id = $1
	`

	event := &CallbackEvent{}
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&event.ID, &event.EventID, &event.EventType, &event.EventKey,
		&event.RawPayload, &event.ProcessStatus, &event.ErrorMessage,
		&event.RetryCount, &event.ReceivedAt, &event.ProcessedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get callback event: %w", err)
	}
	return event, nil
}

// ListCallbackEvents lists callback events with filtering
func (s *CallbackService) ListCallbackEvents(ctx context.Context, eventType string, status string, limit int) ([]*CallbackEvent, error) {
	conditions := make([]string, 0)
	args := make([]any, 0)
	argIndex := 1

	if eventType != "" {
		conditions = append(conditions, fmt.Sprintf("event_type = $%d", argIndex))
		args = append(args, eventType)
		argIndex++
	}
	if status != "" {
		conditions = append(conditions, fmt.Sprintf("process_status = $%d", argIndex))
		args = append(args, status)
		argIndex++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + joinStrings(conditions, " AND ")
	}

	if limit <= 0 {
		limit = 50
	}
	args = append(args, limit)

	query := fmt.Sprintf(`
		SELECT id, event_id, event_type, event_key, raw_payload, process_status, error_message, retry_count, received_at, processed_at
		FROM wecom_callback_events
		%s
		ORDER BY received_at DESC
		LIMIT $%d
	`, whereClause, argIndex)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list callback events: %w", err)
	}
	defer rows.Close()

	events := make([]*CallbackEvent, 0)
	for rows.Next() {
		event := &CallbackEvent{}
		err := rows.Scan(
			&event.ID, &event.EventID, &event.EventType, &event.EventKey,
			&event.RawPayload, &event.ProcessStatus, &event.ErrorMessage,
			&event.RetryCount, &event.ReceivedAt, &event.ProcessedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan callback event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}
