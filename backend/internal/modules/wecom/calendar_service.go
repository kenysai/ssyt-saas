package wecom

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CalendarService handles calendar events. It is a purely local event store —
// the WeCom client exposes no calendar API, so events live only in
// `calendar_events` / `calendar_event_attendees` (see
// migrations/000006_wecom.up.sql).
type CalendarService struct {
	pool *pgxpool.Pool
}

func NewCalendarService(pool *pgxpool.Pool) *CalendarService {
	return &CalendarService{pool: pool}
}

// CreateEvent creates a calendar event
func (s *CalendarService) CreateEvent(ctx context.Context, req *CreateCalendarEventRequest) (*CalendarEvent, error) {
	startTime, err := time.Parse(time.RFC3339, req.StartTime)
	if err != nil {
		return nil, ErrEventTimeInvalid.With("field", "start_time")
	}
	endTime, err := time.Parse(time.RFC3339, req.EndTime)
	if err != nil {
		return nil, ErrEventTimeInvalid.With("field", "end_time")
	}

	event := &CalendarEvent{
		Title:        req.Title,
		StartTime:    startTime,
		EndTime:      endTime,
		OrganizerID:  req.OrganizerID,
		Status:       "scheduled",
		ReminderMinutes: 15,
		Attendees:    make([]CalendarAttendee, 0),
	}

	if req.Description != "" {
		event.Description = &req.Description
	}
	if req.Location != "" {
		event.Location = &req.Location
	}

	// The organizer and every attendee must be live employees; the event and its attendees are stored together.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if ok, err := employeeExists(ctx, tx, req.OrganizerID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrEventOrganizerNotFound
	}
	if err = s.createEventRecord(ctx, tx, event); err != nil {
		return nil, fmt.Errorf("failed to create event: %w", err)
	}
	seen := map[int]bool{}
	for _, attendeeID := range req.AttendeeIDs {
		if seen[attendeeID] {
			continue
		}
		seen[attendeeID] = true
		attendee := CalendarAttendee{EventID: event.ID, EmployeeID: attendeeID, ResponseStatus: "pending"}
		if err := addEventAttendee(ctx, tx, &attendee); err != nil {
			return nil, err
		}
		event.Attendees = append(event.Attendees, attendee)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return event, nil
}

// employeeExists reports whether the employee exists and is not deleted.
func employeeExists(ctx context.Context, q pgx.Tx, id int) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE id = $1 AND deleted_at IS NULL)`, id).Scan(&ok)
	return ok, err
}

// GetEvent retrieves a calendar event
func (s *CalendarService) GetEvent(ctx context.Context, id int) (*CalendarEvent, error) {
	event, err := s.getEventByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, ErrEventNotFound
	}

	attendees, err := s.getEventAttendees(ctx, id)
	if err != nil {
		return nil, err
	}
	event.Attendees = attendees

	return event, nil
}

// ListEvents lists calendar events with filtering
func (s *CalendarService) ListEvents(ctx context.Context, filter *CalendarEventFilter) (*CalendarEventListResponse, error) {
	events, total, err := s.listEvents(ctx, filter)
	if err != nil {
		return nil, err
	}

	for _, event := range events {
		attendees, err := s.getEventAttendees(ctx, event.ID)
		if err != nil {
			return nil, err
		}
		event.Attendees = attendees
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	return &CalendarEventListResponse{
		Items:    events,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// UpdateEvent updates a calendar event
func (s *CalendarService) UpdateEvent(ctx context.Context, id int, req *CreateCalendarEventRequest) (*CalendarEvent, error) {
	event, err := s.getEventByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, ErrEventNotFound
	}

	if event.Status == "completed" {
		return nil, ErrEventCompleted
	}

	if req.Title != "" {
		event.Title = req.Title
	}
	if req.Description != "" {
		event.Description = &req.Description
	}
	if req.Location != "" {
		event.Location = &req.Location
	}
	if req.StartTime != "" {
		t, err := time.Parse(time.RFC3339, req.StartTime)
		if err != nil {
			return nil, ErrEventTimeInvalid.With("field", "start_time")
		}
		event.StartTime = t
	}
	if req.EndTime != "" {
		t, err := time.Parse(time.RFC3339, req.EndTime)
		if err != nil {
			return nil, ErrEventTimeInvalid.With("field", "end_time")
		}
		event.EndTime = t
	}

	if err = s.updateEventRecord(ctx, event); err != nil {
		return nil, fmt.Errorf("failed to update event: %w", err)
	}

	return event, nil
}

// CancelEvent cancels a calendar event
func (s *CalendarService) CancelEvent(ctx context.Context, id int) error {
	event, err := s.getEventByID(ctx, id)
	if err != nil {
		return err
	}
	if event == nil {
		return ErrEventNotFound
	}

	if event.Status == "completed" {
		return ErrEventCompleted
	}

	event.Status = "cancelled"
	return s.updateEventRecord(ctx, event)
}

// CompleteEvent marks an event as completed
func (s *CalendarService) CompleteEvent(ctx context.Context, id int) error {
	event, err := s.getEventByID(ctx, id)
	if err != nil {
		return err
	}
	if event == nil {
		return ErrEventNotFound
	}

	event.Status = "completed"
	return s.updateEventRecord(ctx, event)
}

// AddAttendee adds an attendee to an event; adding someone who already attends changes nothing.
func (s *CalendarService) AddAttendee(ctx context.Context, eventID int, employeeID int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var live bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM calendar_events WHERE id = $1 AND deleted_at IS NULL)`, eventID).Scan(&live); err != nil {
		return err
	}
	if !live {
		return ErrEventNotFound
	}
	attendee := CalendarAttendee{EventID: eventID, EmployeeID: employeeID, ResponseStatus: "pending"}
	if err := addEventAttendee(ctx, tx, &attendee); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RemoveAttendee removes an attendee from an event
