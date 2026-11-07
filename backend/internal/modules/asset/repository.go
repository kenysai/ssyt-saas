package asset

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type assetDB interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Repository struct {
	pool assetDB
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// --- Asset Categories ---

func (r *Repository) ListCategories(ctx context.Context) ([]*AssetCategory, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name, created_at FROM asset_categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []*AssetCategory
	for rows.Next() {
		c := &AssetCategory{}
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if items == nil {
		items = []*AssetCategory{}
	}
	return items, rows.Err()
}

func (r *Repository) GetCategoryByName(ctx context.Context, name string) (*AssetCategory, error) {
	c := &AssetCategory{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, created_at FROM asset_categories WHERE name = $1`, name,
	).Scan(&c.ID, &c.Name, &c.CreatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return c, err
}

func (r *Repository) CreateCategory(ctx context.Context, name string) (*AssetCategory, error) {
	c := &AssetCategory{}
	err := r.pool.QueryRow(ctx,
		`INSERT INTO asset_categories (name) VALUES ($1) RETURNING id, name, created_at`, name,
	).Scan(&c.ID, &c.Name, &c.CreatedAt)
	return c, err
}

func (r *Repository) UpdateCategory(ctx context.Context, id int, name string) (*AssetCategory, error) {
	c := &AssetCategory{}
	err := r.pool.QueryRow(ctx,
		`UPDATE asset_categories SET name=$1 WHERE id=$2 RETURNING id, name, created_at`, name, id,
	).Scan(&c.ID, &c.Name, &c.CreatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return c, err
}

func (r *Repository) DeleteCategory(ctx context.Context, id int) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM asset_categories WHERE id=$1`, id)
	return err
}

// --- Assets ---

const assetSelectCols = `
	a.id, a.asset_no, a.name, a.serial_number, a.asset_type,
	a.category_id, ac.name,
	a.brand, a.model, a.purchase_date, a.purchase_price, a.warranty_expiry,
	a.status, a.ownership, a.assigned_to, ae.name, a.holder_name,
	a.notes, a.unit, a.quantity,
	a.department_id, d.name,
	a.manager_id, me.name,
	a.purchase_channel, a.workplace_id, w.name,
	a.created_at, a.updated_at`

const assetJoins = `
	FROM assets a
	LEFT JOIN asset_categories ac ON ac.id = a.category_id
	LEFT JOIN employees ae ON ae.id = a.assigned_to AND ae.deleted_at IS NULL
	LEFT JOIN departments d ON d.id = a.department_id
	LEFT JOIN employees me ON me.id = a.manager_id AND me.deleted_at IS NULL
	LEFT JOIN workplaces w ON w.id = a.workplace_id`

// The columns of an asset a list request may sort by; the workplace sorts by the joined name. Category,
// assignee, manager and department names come from joins too and are not sortable, and the brand/model cell is
// assembled from two columns.
var assetSortFields = map[string]string{
	"asset_no": "a.asset_no",
	"name":     "a.name",
	"asset_type": `CASE a.asset_type
		WHEN 'laptop' THEN 0
		WHEN 'desktop' THEN 1
		WHEN 'monitor' THEN 2
		WHEN 'phone' THEN 3
		WHEN 'tablet' THEN 4
		WHEN 'peripheral' THEN 5
		WHEN 'server' THEN 6
		ELSE 7
	END`,
	"status": `CASE a.status
		WHEN 'in_stock' THEN 0
		WHEN 'assigned' THEN 1
		WHEN 'under_repair' THEN 2
		WHEN 'pending_retire' THEN 3
		WHEN 'retired' THEN 4
		ELSE 5
	END`,
	"workplace_name":  "w.name",
	"purchase_date":   "a.purchase_date",
	"warranty_expiry": "a.warranty_expiry",
}

const assetDefaultOrder = "a.id DESC"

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
		conditions = append(conditions, fmt.Sprintf(
			"(a.name ILIKE $%d OR a.serial_number ILIKE $%d OR a.asset_no ILIKE $%d"+
				" OR EXISTS (SELECT 1 FROM employees ke WHERE ke.id = a.assigned_to AND ke.deleted_at IS NULL AND ke.name ILIKE $%d))", i, i, i, i))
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
	if f.Ownership != "" {
		conditions = append(conditions, fmt.Sprintf("a.ownership = $%d", i))
		args = append(args, f.Ownership)
		i++
	}
	if f.DeptScoped || len(f.DepartmentIDs) > 0 {
		deptIDs := f.DepartmentIDs
		if deptIDs == nil {
			deptIDs = []int{} // scoped to no departments: match nothing
		}
		conditions = append(conditions, fmt.Sprintf("a.department_id = ANY($%d)", i))
		args = append(args, deptIDs)
		i++
	}

	scope, scopeArgs := assetScopeSQL(ctx, "a", i)
	conditions = append(conditions, scope)
	args = append(args, scopeArgs...)
	i += len(scopeArgs)
	where := strings.Join(conditions, " AND ")

	orderBy, err := sorting.OrderBy(f.Sort, f.Order, assetSortFields, assetDefaultOrder, "a.id")
	if err != nil {
		return nil, 0, err
	}

	var total int
	err = r.pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM assets a WHERE %s", where), args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	args = append(args, f.PageSize, offset)
	query := fmt.Sprintf(`SELECT %s %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		assetSelectCols, assetJoins, where, orderBy, i, i+1)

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
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if items == nil {
		items = []*Asset{}
	}
	return items, total, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int) (*Asset, error) {
	row := r.pool.QueryRow(ctx,
		fmt.Sprintf(`SELECT %s %s WHERE a.id = $1 AND a.deleted_at IS NULL`, assetSelectCols, assetJoins),
		id)
	a, err := scanAsset(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return a, err
}

func (r *Repository) GetByAssetNo(ctx context.Context, assetNo string) (*Asset, error) {
	row := r.pool.QueryRow(ctx,
		fmt.Sprintf(`SELECT %s %s WHERE a.asset_no = $1 AND a.deleted_at IS NULL`, assetSelectCols, assetJoins),
		assetNo)
	a, err := scanAsset(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return a, err
}

func (r *Repository) GetBySerialNumber(ctx context.Context, serialNumber string) (*Asset, error) {
	row := r.pool.QueryRow(ctx,
		fmt.Sprintf(`SELECT %s %s WHERE a.serial_number = $1 AND a.deleted_at IS NULL`, assetSelectCols, assetJoins),
		serialNumber)
	a, err := scanAsset(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return a, err
}

func (r *Repository) GetDepartmentIDByName(ctx context.Context, name string) (*int, error) {
	// A BU is a root department. Leaf names repeat across the tree ("Team-后端" exists under two BUs), so the
	// import must never resolve to a leaf by name alone.
	var id int
	err := r.pool.QueryRow(ctx,
		`SELECT id FROM departments WHERE name = $1 AND parent_id IS NULL AND deleted_at IS NULL ORDER BY id LIMIT 1`,
		name).Scan(&id)
	if err == nil {
		return &id, nil
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}

	rows, err := r.pool.Query(ctx,
		`SELECT id FROM departments WHERE name = $1 AND deleted_at IS NULL ORDER BY id LIMIT 2`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	switch len(ids) {
	case 0:
		return nil, nil
	case 1:
		return &ids[0], nil
	}
	return nil, ErrDepartmentAmbiguous.With("name", name)
}

func (r *Repository) GetWorkplaceIDByName(ctx context.Context, name string) (*int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `SELECT id FROM workplaces WHERE name = $1 ORDER BY id LIMIT 1`, name).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (r *Repository) GetEmployeeIDByEmployeeNo(ctx context.Context, empNo string) (*int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `SELECT id FROM employees WHERE employee_no = $1 AND deleted_at IS NULL`, empNo).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// GetEmployeeIDByName finds the employee of a name. Two live employees with the same name are ambiguous: the
// import must not guess which one holds the asset, so it reports ErrAssigneeAmbiguous instead.
func (r *Repository) GetEmployeeIDByName(ctx context.Context, name string) (*int, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id FROM employees WHERE name = $1 AND deleted_at IS NULL ORDER BY id LIMIT 2`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	switch len(ids) {
	case 0:
		return nil, nil
	case 1:
		return &ids[0], nil
	}
	return nil, ErrAssigneeAmbiguous.With("name", name)
}

func (r *Repository) Create(ctx context.Context, req *CreateAssetRequest) (*Asset, error) {
	assetNo := optStr(req.AssetNo)
	serialNumber := optStr(req.SerialNumber)
	brand := optStr(req.Brand)
	model := optStr(req.Model)
	purchaseDate := optStr(req.PurchaseDate)
	warrantyExpiry := optStr(req.WarrantyExpiry)
	notes := optStr(req.Notes)
	unit := req.Unit
	if unit == "" {
		unit = "台"
	}
	quantity := req.Quantity
	if quantity < 1 {
		quantity = 1
	}
	purchaseChannel := optStr(req.PurchaseChannel)
	ownership := req.Ownership
	if ownership == "" {
		ownership = string(OwnershipCompany)
	}

	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO assets (asset_no, name, serial_number, asset_type, category_id, brand, model,
		                    purchase_date, purchase_price, warranty_expiry, notes,
		                    unit, quantity, department_id, manager_id, purchase_channel, workplace_id,
		                    ownership, holder_name)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING id`,
		assetNo, req.Name, serialNumber, req.AssetType, req.CategoryID, brand, model,
		purchaseDate, req.PurchasePrice, warrantyExpiry, notes,
		unit, quantity, req.DepartmentID, req.ManagerID, purchaseChannel, req.WorkplaceID,
		ownership, optStr(req.HolderName),
	).Scan(&id)
	if err != nil {
		return nil, takenError(err)
	}
	return r.GetByID(ctx, id)
}

func (r *Repository) Update(ctx context.Context, id int, req *UpdateAssetRequest) error {
	assetNo := optStr(req.AssetNo)
	serialNumber := optStr(req.SerialNumber)
	brand := optStr(req.Brand)
	model := optStr(req.Model)
	purchaseDate := optStr(req.PurchaseDate)
	warrantyExpiry := optStr(req.WarrantyExpiry)
	notes := optStr(req.Notes)
	unit := req.Unit
	if unit == "" {
		unit = "台"
	}
	purchaseChannel := optStr(req.PurchaseChannel)

	result, err := r.pool.Exec(ctx, `
		UPDATE assets SET
			asset_no=$1, name=$2, serial_number=$3, asset_type=$4, category_id=$5,
			brand=$6, model=$7, purchase_date=$8, purchase_price=$9, warranty_expiry=$10,
			notes=$11, unit=$12, department_id=$13, manager_id=$14,
			purchase_channel=$15, workplace_id=$16,
			ownership=COALESCE(NULLIF($18,''), ownership), holder_name=$19, updated_at=NOW()
		WHERE id=$17 AND deleted_at IS NULL`,
		assetNo, req.Name, serialNumber, req.AssetType, req.CategoryID,
		brand, model, purchaseDate, req.PurchasePrice, warrantyExpiry,
		notes, unit, req.DepartmentID, req.ManagerID,
		purchaseChannel, req.WorkplaceID, id,
		req.Ownership, optStr(req.HolderName),
	)
	if err != nil {
		return takenError(err)
	}
	if result.RowsAffected() == 0 {
		return ErrAssetNotFound
	}
	return nil
}

func (r *Repository) UpdateStatus(ctx context.Context, id int, status AssetStatus, assignedTo *int) error {
	result, err := r.pool.Exec(ctx,
		// An asset assigned to an employee no longer has an external holder.
		`UPDATE assets SET status=$1, assigned_to=$2,
		        holder_name=CASE WHEN $2::int IS NULL THEN holder_name ELSE NULL END,
		        updated_at=NOW()
		 WHERE id=$3 AND deleted_at IS NULL`,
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

// SetState writes the status, assigned employee and external holder of an imported asset in one go.
func (r *Repository) SetState(ctx context.Context, id int, status AssetStatus, assignedTo *int, holderName *string) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE assets SET status=$1, assigned_to=$2, holder_name=$3, updated_at=NOW()
		 WHERE id=$4 AND deleted_at IS NULL`,
		status, assignedTo, holderName, id,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrAssetNotFound
	}
	return nil
}

// SetWorkplaceFromEmployee moves the asset to the workplace of the employee who just took it. An employee without
// a workplace leaves the asset where it is: a blank in the employee table is not a statement about the asset.
func (r *Repository) SetWorkplaceFromEmployee(ctx context.Context, id, employeeID int) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE assets a SET workplace_id = e.workplace_id, updated_at=NOW()
		   FROM employees e
		 WHERE a.id=$1 AND e.id=$2 AND e.workplace_id IS NOT NULL AND a.deleted_at IS NULL`,
		id, employeeID,
	)
	return err
}

// employeeExists reports whether the employee exists and is not deleted.
func (r *Repository) employeeExists(ctx context.Context, id int) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE id = $1 AND deleted_at IS NULL)`, id).Scan(&ok)
	return ok, err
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
	var borrowDueDate *time.Time
	if evt.BorrowDueDate != nil {
		t, err := time.Parse("2006-01-02", *evt.BorrowDueDate)
		if err == nil {
			borrowDueDate = &t
		}
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO asset_lifecycle_events
		    (asset_id, event_type, employee_id, occurred_at, note,
		     assign_type, borrow_due_date, outbound_reason, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		evt.AssetID, evt.EventType, evt.EmployeeID, evt.OccurredAt, evt.Note,
		evt.AssignType, borrowDueDate, evt.OutboundReason, evt.CreatedBy,
	)
	return err
}

