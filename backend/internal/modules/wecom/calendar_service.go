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

// CalendarService handles WeCom calendar integration
type CalendarService struct {
	pool *pgxpool.Pool
}

func NewCalendarService(pool *pgxpool.Pool) *CalendarService {
	return &CalendarService{pool: pool}
}

// CreateEvent creates a calendar event
func (s *CalendarService) CreateEvent(ctx context.Context, req *CreateCalendarEventRequest) (*CalendarEvent, error) {
	// Get organizer's WeCom user ID
	organizerWxID, err := s.getEmployeeWxUserID(ctx, req.OrganizerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get organizer wx user id: %w", err)
	}

	// Parse times
	startTime, err := time.Parse(time.RFC3339, req.StartTime)
	if err != nil {
		return nil, fmt.Errorf("invalid start_time format: %w", err)
	}
	endTime, err := time.Parse(time.RFC3339, req.EndTime)
	if err != nil {
		return nil, fmt.Errorf("invalid end_time format: %w", err)
	}

	// Create event record
	event := &CalendarEvent{
		Title:        req.Title,
		StartTime:    startTime,
		EndTime:      endTime,
		OrganizerID:  req.OrganizerID,
		OrganizerWxID: organizerWxID,
		Status:       "scheduled",
		Attendees:    make([]CalendarAttendee, 0),
	}

	if req.Description != "" {
		event.Description = &req.Description
	}
	if req.Location != "" {
		event.Location = &req.Location
	}

	// Save event
	err = s.createEventRecord(ctx, event)
	if err != nil {
		return nil, fmt.Errorf("failed to create event: %w", err)
	}

	// Add attendees
	for _, attendeeID := range req.AttendeeIDs {
		wxID, err := s.getEmployeeWxUserID(ctx, attendeeID)
		if err != nil {
			continue // Skip if no WeCom ID
		}

		attendee := CalendarAttendee{
			EventID:      event.ID,
			EmployeeID:   attendeeID,
			EmployeeWxID: wxID,
			Status:       "invited",
		}
		s.addEventAttendee(ctx, &attendee)
		event.Attendees = append(event.Attendees, attendee)
	}

	return event, nil
}

// GetEvent retrieves a calendar event
func (s *CalendarService) GetEvent(ctx context.Context, id int) (*CalendarEvent, error) {
	event, err := s.getEventByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, errors.New("event not found")
	}

	// Load attendees
	attendees, _ := s.getEventAttendees(ctx, id)
	event.Attendees = attendees

	return event, nil
}

// ListEvents lists calendar events with filtering
func (s *CalendarService) ListEvents(ctx context.Context, filter *CalendarEventFilter) (*CalendarEventListResponse, error) {
	events, total, err := s.listEvents(ctx, filter)
	if err != nil {
		return nil, err
	}

	// Load attendees for each event
	for _, event := range events {
		attendees, _ := s.getEventAttendees(ctx, event.ID)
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
		return nil, errors.New("event not found")
	}

	if event.Status == "completed" {
		return nil, errors.New("cannot update completed event")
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
			return nil, fmt.Errorf("invalid start_time: %w", err)
		}
		event.StartTime = t
	}
	if req.EndTime != "" {
		t, err := time.Parse(time.RFC3339, req.EndTime)
		if err != nil {
			return nil, fmt.Errorf("invalid end_time: %w", err)
		}
		event.EndTime = t
	}

	err = s.updateEventRecord(ctx, event)
	if err != nil {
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
		return errors.New("event not found")
	}

	if event.Status == "completed" {
		return errors.New("cannot cancel completed event")
	}

	event.Status = "canceled"
	return s.updateEventRecord(ctx, event)
}

// CompleteEvent marks an event as completed
func (s *CalendarService) CompleteEvent(ctx context.Context, id int) error {
	event, err := s.getEventByID(ctx, id)
	if err != nil {
		return err
	}
	if event == nil {
		return errors.New("event not found")
	}

	event.Status = "completed"
	return s.updateEventRecord(ctx, event)
}

// AddAttendee adds an attendee to an event
func (s *CalendarService) AddAttendee(ctx context.Context, eventID int, employeeID int) error {
	wxID, err := s.getEmployeeWxUserID(ctx, employeeID)
	if err != nil {
		return errors.New("employee has no WeCom user ID")
	}

	attendee := CalendarAttendee{
		EventID:      eventID,
		EmployeeID:   employeeID,
		EmployeeWxID: wxID,
		Status:       "invited",
	}

	return s.addEventAttendee(ctx, &attendee)
}

// RemoveAttendee removes an attendee from an event
func (s *CalendarService) RemoveAttendee(ctx context.Context, eventID int, employeeID int) error {
	query := `DELETE FROM calendar_event_attendees WHERE event_id = $1 AND employee_id = $2`
	_, err := s.pool.Exec(ctx, query, eventID, employeeID)
	return err
}

// UpdateAttendeeStatus updates attendee's response status
func (s *CalendarService) UpdateAttendeeStatus(ctx context.Context, eventID int, employeeID int, status string) error {
	query := `UPDATE calendar_event_attendees SET status = $3 WHERE event_id = $1 AND employee_id = $2`
	_, err := s.pool.Exec(ctx, query, eventID, employeeID, status)
	return err
}