func (s *CalendarService) RemoveAttendee(ctx context.Context, eventID int, employeeID int) error {
	query := `DELETE FROM calendar_event_attendees WHERE event_id = $1 AND employee_id = $2`
	_, err := s.pool.Exec(ctx, query, eventID, employeeID)
	return err
}

// UpdateAttendeeStatus updates attendee's response status
func (s *CalendarService) UpdateAttendeeStatus(ctx context.Context, eventID int, employeeID int, status string) error {
	query := `UPDATE calendar_event_attendees SET response_status = $3, responded_at = $4 WHERE event_id = $1 AND employee_id = $2`
	_, err := s.pool.Exec(ctx, query, eventID, employeeID, status, time.Now())
	return err
}

// GetEmployeeUpcomingEvents gets upcoming events for an employee
func (s *CalendarService) GetEmployeeUpcomingEvents(ctx context.Context, employeeID int) ([]*CalendarEvent, error) {
	query := `
		SELECT e.id, e.title, e.description, e.start_time, e.end_time, e.location,
			e.organizer_id, e.status, e.wecom_calendar_id, e.created_at, e.updated_at
		FROM calendar_events e
		JOIN calendar_event_attendees a ON e.id = a.event_id
		WHERE a.employee_id = $1 AND e.status = 'scheduled' AND e.start_time > $2
			AND e.deleted_at IS NULL
		ORDER BY e.start_time
	`

	rows, err := s.pool.Query(ctx, query, employeeID, time.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]*CalendarEvent, 0)
	for rows.Next() {
		event, err := scanCalendarEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}

// Database operations

