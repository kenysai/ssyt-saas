package asset

import (
	"context"
	"fmt"
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var validTransitions = map[AssetStatus][]EventType{
	AssetStatusInStock:     {EventTypeAssign, EventTypeRepairStart, EventTypeOutbound},
	AssetStatusAssigned:    {EventTypeUnassign, EventTypeRepairStart},
	AssetStatusUnderRepair: {EventTypeRepairEnd},
	AssetStatusRetired:     {},
}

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

func (s *Service) ListCategories(ctx context.Context) ([]*AssetCategory, error) {
	return s.repo.ListCategories(ctx)
}

func (s *Service) CreateCategory(ctx context.Context, name string) (*AssetCategory, error) {
	return s.repo.CreateCategory(ctx, name)
}

func (s *Service) UpdateCategory(ctx context.Context, id int, name string) (*AssetCategory, error) {
	c, err := s.repo.UpdateCategory(ctx, id, name)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrCategoryNotFound
	}
	return c, nil
}

// ImportCategories bulk-imports asset categories. Since name is the only
// field, existing categories are always skipped rather than updated.
func (s *Service) ImportCategories(ctx context.Context, req *ImportCategoryRequest) (*ImportCategoryResult, error) {
	result := &ImportCategoryResult{Total: len(req.Rows)}

	for _, row := range req.Rows {
		r := ImportCategoryResultRow{Name: row.Name}
		if row.Name == "" {
			r.fail(ErrCategoryNameRequired)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := apperrors.CheckLen("name", row.Name, 100); err != nil { // the column's limit, like CategoryRequest's tag
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		existing, err := s.repo.GetCategoryByName(ctx, row.Name)
		if err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		if existing != nil {
			r.Action = "skipped"
			result.Skipped++
		} else if _, err := s.repo.CreateCategory(ctx, row.Name); err != nil {
			r.fail(err)
			result.Errors++
		} else {
			r.Action = "created"
			result.Created++
		}
		result.Rows = append(result.Rows, r)
	}

	return result, nil
}

func (s *Service) DeleteCategory(ctx context.Context, id int) error {
	return s.repo.DeleteCategory(ctx, id)
}

func (s *Service) ImportAssets(ctx context.Context, req *ImportAssetRequest, createdBy string) (*ImportAssetResult, error) {
	result := &ImportAssetResult{Total: len(req.Rows)}

	for _, row := range req.Rows {
		r := ImportAssetResultRow{
			AssetNo:      row.AssetNo,
			Name:         row.Name,
			SerialNumber: row.SerialNumber,
		}
		if row.Name == "" {
			r.fail(apperrors.Required("name"))
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		assetType := row.AssetType
		if assetType == "" {
			assetType = AssetTypeOther
		}
		if err := checkAssetType(assetType); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := row.checkLengths(); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		if err := apperrors.FirstErr(checkDate("purchase_date", row.PurchaseDate), checkDate("warranty_expiry", row.WarrantyExpiry)); err != nil {
			r.fail(err)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}

		var existing *Asset
		var err error
		if row.AssetNo != "" {
			existing, err = s.repo.GetByAssetNo(ctx, row.AssetNo)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
		}
		if existing == nil && row.SerialNumber != "" {
			existing, err = s.repo.GetBySerialNumber(ctx, row.SerialNumber)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
		}

		if existing != nil && !req.Overwrite {
			r.Action = "skipped"
			result.Skipped++
			result.Rows = append(result.Rows, r)
			continue
		}

		var categoryID *int
		if row.CategoryName != "" {
			cat, err := s.repo.GetCategoryByName(ctx, row.CategoryName)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if cat == nil {
				r.fail(ErrReferenceNotFound.With("field", "category_id"))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			categoryID = &cat.ID
		}

		var deptID *int
		if row.DepartmentName != "" {
			deptID, err = s.repo.GetDepartmentIDByName(ctx, row.DepartmentName)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if deptID == nil {
				r.fail(ErrReferenceNotFound.With("field", "department_id"))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
		}

		var managerID *int
		if row.ManagerNo != "" {
			managerID, err = s.repo.GetEmployeeIDByEmployeeNo(ctx, row.ManagerNo)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if managerID == nil {
				r.fail(ErrReferenceNotFound.With("field", "manager_id"))
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
		}

		if existing != nil {
			// A blank import cell means "not provided": keep what the asset already has.
			if categoryID == nil {
				categoryID = existing.CategoryID
			}
			if deptID == nil {
				deptID = existing.DepartmentID
			}
			if managerID == nil {
				managerID = existing.ManagerID
			}
			upReq := &UpdateAssetRequest{
				AssetNo:         row.AssetNo,
				Name:            row.Name,
				SerialNumber:    row.SerialNumber,
				AssetType:       assetType,
				CategoryID:      categoryID,
				Brand:           row.Brand,
				Model:           row.Model,
				PurchaseDate:    row.PurchaseDate,
				PurchasePrice:   row.PurchasePrice,
				WarrantyExpiry:  row.WarrantyExpiry,
				Unit:            row.Unit,
				DepartmentID:    deptID,
				ManagerID:       managerID,
				PurchaseChannel: row.PurchaseChannel,
				Location:        row.Location,
				Notes:           row.Notes,
			}
			if _, err := s.Update(ctx, existing.ID, upReq); err != nil {
				r.fail(err)
				result.Errors++
			} else {
				r.Action = "updated"
				result.Updated++
			}
		} else {
			crReq := &CreateAssetRequest{
				AssetNo:         row.AssetNo,
				Name:            row.Name,
				SerialNumber:    row.SerialNumber,
				AssetType:       assetType,
				CategoryID:      categoryID,
				Brand:           row.Brand,
				Model:           row.Model,
				PurchaseDate:    row.PurchaseDate,
				PurchasePrice:   row.PurchasePrice,
				WarrantyExpiry:  row.WarrantyExpiry,
				Unit:            row.Unit,
				DepartmentID:    deptID,
				ManagerID:       managerID,
				PurchaseChannel: row.PurchaseChannel,
				Location:        row.Location,
				Notes:           row.Notes,
			}
			if _, err := s.Create(ctx, crReq, createdBy); err != nil {
				r.fail(err)
				result.Errors++
			} else {
				r.Action = "created"
				result.Created++
			}
		}
		result.Rows = append(result.Rows, r)
	}

	return result, nil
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
	if err := apperrors.FirstErr(checkAssetType(req.AssetType),
		checkDate("purchase_date", req.PurchaseDate), checkDate("warranty_expiry", req.WarrantyExpiry)); err != nil {
		return nil, err
	}
	a, err := s.repo.Create(ctx, req)
	if err != nil {
		return nil, referenceError(err)
	}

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
	if req.AssetType != "" {
		if err := checkAssetType(req.AssetType); err != nil {
			return nil, err
		}
	}
	if err := apperrors.FirstErr(checkDate("purchase_date", req.PurchaseDate), checkDate("warranty_expiry", req.WarrantyExpiry)); err != nil {
		return nil, err
	}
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
		return nil, referenceError(err)
	}
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id int) error {
	return s.repo.SoftDelete(ctx, id)
}

func (s *Service) Assign(ctx context.Context, id int, req *AssignRequest, createdBy string) (*Asset, error) {
	assignType := req.AssignType
	if assignType == "" {
		assignType = "assign"
	}
	if assignType != "assign" && assignType != "borrow" {
		return nil, ErrInvalidAssignType
	}
	if err := checkDate("borrow_due_date", req.BorrowDueDate); err != nil {
		return nil, err
	}
	if ok, err := s.repo.employeeExists(ctx, req.EmployeeID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrEmployeeNotFound
	}
	var borrowDueDate *string
	if req.BorrowDueDate != "" {
		borrowDueDate = &req.BorrowDueDate
	}
	return s.transition(ctx, id, EventTypeAssign, &req.EmployeeID, req.Note, createdBy, &assignType, borrowDueDate, nil)
}

func (s *Service) Unassign(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeUnassign, nil, note, createdBy, nil, nil, nil)
}

func (s *Service) RepairStart(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeRepairStart, nil, note, createdBy, nil, nil, nil)
}

func (s *Service) RepairEnd(ctx context.Context, id int, note, createdBy string) (*Asset, error) {
	return s.transition(ctx, id, EventTypeRepairEnd, nil, note, createdBy, nil, nil, nil)
}

func (s *Service) Outbound(ctx context.Context, id int, req *ActionRequest, createdBy string) (*Asset, error) {
	var reason *string
	if req.OutboundReason != "" {
		switch req.OutboundReason {
		case "retired", "sold", "donated", "lost", "transferred", "other": // OutboundReason of the frontend
		default:
			return nil, ErrInvalidOutboundReason
		}
		reason = &req.OutboundReason
	}
	return s.transition(ctx, id, EventTypeOutbound, nil, req.Note, createdBy, nil, nil, reason)
}

func (s *Service) transition(
	ctx context.Context, id int, evtType EventType,
	employeeID *int, note, createdBy string,
	assignType *string, borrowDueDate *string, outboundReason *string,
) (*Asset, error) {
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
		return nil, ErrInvalidTransition.With("action", string(evtType), "status", string(a.Status))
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
		AssetID:        id,
		EventType:      evtType,
		EmployeeID:     employeeID,
		OccurredAt:     time.Now(),
		CreatedBy:      &createdBy,
		AssignType:     assignType,
		BorrowDueDate:  borrowDueDate,
		OutboundReason: outboundReason,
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
		return nil, apperrors.Param("date")
	}
	date = date.Add(24*time.Hour - time.Second)
	return s.repo.Snapshot(ctx, date)
}
