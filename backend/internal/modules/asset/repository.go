package asset

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) List(ctx context.Context, f AssetFilter) ([]*Asset, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}

	var conditions []string
	var args []any
	i := 1

	conditions = append(conditions, "a.deleted_at IS NULL")

	if f.Keyword != "" {
		conditions = append(conditions, fmt.Sprintf("(a.name ILIKE $%d OR a.serial_number ILIKE $%d)", i, i))
		args = append(args, "%"+f.Keyword+"%")
		i++
	}
	if f.AssetType != "" {
		conditions = append(conditions, fmt.Sprintf("a.asset_type = $%d", i))
		args = append(args, f.AssetType)
		i++
	}
	if f.Status != "" {
		conditions = append(conditions, fmt.Sprintf("a.status = $%d", i))
		args = append(args, f.Status)
		i++
	}

	where := strings.Join(conditions, " AND ")

	var total int
	err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM assets a WHERE %s", where), args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	args = append(args, f.PageSize, offset)
	query := fmt.Sprintf(`
		SELECT a.id, a.name, a.serial_number, a.asset_type, a.brand, a.model,
		       a.purchase_date, a.purchase_price, a.warranty_expiry,
		       a.status, a.assigned_to, e.name as assignee_name, a.notes,
		       a.created_at, a.updated_at
		FROM assets a
		LEFT JOIN employees e ON e.id = a.assigned_to AND e.deleted_at IS NULL
		WHERE %s
		ORDER BY a.id DESC
		LIMIT $%d OFFSET $%d`, where, i, i+1)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []*Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, a)
	}
	if items == nil {
		items = []*Asset{}
	}
	return items, total, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int) (*Asset, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT a.id, a.name, a.serial_number, a.asset_type, a.brand, a.model,
		       a.purchase_date, a.purchase_price, a.warranty_expiry,
		       a.status, a.assigned_to, e.name as assignee_name, a.notes,
		       a.created_at, a.updated_at
		FROM assets a
		LEFT JOIN employees e ON e.id = a.assigned_to AND e.deleted_at IS NULL
		WHERE a.id = $1 AND a.deleted_at IS NULL`, id)
	a, err := scanAsset(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return a, err
}

func (r *Repository) Create(ctx context.Context, req *CreateAssetRequest) (*Asset, error) {
	var serialNumber, brand, model, purchaseDate, warrantyExpiry, notes *string
	if req.SerialNumber != "" {
		serialNumber = &req.SerialNumber
	}
	if req.Brand != "" {
		brand = &req.Brand
	}
	if req.Model != "" {
		model = &req.Model
	}
	if req.PurchaseDate != "" {
		purchaseDate = &req.PurchaseDate
	}
	if req.WarrantyExpiry != "" {
		warrantyExpiry = &req.WarrantyExpiry
	}
	if req.Notes != "" {
		notes = &req.Notes
	}

	var id int
	var createdAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, `
		INSERT INTO assets (name, serial_number, asset_type, brand, model, purchase_date, purchase_price, warranty_expiry, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, created_at, updated_at`,
		req.Name, serialNumber, req.AssetType, brand, model, purchaseDate, req.PurchasePrice, warrantyExpiry, notes,
	).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, id)
}

func (r *Repository) Update(ctx context.Context, id int, req *UpdateAssetRequest) error {
	var serialNumber, brand, model, purchaseDate, warrantyExpiry, notes *string
	if req.SerialNumber != "" {
		serialNumber = &req.SerialNumber
	}
	if req.Brand != "" {
		brand = &req.Brand
	}
	if req.Model != "" {
		model = &req.Model
	}
	if req.PurchaseDate != "" {
		purchaseDate = &req.PurchaseDate
	}
	if req.WarrantyExpiry != "" {
		warrantyExpiry = &req.WarrantyExpiry
	}
	if req.Notes != "" {
		notes = &req.Notes
	}

	result, err := r.pool.Exec(ctx, `
		UPDATE assets SET name=$1, serial_number=$2, asset_type=$3, brand=$4, model=$5,
		purchase_date=$6, purchase_price=$7, warranty_expiry=$8, notes=$9, updated_at=NOW()
		WHERE id=$10 AND deleted_at IS NULL`,
		req.Name, serialNumber, req.AssetType, brand, model, purchaseDate, req.PurchasePrice, warrantyExpiry, notes, id,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrAssetNotFound
	}
	return nil
}

func (r *Repository) UpdateStatus(ctx context.Context, id int, status AssetStatus, assignedTo *int) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE assets SET status=$1, assigned_to=$2, updated_at=NOW() WHERE id=$3 AND deleted_at IS NULL`,
		status, assignedTo, id,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrAssetNotFound
	}
	return nil
}

func (r *Repository) SoftDelete(ctx context.Context, id int) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE assets SET deleted_at=NOW() WHERE id=$1 AND deleted_at IS NULL`, id,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrAssetNotFound
	}
	return nil
}

func (r *Repository) AddEvent(ctx context.Context, evt *LifecycleEvent) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO asset_lifecycle_events (asset_id, event_type, employee_id, occurred_at, note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		evt.AssetID, evt.EventType, evt.EmployeeID, evt.OccurredAt, evt.Note, evt.CreatedBy,
	)
	return err
}

func (r *Repository) ListEvents(ctx context.Context, assetID int) ([]*LifecycleEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.asset_id, e.event_type, e.employee_id, emp.name,
		       e.occurred_at, e.note, e.created_by, e.created_at
		FROM asset_lifecycle_events e
		LEFT JOIN employees emp ON emp.id = e.employee_id
		WHERE e.asset_id = $1
		ORDER BY e.occurred_at DESC`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []*LifecycleEvent
	for rows.Next() {
		ev := &LifecycleEvent{}
		if err := rows.Scan(&ev.ID, &ev.AssetID, &ev.EventType, &ev.EmployeeID, &ev.EmployeeName,
			&ev.OccurredAt, &ev.Note, &ev.CreatedBy, &ev.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, ev)
	}
	if items == nil {
		items = []*LifecycleEvent{}
	}
	return items, rows.Err()
}

