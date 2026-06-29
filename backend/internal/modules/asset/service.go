package asset

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrAssetNotFound    = errors.New("asset not found")
	ErrInvalidTransition = errors.New("invalid status transition")
)

// validTransitions maps current status to allowed event types.
var validTransitions = map[AssetStatus][]EventType{
	AssetStatusInStock:     {EventTypeAssign, EventTypeRepairStart, EventTypeOutbound},
	AssetStatusAssigned:    {EventTypeUnassign, EventTypeRepairStart},
	AssetStatusUnderRepair: {EventTypeRepairEnd},
	AssetStatusRetired:     {},
}

// nextStatus returns the status after an event.
var nextStatus = map[EventType]AssetStatus{
	EventTypeAssign:      AssetStatusAssigned,
	EventTypeUnassign:    AssetStatusInStock,
	EventTypeRepairStart: AssetStatusUnderRepair,
	EventTypeRepairEnd:   AssetStatusInStock,
	EventTypeOutbound:    AssetStatusRetired,
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, f AssetFilter) (*AssetListResponse, error) {
	items, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	page, pageSize := f.Page, f.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	return &AssetListResponse{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *Service) GetByID(ctx context.Context, id int) (*Asset, error) {
	a, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrAssetNotFound
	}
	return a, nil
}

func (s *Service) Create(ctx context.Context, req *CreateAssetRequest, createdBy string) (*Asset, error) {
	a, err := s.repo.Create(ctx, req)
	if err != nil {
		return nil, err
	}

	// Record inbound event
	note := req.InboundNote
	evt := &LifecycleEvent{
		AssetID:    a.ID,
		EventType:  EventTypeInbound,
		OccurredAt: time.Now(),
		CreatedBy:  &createdBy,
	}
	if note != "" {
		evt.Note = &note
	}
	if err := s.repo.AddEvent(ctx, evt); err != nil {
		return nil, fmt.Errorf("failed to record inbound event: %w", err)
	}

	return a, nil
}

func (s *Service) Update(ctx context.Context, id int, req *UpdateAssetRequest) (*Asset, error) {
	if req.Name == "" {
		existing, err := s.repo.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, ErrAssetNotFound
		}
		req.Name = existing.Name
		if req.AssetType == "" {
			req.AssetType = existing.AssetType
		}
	}
	if err := s.repo.Update(ctx, id, req); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id int) error {
	return s.repo.SoftDelete(ctx, id)
}

func (s *Service) Assign(ctx context.Context, id int, req *AssignRequest, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeAssign, &req.EmployeeID, req.Note, createdBy)
}

func (s *Service) Unassign(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeUnassign, nil, note, createdBy)
}

func (s *Service) RepairStart(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeRepairStart, nil, note, createdBy)
}

func (s *Service) RepairEnd(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeRepairEnd, nil, note, createdBy)
}

func (s *Service) Outbound(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeOutbound, nil, note, createdBy)
}

func (s *Service) transition(ctx context.Context, id int, evtType EventType, employeeID *int, note, createdBy string) (*Asset, error) {
	a, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrAssetNotFound
	}

	allowed := validTransitions[a.Status]
	ok := false
	for _, e := range allowed {
		if e == evtType {
			ok = true
			break
		}
	}
	if !ok {
		return nil, fmt.Errorf("%w: cannot %s asset in status %s", ErrInvalidTransition, evtType, a.Status)
	}

	newStatus := nextStatus[evtType]
	var newAssignedTo *int
	if evtType == EventTypeAssign {
		newAssignedTo = employeeID
	}

	if err := s.repo.UpdateStatus(ctx, id, newStatus, newAssignedTo); err != nil {
		return nil, err
	}

	evt := &LifecycleEvent{
		AssetID:    id,
		EventType:  evtType,
		EmployeeID: employeeID,
		OccurredAt: time.Now(),
		CreatedBy:  &createdBy,
	}
	if note != "" {
		evt.Note = &note
	}
	if err := s.repo.AddEvent(ctx, evt); err != nil {
		return nil, fmt.Errorf("failed to record event: %w", err)
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) ListEvents(ctx context.Context, assetID int) ([]*LifecycleEvent, error) {
	return s.repo.ListEvents(ctx, assetID)
}

func (s *Service) Stats(ctx context.Context) (*AssetStats, error) {
	return s.repo.Stats(ctx)
}

func (s *Service) Snapshot(ctx context.Context, dateStr string) ([]*SnapshotAsset, error) {
	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return nil, fmt.Errorf("invalid date format, expected YYYY-MM-DD: %w", err)
	}
	// End of the given day
	date = date.Add(24*time.Hour - time.Second)
	return s.repo.Snapshot(ctx, date)
}