func (r *Repository) ListEvents(ctx context.Context, assetID int) ([]*LifecycleEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.asset_id, e.event_type, e.employee_id, emp.name,
		       e.occurred_at, e.note, e.assign_type, e.borrow_due_date, e.outbound_reason,
		       e.created_by, e.created_at
		FROM asset_lifecycle_events e
		LEFT JOIN employees emp ON emp.id = e.employee_id AND emp.deleted_at IS NULL
		WHERE e.asset_id = $1
		ORDER BY e.occurred_at DESC`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []*LifecycleEvent
	for rows.Next() {
		ev := &LifecycleEvent{}
		var borrowDueDate *time.Time
		if err := rows.Scan(&ev.ID, &ev.AssetID, &ev.EventType, &ev.EmployeeID, &ev.EmployeeName,
			&ev.OccurredAt, &ev.Note, &ev.AssignType, &borrowDueDate, &ev.OutboundReason,
			&ev.CreatedBy, &ev.CreatedAt); err != nil {
			return nil, err
		}
		if borrowDueDate != nil {
			s := borrowDueDate.Format("2006-01-02")
			ev.BorrowDueDate = &s
		}
		items = append(items, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if items == nil {
		items = []*LifecycleEvent{}
	}
	return items, rows.Err()
}

func (r *Repository) Stats(ctx context.Context, ownership AssetOwnership) (*AssetStats, error) {
	stats := &AssetStats{}
	// "" counts every asset; the report asks for company assets only.
	owner := string(ownership)
	scope, scopeArgs := assetScopeSQL(ctx, "", 2)
	args := append([]any{owner}, scopeArgs...)

	rows, err := r.pool.Query(ctx,
		`SELECT status, COUNT(*) FROM assets
		  WHERE deleted_at IS NULL AND ($1 = '' OR ownership = $1) AND `+scope+` GROUP BY status`, args...)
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
		case AssetStatusPendingRetire:
			stats.PendingRetire = count
		case AssetStatusRetired:
			stats.Retired = count
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	typeRows, err := r.pool.Query(ctx,
		`SELECT asset_type, COUNT(*) FROM assets
		  WHERE deleted_at IS NULL AND status != 'retired' AND ($1 = '' OR ownership = $1)
		  AND `+scope+` GROUP BY asset_type ORDER BY COUNT(*) DESC`, args...)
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
	if err := typeRows.Err(); err != nil {
		return nil, err
	}
	typeRows.Close()

	scope, scopeArgs = assetScopeSQL(ctx, "a", 2)
	args = append([]any{owner}, scopeArgs...)
	empRows, err := r.pool.Query(ctx, `
		SELECT e.id, e.name, a.name
		FROM assets a
		JOIN employees e ON e.id = a.assigned_to
		WHERE a.deleted_at IS NULL AND a.status = 'assigned' AND e.deleted_at IS NULL
		  AND ($1 = '' OR a.ownership = $1)
		AND `+scope+` ORDER BY e.name, a.name`, args...)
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
	if err := empRows.Err(); err != nil {
		return nil, err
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
	scope, args := assetScopeSQL(ctx, "a", 2)
	args = append([]any{date}, args...)

	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (a.id)
		    a.id, a.name, a.serial_number, a.asset_type, a.brand, a.model,
		    CASE e.event_type
		        WHEN 'inbound'      THEN 'in_stock'
		        WHEN 'assign'       THEN 'assigned'
		        WHEN 'unassign'     THEN 'in_stock'
		        WHEN 'repair_start' THEN 'under_repair'
		        WHEN 'repair_end'   THEN 'in_stock'
		        WHEN 'retire_request' THEN 'pending_retire'
		        WHEN 'outbound'     THEN 'retired'
		        ELSE 'in_stock'
		    END AS status,
		    CASE WHEN e.event_type = 'assign' THEN e.employee_id ELSE NULL END AS assigned_to,
		    CASE WHEN e.event_type = 'assign' THEN emp.name ELSE NULL END AS assignee_name
		FROM assets a
		JOIN asset_lifecycle_events e ON e.asset_id = a.id AND e.occurred_at <= $1
		LEFT JOIN employees emp ON emp.id = e.employee_id
		WHERE a.created_at <= $1 AND a.deleted_at IS NULL
		AND `+scope+` ORDER BY a.id, e.occurred_at DESC`, args...)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if items == nil {
		items = []*SnapshotAsset{}
	}
	return items, rows.Err()
}