func (r *Repository) Stats(ctx context.Context) (*AssetStats, error) {
	stats := &AssetStats{}

	// Status counts
	rows, err := r.pool.Query(ctx,
		`SELECT status, COUNT(*) FROM assets WHERE deleted_at IS NULL GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		switch AssetStatus(status) {
		case AssetStatusInStock:
			stats.InStock = count
		case AssetStatusAssigned:
			stats.Assigned = count
		case AssetStatusUnderRepair:
			stats.UnderRepair = count
		case AssetStatusRetired:
			stats.Retired = count
		}
	}
	rows.Close()

	// By type
	typeRows, err := r.pool.Query(ctx,
		`SELECT asset_type, COUNT(*) FROM assets WHERE deleted_at IS NULL AND status != 'retired' GROUP BY asset_type ORDER BY COUNT(*) DESC`)
	if err != nil {
		return nil, err
	}
	defer typeRows.Close()
	for typeRows.Next() {
		tc := TypeCount{}
		var t string
		if err := typeRows.Scan(&t, &tc.Count); err != nil {
			return nil, err
		}
		tc.AssetType = AssetType(t)
		stats.ByType = append(stats.ByType, tc)
	}
	typeRows.Close()

	// By employee
	empRows, err := r.pool.Query(ctx, `
		SELECT e.id, e.name, a.name
		FROM assets a
		JOIN employees e ON e.id = a.assigned_to
		WHERE a.deleted_at IS NULL AND a.status = 'assigned' AND e.deleted_at IS NULL
		ORDER BY e.name, a.name`)
	if err != nil {
		return nil, err
	}
	defer empRows.Close()

	empMap := map[int]*EmployeeAssets{}
	var empOrder []int
	for empRows.Next() {
		var empID int
		var empName, assetName string
		if err := empRows.Scan(&empID, &empName, &assetName); err != nil {
			return nil, err
		}
		if _, ok := empMap[empID]; !ok {
			empMap[empID] = &EmployeeAssets{EmployeeID: empID, EmployeeName: empName}
			empOrder = append(empOrder, empID)
		}
		empMap[empID].Assets = append(empMap[empID].Assets, assetName)
	}
	for _, id := range empOrder {
		stats.ByEmployee = append(stats.ByEmployee, *empMap[id])
	}
	if stats.ByEmployee == nil {
		stats.ByEmployee = []EmployeeAssets{}
	}
	if stats.ByType == nil {
		stats.ByType = []TypeCount{}
	}

	return stats, empRows.Err()
}

func (r *Repository) Snapshot(ctx context.Context, date time.Time) ([]*SnapshotAsset, error) {
	// For each asset that existed before the snapshot date, derive status from last event <= date
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (a.id)
		    a.id, a.name, a.serial_number, a.asset_type, a.brand, a.model,
		    CASE e.event_type
		        WHEN 'inbound'      THEN 'in_stock'
		        WHEN 'assign'       THEN 'assigned'
		        WHEN 'unassign'     THEN 'in_stock'
		        WHEN 'repair_start' THEN 'under_repair'
		        WHEN 'repair_end'   THEN 'in_stock'
		        WHEN 'outbound'     THEN 'retired'
		        ELSE 'in_stock'
		    END AS status,
		    CASE WHEN e.event_type = 'assign' THEN e.employee_id ELSE NULL END AS assigned_to,
		    CASE WHEN e.event_type = 'assign' THEN emp.name ELSE NULL END AS assignee_name
		FROM assets a
		JOIN asset_lifecycle_events e ON e.asset_id = a.id AND e.occurred_at <= $1
		LEFT JOIN employees emp ON emp.id = e.employee_id
		WHERE a.created_at <= $1 AND a.deleted_at IS NULL
		ORDER BY a.id, e.occurred_at DESC`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []*SnapshotAsset
	for rows.Next() {
		s := &SnapshotAsset{}
		var statusStr string
		if err := rows.Scan(&s.ID, &s.Name, &s.SerialNumber, &s.AssetType, &s.Brand, &s.Model,
			&statusStr, &s.AssignedTo, &s.AssigneeName); err != nil {
			return nil, err
		}
		s.Status = AssetStatus(statusStr)
		items = append(items, s)
	}
	if items == nil {
		items = []*SnapshotAsset{}
	}
	return items, rows.Err()
}

// scanAsset scans a row that has the standard asset+assignee_name column set.
type assetScanner interface {
	Scan(dest ...any) error
}

func scanAsset(row assetScanner) (*Asset, error) {
	a := &Asset{}
	var purchaseDate, warrantyExpiry *time.Time
	err := row.Scan(
		&a.ID, &a.Name, &a.SerialNumber, &a.AssetType, &a.Brand, &a.Model,
		&purchaseDate, &a.PurchasePrice, &warrantyExpiry,
		&a.Status, &a.AssignedTo, &a.AssigneeName, &a.Notes,
		&a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if purchaseDate != nil {
		s := purchaseDate.Format("2006-01-02")
		a.PurchaseDate = &s
	}
	if warrantyExpiry != nil {
		s := warrantyExpiry.Format("2006-01-02")
		a.WarrantyExpiry = &s
	}
	return a, nil
}