func scanCalendarEvent(row pgx.Row) (*CalendarEvent, error) {
	event := &CalendarEvent{}
	err := row.Scan(
		&event.ID, &event.Title, &event.Description, &event.StartTime, &event.EndTime,
		&event.Location, &event.OrganizerID, &event.Status,
		&event.WecomCalendarID, &event.CreatedAt, &event.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return event, nil
}

func (s *CalendarService) createEventRecord(ctx context.Context, tx pgx.Tx, event *CalendarEvent) error {
	query := `
		INSERT INTO calendar_events (title, description, start_time, end_time, location,
			organizer_id, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	return tx.QueryRow(ctx, query,
		event.Title, event.Description, event.StartTime, event.EndTime, event.Location,
		event.OrganizerID, event.Status, now,
	).Scan(&event.ID, &event.CreatedAt, &event.UpdatedAt)
}

func (s *CalendarService) getEventByID(ctx context.Context, id int) (*CalendarEvent, error) {
	query := `
		SELECT id, title, description, start_time, end_time, location,
			organizer_id, status, wecom_calendar_id, created_at, updated_at
		FROM calendar_events WHERE id = $1 AND deleted_at IS NULL
	`
	event, err := scanCalendarEvent(s.pool.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // the callers answer ErrEventNotFound
	}
	return event, err
}

func (s *CalendarService) updateEventRecord(ctx context.Context, event *CalendarEvent) error {
	query := `
		UPDATE calendar_events SET title = $2, description = $3, start_time = $4, end_time = $5,
			location = $6, status = $7, updated_at = $8
		WHERE id = $1 AND deleted_at IS NULL
	`
	_, err := s.pool.Exec(ctx, query,
		event.ID, event.Title, event.Description, event.StartTime, event.EndTime,
		event.Location, event.Status, time.Now(),
	)
	return err
}

func (s *CalendarService) listEvents(ctx context.Context, filter *CalendarEventFilter) ([]*CalendarEvent, int, error) {
	conditions := []string{"deleted_at IS NULL"}
	args := make([]any, 0)
	argIndex := 1

	if filter.OrganizerID != nil {
		conditions = append(conditions, fmt.Sprintf("organizer_id = $%d", argIndex))
		args = append(args, *filter.OrganizerID)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}
	if filter.StartDate != "" {
		conditions = append(conditions, fmt.Sprintf("start_time >= $%d", argIndex))
		t, _ := time.Parse("2006-01-02", filter.StartDate)
		args = append(args, t)
		argIndex++
	}
	if filter.EndDate != "" {
		conditions = append(conditions, fmt.Sprintf("end_time <= $%d", argIndex))
		t, _ := time.Parse("2006-01-02", filter.EndDate)
		args = append(args, t)
		argIndex++
	}

	whereClause := "WHERE " + strings.Join(conditions, " AND ")

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM calendar_events %s", whereClause)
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
		SELECT id, title, description, start_time, end_time, location,
			organizer_id, status, wecom_calendar_id, created_at, updated_at
		FROM calendar_events %s ORDER BY start_time LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := s.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	events := make([]*CalendarEvent, 0)
	for rows.Next() {
		event, err := scanCalendarEvent(rows)
		if err != nil {
			return nil, 0, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return events, total, nil
}

// addEventAttendee stores an attendee who must be a live employee (ErrEventAttendeeNotFound {id} otherwise); an
// attendee already on the event is kept as is.
func addEventAttendee(ctx context.Context, tx pgx.Tx, attendee *CalendarAttendee) error {
	if ok, err := employeeExists(ctx, tx, attendee.EmployeeID); err != nil {
		return err
	} else if !ok {
		return ErrEventAttendeeNotFound.With("id", attendee.EmployeeID)
	}
	err := tx.QueryRow(ctx, `
		INSERT INTO calendar_event_attendees (event_id, employee_id, response_status)
		VALUES ($1, $2, $3)
		ON CONFLICT (event_id, employee_id) DO UPDATE SET event_id = EXCLUDED.event_id
		RETURNING id, response_status`,
		attendee.EventID, attendee.EmployeeID, attendee.ResponseStatus,
	).Scan(&attendee.ID, &attendee.ResponseStatus)
	if err != nil {
		return fmt.Errorf("failed to add attendee %d: %w", attendee.EmployeeID, err)
	}
	return nil
}

func (s *CalendarService) getEventAttendees(ctx context.Context, eventID int) ([]CalendarAttendee, error) {
	query := `
		SELECT id, event_id, employee_id, response_status, responded_at
		FROM calendar_event_attendees WHERE event_id = $1
	`

	rows, err := s.pool.Query(ctx, query, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	attendees := make([]CalendarAttendee, 0)
	for rows.Next() {
		a := CalendarAttendee{}
		if err := rows.Scan(&a.ID, &a.EventID, &a.EmployeeID, &a.ResponseStatus, &a.RespondedAt); err != nil {
			return nil, err
		}
		attendees = append(attendees, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return attendees, nil
}
