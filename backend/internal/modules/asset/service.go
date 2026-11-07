package asset

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

var validTransitions = map[AssetStatus][]EventType{
	AssetStatusInStock:     {EventTypeAssign, EventTypeRepairStart, EventTypeOutbound},
	AssetStatusAssigned:    {EventTypeUnassign, EventTypeRepairStart},
	AssetStatusUnderRepair: {EventTypeRepairEnd},
	// waiting for the write-off; it can still be cancelled (unassign) or taken out (outbound)
	AssetStatusPendingRetire: {EventTypeUnassign, EventTypeOutbound},
	AssetStatusRetired:       {},
}

var nextStatus = map[EventType]AssetStatus{
	EventTypeAssign:        AssetStatusAssigned,
	EventTypeUnassign:      AssetStatusInStock,
	EventTypeRepairStart:   AssetStatusUnderRepair,
	EventTypeRepairEnd:     AssetStatusInStock,
	EventTypeRetireRequest: AssetStatusPendingRetire,
	EventTypeOutbound:      AssetStatusRetired,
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
		ownership := AssetOwnership(row.Ownership)
		if ownership == "" {
			ownership = OwnershipCompany
		}
		if row.Quantity < 0 || row.Quantity > 9999 {
			r.fail(apperrors.ValueOutOfRange)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
		}
		st, err := s.importState(ctx, &row)
		if err != nil {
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

		if existing != nil && !assetInScope(ctx, existing) {
			r.fail(ErrAssetNotFound)
			result.Errors++
			result.Rows = append(result.Rows, r)
			continue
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

		var workplaceID *int
		if row.WorkplaceName != "" {
			workplaceID, err = s.repo.GetWorkplaceIDByName(ctx, row.WorkplaceName)
			if err != nil {
				r.fail(err)
				result.Errors++
				result.Rows = append(result.Rows, r)
				continue
			}
			if workplaceID == nil {
				r.fail(ErrReferenceNotFound.With("field", "workplace_id"))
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
			if workplaceID == nil {
				workplaceID = existing.WorkplaceID
			}
			// The holder is part of the state this row manages; a row that does not name a status keeps it.
			holderName := row.HolderName
			if st.Status == "" && existing.HolderName != nil {
				holderName = *existing.HolderName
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
				WorkplaceID:     workplaceID,
				Notes:           row.Notes,
				Ownership:       row.Ownership,
				HolderName:      holderName,
			}
			if a, err := s.Update(ctx, existing.ID, upReq); err != nil {
				r.fail(err)
				result.Errors++
			} else if err := s.applyImportState(ctx, a, st, createdBy); err != nil {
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
				Quantity:        row.Quantity,
				DepartmentID:    deptID,
				ManagerID:       managerID,
				PurchaseChannel: row.PurchaseChannel,
				WorkplaceID:     workplaceID,
				Notes:           row.Notes,
				Ownership:       string(ownership),
			}
			if a, err := s.Create(ctx, crReq, createdBy); err != nil {
				r.fail(err)
				result.Errors++
			} else if st.Status == "" || st.Status == AssetStatusInStock {
				r.Action = "created"
				result.Created++
			} else if err := s.applyImportState(ctx, a, st, createdBy); err != nil {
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
	if err := apperrors.FirstErr(checkAssetType(req.AssetType), checkOwnership(AssetOwnership(req.Ownership)),
		checkDate("purchase_date", req.PurchaseDate), checkDate("warranty_expiry", req.WarrantyExpiry)); err != nil {
		return nil, err
	}
	a, err := s.repo.Create(ctx, req)
	if err != nil {
		return nil, referenceError(err)
	}

	// The inbound event keeps the note the asset was created with; there is no second, separate note to type.
	note := req.Notes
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
	if err := apperrors.FirstErr(checkOwnership(AssetOwnership(req.Ownership)),
		checkDate("purchase_date", req.PurchaseDate), checkDate("warranty_expiry", req.WarrantyExpiry)); err != nil {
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
	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var locked int
	if err := tx.QueryRow(ctx, `SELECT id FROM assets WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAssetNotFound
		}
		return nil, err
	}
	transactional := *s
	transactional.repo = &Repository{pool: tx}
	result, err := transactional.transitionLocked(ctx, id, evtType, employeeID, note, createdBy, assignType, borrowDueDate, outboundReason)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) transitionLocked(ctx context.Context, id int, evtType EventType, employeeID *int, note, createdBy string, assignType, borrowDueDate, outboundReason *string) (*Asset, error) {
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
	if evtType == EventTypeAssign && employeeID != nil {
		if err := s.repo.SetWorkplaceFromEmployee(ctx, id, *employeeID); err != nil {
			return nil, err
		}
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

// importState is the status and the holder an import row asks for. Status is empty when the row does not manage
// the asset's state (an overwrite that only corrects a name or a price).
type importState struct {
	Status     AssetStatus
	AssigneeID *int
	HolderName *string
}

// importState reads and checks the status/assignee/holder cells of a row.
func (s *Service) importState(ctx context.Context, row *ImportAssetRow) (*importState, error) {
	st := &importState{Status: AssetStatus(row.Status)}
	if err := apperrors.FirstErr(checkStatus(st.Status), checkOwnership(AssetOwnership(row.Ownership))); err != nil {
		return nil, err
	}

	named := row.AssigneeNo != "" || row.AssigneeName != "" || row.HolderName != ""
	if st.Status == "" && named {
		st.Status = AssetStatusAssigned
	}
	if st.Status != AssetStatusAssigned {
		if named {
			return nil, ErrHolderNeedsAssigned
		}
		return st, nil
	}

	employeeID, err := s.importAssignee(ctx, row)
	if err != nil {
		return nil, err
	}
	st.AssigneeID = employeeID
	// an employee holding the asset leaves no room for an external holder
	if employeeID == nil && row.HolderName != "" {
		st.HolderName = &row.HolderName
	}
	if employeeID == nil && st.HolderName == nil {
		return nil, ErrAssigneeRequired
	}
	return st, nil
}

// importAssignee resolves the employee of a row: the employee number wins, the name is the fallback.
func (s *Service) importAssignee(ctx context.Context, row *ImportAssetRow) (*int, error) {
	field, key := "assignee_name", row.AssigneeName
	if row.AssigneeNo != "" {
		field, key = "assignee_employee_no", row.AssigneeNo
		id, err := s.repo.GetEmployeeIDByEmployeeNo(ctx, key)
		if err != nil {
			return nil, err
		}
		if id == nil {
			return nil, ErrReferenceNotFound.With("field", field)
		}
		return id, nil
	}
	if key == "" {
		return nil, nil
	}
	id, err := s.repo.GetEmployeeIDByName(ctx, key)
	if err != nil {
		return nil, err
	}
	if id == nil {
		return nil, ErrReferenceNotFound.With("field", field)
	}
	return id, nil
}

// applyImportState writes the state of a row and records the matching lifecycle event. It is the one place that
// skips the transition table: a spreadsheet row describes the asset as it is, not how it got there.
func (s *Service) applyImportState(ctx context.Context, a *Asset, st *importState, createdBy string) error {
	if st.Status == "" {
		return nil
	}
	ev := &LifecycleEvent{AssetID: a.ID, OccurredAt: time.Now(), CreatedBy: &createdBy}
	switch st.Status {
	case AssetStatusAssigned:
		ev.EventType = EventTypeAssign
		ev.EmployeeID = st.AssigneeID
		if st.HolderName != nil {
			note := "外部持有人：" + *st.HolderName
			ev.Note = &note
		}
	case AssetStatusInStock:
		ev.EventType = EventTypeUnassign
	case AssetStatusUnderRepair:
		ev.EventType = EventTypeRepairStart
	case AssetStatusPendingRetire:
		ev.EventType = EventTypeRetireRequest
	case AssetStatusRetired:
		ev.EventType = EventTypeOutbound
		reason := "other"
		if a.Ownership == OwnershipCompany {
			reason = "retired"
		}
		ev.OutboundReason = &reason
	default:
		return ErrInvalidStatus
	}

	if a.Status == st.Status && sameInt(a.AssignedTo, st.AssigneeID) && sameString(a.HolderName, st.HolderName) {
		return nil // a re-import of the same file changes nothing and adds no event
	}
	if err := s.repo.SetState(ctx, a.ID, st.Status, st.AssigneeID, st.HolderName); err != nil {
		return err
	}
	return s.repo.AddEvent(ctx, ev)
}

func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *Service) Stats(ctx context.Context, ownership AssetOwnership) (*AssetStats, error) {
	if err := checkOwnership(ownership); err != nil {
		return nil, err
	}
	return s.repo.Stats(ctx, ownership)
}

func (s *Service) Snapshot(ctx context.Context, dateStr string) ([]*SnapshotAsset, error) {
	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return nil, apperrors.Param("date")
	}
	date = date.Add(24*time.Hour - time.Second)
	return s.repo.Snapshot(ctx, date)
}

func assetInScope(ctx context.Context, a *Asset) bool {
	ids, limited := datascope.From(ctx)
	if !limited {
		return true
	}
	if emp, self := datascope.IsSelf(ctx); self {
		return emp > 0 && a.AssignedTo != nil && *a.AssignedTo == emp
	}
	if a.DepartmentID != nil {
		for _, id := range ids {
			if id == *a.DepartmentID {
				return true
			}
		}
	}
	return false
}