// GetEmployeeUpcomingEvents gets upcoming events for an employee
func (s *CalendarService) GetEmployeeUpcomingEvents(ctx context.Context, employeeID int) ([]*CalendarEvent, error) {
	query := `
		SELECT e.id, e.title, e.description, e.start_time, e.end_time, e.location,
			e.organizer_id, e.organizer_wx_id, e.calendar_id, e.event_id, e.status, e.created_at, e.updated_at
		FROM calendar_events e
		JOIN calendar_event_attendees a ON e.id = a.event_id
		WHERE a.employee_id = $1 AND e.status = 'scheduled' AND e.start_time > $2
		ORDER BY e.start_time
	`

	rows, err := s.pool.Query(ctx, query, employeeID, time.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]*CalendarEvent, 0)
	for rows.Next() {
		event := &CalendarEvent{}
		err := rows.Scan(
			&event.ID, &event.Title, &event.Description, &event.StartTime, &event.EndTime,
			&event.Location, &event.OrganizerID, &event.OrganizerWxID,
			&event.CalendarID, &event.EventID, &event.Status,
			&event.CreatedAt, &event.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}

	return events, nil
}

// Helper methods

func (s *CalendarService) getEmployeeWxUserID(ctx context.Context, employeeID int) (string, error) {
	query := `SELECT wx_userid FROM employees WHERE id = $1 AND deleted_at IS NULL`
	var wxUserID string
	err := s.pool.QueryRow(ctx, query, employeeID).Scan(&wxUserID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", errors.New("employee not found")
		}
		return "", err
	}
	if wxUserID == "" {
		return "", errors.New("employee has no WeCom user ID")
	}
	return wxUserID, nil
}

// Database operations

func (s *CalendarService) createEventRecord(ctx context.Context, event *CalendarEvent) error {
	query := `
		INSERT INTO calendar_events (title, description, start_time, end_time, location,
			organizer_id, organizer_wx_id, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := s.pool.QueryRow(ctx, query,
		event.Title, event.Description, event.StartTime, event.EndTime, event.Location,
		event.OrganizerID, event.OrganizerWxID, event.Status, now,
	).Scan(&event.ID, &event.CreatedAt, &event.UpdatedAt)

	return err
}

func (s *CalendarService) getEventByID(ctx context.Context, id int) (*CalendarEvent, error) {
	query := `
		SELECT id, title, description, start_time, end_time, location,
			organizer_id, organizer_wx_id, calendar_id, event_id, status, created_at, updated_at
		FROM calendar_events WHERE id = $1
	`

	event := &CalendarEvent{}
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&event.ID, &event.Title, &event.Description, &event.StartTime, &event.EndTime,
		&event.Location, &event.OrganizerID, &event.OrganizerWxID,
		&event.CalendarID, &event.EventID, &event.Status,
		&event.CreatedAt, &event.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return event, nil
}

func (s *CalendarService) updateEventRecord(ctx context.Context, event *CalendarEvent) error {
	query := `
		UPDATE calendar_events SET title = $2, description = $3, start_time = $4, end_time = $5,
			location = $6, status = $7, updated_at = $8
		WHERE id = $1
	`
	_, err := s.pool.Exec(ctx, query,
		event.ID, event.Title, event.Description, event.StartTime, event.EndTime,
		event.Location, event.Status, time.Now(),
	)
	return err
}

func (s *CalendarService) listEvents(ctx context.Context, filter *CalendarEventFilter) ([]*CalendarEvent, int, error) {
	conditions := make([]string, 0)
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

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM calendar_events %s", whereClause)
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
		SELECT id, title, description, start_time, end_time, location,
			organizer_id, organizer_wx_id, calendar_id, event_id, status, created_at, updated_at
		FROM calendar_events %s ORDER BY start_time LIMIT $%d OFFSET $%d
	`, whereClause, argIndex, argIndex+1)

	rows, err := s.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	events := make([]*CalendarEvent, 0)
	for rows.Next() {
		event := &CalendarEvent{}
		err := rows.Scan(
			&event.ID, &event.Title, &event.Description, &event.StartTime, &event.EndTime,
			&event.Location, &event.OrganizerID, &event.OrganizerWxID,
			&event.CalendarID, &event.EventID, &event.Status,
			&event.CreatedAt, &event.UpdatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		events = append(events, event)
	}

	return events, total, nil
}

func (s *CalendarService) addEventAttendee(ctx context.Context, attendee *CalendarAttendee) error {
	query := `
		INSERT INTO calendar_event_attendees (event_id, employee_id, employee_wx_id, status)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`
	return s.pool.QueryRow(ctx, query,
		attendee.EventID, attendee.EmployeeID, attendee.EmployeeWxID, attendee.Status,
	).Scan(&attendee.ID)
}

func (s *CalendarService) getEventAttendees(ctx context.Context, eventID int) ([]CalendarAttendee, error) {
	query := `
		SELECT id, event_id, employee_id, employee_wx_id, status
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
		err := rows.Scan(&a.ID, &a.EventID, &a.EmployeeID, &a.EmployeeWxID, &a.Status)
		if err != nil {
			return nil, err
		}
		attendees = append(attendees, a)
	}

	return attendees, nil
}