type assetScanner interface {
	Scan(dest ...any) error
}

func scanAsset(row assetScanner) (*Asset, error) {
	a := &Asset{}
	var purchaseDate, warrantyExpiry *time.Time
	err := row.Scan(
		&a.ID, &a.AssetNo, &a.Name, &a.SerialNumber, &a.AssetType,
		&a.CategoryID, &a.CategoryName,
		&a.Brand, &a.Model, &purchaseDate, &a.PurchasePrice, &warrantyExpiry,
		&a.Status, &a.Ownership, &a.AssignedTo, &a.AssigneeName, &a.HolderName,
		&a.Notes, &a.Unit, &a.Quantity,
		&a.DepartmentID, &a.DepartmentName,
		&a.ManagerID, &a.ManagerName,
		&a.PurchaseChannel, &a.WorkplaceID, &a.WorkplaceName,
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

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func assetScopeSQL(ctx context.Context, alias string, index int) (string, []any) {
	ids, limited := datascope.From(ctx)
	if !limited {
		return "TRUE", nil
	}
	if alias != "" {
		alias += "."
	}
	if emp, self := datascope.IsSelf(ctx); self {
		return fmt.Sprintf("%sassigned_to=$%d AND $%d>0", alias, index, index), []any{emp}
	}
	if ids == nil {
		ids = []int{}
	}
	return fmt.Sprintf("%sdepartment_id=ANY($%d)", alias, index), []any{ids}
}
