package project

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository handles project data access
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository creates a new project repository
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Client operations

func (r *Repository) CreateClient(ctx context.Context, client *Client) error {
	query := `
		INSERT INTO clients (name, short_name, industry, contact_person, contact_email, contact_phone, address, notes, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		client.Name, client.ShortName, client.Industry, client.ContactPerson,
		client.ContactEmail, client.ContactPhone, client.Address, client.Notes,
		client.Status, now,
	).Scan(&client.ID, &client.CreatedAt, &client.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}
	return nil
}

func (r *Repository) GetClientByID(ctx context.Context, id int) (*Client, error) {
	query := `
		SELECT id, name, short_name, industry, contact_person, contact_email, contact_phone, address, notes, status, created_at, updated_at, deleted_at
		FROM clients WHERE id = $1 AND deleted_at IS NULL
	`

	client := &Client{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&client.ID, &client.Name, &client.ShortName, &client.Industry,
		&client.ContactPerson, &client.ContactEmail, &client.ContactPhone,
		&client.Address, &client.Notes, &client.Status,
		&client.CreatedAt, &client.UpdatedAt, &client.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get client: %w", err)
	}
	return client, nil
}

func (r *Repository) GetClientByName(ctx context.Context, name string) (*Client, error) {
	query := `
		SELECT id, name, short_name, industry, contact_person, contact_email, contact_phone, address, notes, status, created_at, updated_at, deleted_at
		FROM clients WHERE name = $1 AND deleted_at IS NULL
	`

	client := &Client{}
	err := r.pool.QueryRow(ctx, query, name).Scan(
		&client.ID, &client.Name, &client.ShortName, &client.Industry,
		&client.ContactPerson, &client.ContactEmail, &client.ContactPhone,
		&client.Address, &client.Notes, &client.Status,
		&client.CreatedAt, &client.UpdatedAt, &client.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get client by name: %w", err)
	}
	return client, nil
}

// The direct columns of a client a list request may sort by.
var clientSortFields = map[string]string{
	"name":           "name",
	"short_name":     "short_name",
	"industry":       "industry",
	"contact_person": "contact_person",
	"contact_email":  "contact_email",
	"contact_phone":  "contact_phone",
	"address":        "address",
	"status":         "status",
	"created_at":     "created_at",
}

const clientDefaultOrder = "name, id"

func (r *Repository) ListClients(ctx context.Context, filter *ClientFilter) ([]*Client, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "deleted_at IS NULL")

	if filter.Name != "" {
		conditions = append(conditions, fmt.Sprintf("name ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Name+"%")
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}

	whereClause := strings.Join(conditions, " AND ")

	orderBy, err := sorting.OrderBy(filter.Sort, filter.Order, clientSortFields, clientDefaultOrder, "id")
	if err != nil {
		return nil, 0, err
	}

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM clients WHERE %s", whereClause)
	var total int
	err = r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count clients: %w", err)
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
		SELECT id, name, short_name, industry, contact_person, contact_email, contact_phone, address, notes, status, created_at, updated_at, deleted_at
		FROM clients WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d
	`, whereClause, orderBy, argIndex, argIndex+1)

	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list clients: %w", err)
	}
	defer rows.Close()

	clients := make([]*Client, 0)
	for rows.Next() {
		client := &Client{}
		err := rows.Scan(
			&client.ID, &client.Name, &client.ShortName, &client.Industry,
			&client.ContactPerson, &client.ContactEmail, &client.ContactPhone,
			&client.Address, &client.Notes, &client.Status,
			&client.CreatedAt, &client.UpdatedAt, &client.DeletedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan client: %w", err)
		}
		clients = append(clients, client)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return clients, total, nil
}

func (r *Repository) UpdateClient(ctx context.Context, client *Client) error {
	query := `
		UPDATE clients SET name = $2, short_name = $3, industry = $4, contact_person = $5,
			contact_email = $6, contact_phone = $7, address = $8, notes = $9, status = $10, updated_at = $11
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		client.ID, client.Name, client.ShortName, client.Industry,
		client.ContactPerson, client.ContactEmail, client.ContactPhone,
		client.Address, client.Notes, client.Status, now,
	)

	if err != nil {
		return fmt.Errorf("failed to update client: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrClientNotFound
	}

	client.UpdatedAt = now
	return nil
}

func (r *Repository) DeleteClient(ctx context.Context, id int) error {
	query := `UPDATE clients SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete client: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrClientNotFound
	}
	return nil
}

// Project operations

func (r *Repository) CreateProject(ctx context.Context, project *Project) error {
	query := `
		INSERT INTO projects (client_id, name, code, description, status, phase, owner_id, project_manager_id, bu_id,
			start_date, end_date, estimated_end_date, contract_amount, billing_type, billing_frequency, notes,
			level_system_name, level_values, level_labels, cert_levels, client_owner_name, client_owner_phone,
			invoice_party_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $24)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()
	err := r.pool.QueryRow(ctx, query,
		project.ClientID, project.Name, project.Code, project.Description,
		project.Status, project.Phase, project.OwnerID, project.ProjectManagerID, project.BUID,
		project.StartDate, project.EndDate, project.EstimatedEndDate,
		project.ContractAmount, project.BillingType, project.BillingFrequency,
		project.Notes,
		project.LevelSystemName, project.LevelValues, project.LevelLabels, project.CertLevels,
		project.ClientOwnerName, project.ClientOwnerPhone,
		project.InvoicePartyID,
		now,
	).Scan(&project.ID, &project.CreatedAt, &project.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create project: %w", err)
	}
	return nil
}

func (r *Repository) GetProjectByID(ctx context.Context, id int) (*Project, error) {
	query := `
		SELECT p.id, p.client_id, p.name, p.code, p.description, p.status, p.phase, p.owner_id, p.project_manager_id, p.bu_id,
			p.start_date, p.end_date, p.estimated_end_date, p.contract_amount, p.billing_type, p.billing_frequency, p.notes,
			p.level_system_name, p.level_values, p.level_labels, p.cert_levels,
			p.client_owner_name, p.client_owner_phone,
			p.created_at, p.updated_at, p.deleted_at,
			ip.id, ip.name, ip.address, ip.note, ip.use_count
		FROM projects p LEFT JOIN invoice_parties ip ON ip.id = p.invoice_party_id AND ip.deleted_at IS NULL
		WHERE p.id = $1 AND p.deleted_at IS NULL
	`

	project := &Project{}
	var partyID, partyUse *int
	var partyName, partyAddress, partyNote *string
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&project.ID, &project.ClientID, &project.Name, &project.Code, &project.Description,
		&project.Status, &project.Phase, &project.OwnerID, &project.ProjectManagerID, &project.BUID,
		&project.StartDate, &project.EndDate, &project.EstimatedEndDate,
		&project.ContractAmount, &project.BillingType, &project.BillingFrequency, &project.Notes,
		&project.LevelSystemName, &project.LevelValues, &project.LevelLabels, &project.CertLevels,
		&project.ClientOwnerName, &project.ClientOwnerPhone,
		&project.CreatedAt, &project.UpdatedAt, &project.DeletedAt,
		&partyID, &partyName, &partyAddress, &partyNote, &partyUse,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	project.InvoicePartyID, project.InvoiceParty = invoiceParty(partyID, partyName, partyAddress, partyNote, partyUse)
	return project, nil
}

// invoiceParty builds the project's party out of the LEFT JOINed columns (nil when there is none). The id is set on
// the project only when the entry is still there, so a project left pointing at a removed one reads as unset.
func invoiceParty(id *int, name, address, note *string, useCount *int) (*int, *InvoicePartyInfo) {
	if id == nil {
		return nil, nil
	}
	party := &InvoicePartyInfo{ID: *id, Name: deref(name), Address: deref(address), Note: deref(note)}
	if useCount != nil {
		party.UseCount = *useCount
	}
	return id, party
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// projectScopeCondition narrows a query on projects (aliased p) to the projects the caller may see: their own, or
// those of their departments. It returns "" when the whole company is in scope, and the arguments it used so the
// caller can bind them at argIndex.
func projectScopeCondition(ctx context.Context, argIndex int) (string, []any, int) {
	if selfEmpID, self := datascope.IsSelf(ctx); self {
		if selfEmpID > 0 {
			return fmt.Sprintf(`(
				p.owner_id = $%d OR p.project_manager_id = $%d OR EXISTS (
					SELECT 1 FROM project_assignments pa
					WHERE pa.project_id = p.id AND pa.employee_id = $%d AND pa.deleted_at IS NULL
				)
			)`, argIndex, argIndex, argIndex), []any{selfEmpID}, argIndex + 1
		}
		return "FALSE", nil, argIndex
	}
	deptIDs, scoped := datascope.From(ctx)
	if !scoped || len(deptIDs) == 0 {
		return "", nil, argIndex
	}
	deptParts := []string{
		fmt.Sprintf("p.bu_id = ANY($%d)", argIndex),
		fmt.Sprintf(`EXISTS (
			SELECT 1 FROM employee_departments ed
			WHERE ed.department_id = ANY($%d) AND (ed.employee_id = p.owner_id OR ed.employee_id = p.project_manager_id)
		)`, argIndex),
		fmt.Sprintf(`EXISTS (
			SELECT 1 FROM project_assignments pa
			JOIN employee_departments ed ON ed.employee_id = pa.employee_id
			WHERE pa.project_id = p.id AND pa.deleted_at IS NULL AND ed.department_id = ANY($%d)
		)`, argIndex),
	}
	if empID := datascope.EmployeeID(ctx); empID > 0 {
		deptParts = append(deptParts, fmt.Sprintf("p.owner_id = %d OR p.project_manager_id = %d", empID, empID))
	}
	return "(" + strings.Join(deptParts, " OR ") + ")", []any{deptIDs}, argIndex + 1
}

// The direct columns of a project a list request may sort by. Client, BU, owner, member count and the other
// joined or counted columns are loaded after the page is read, so they are not sortable here.
var projectSortFields = map[string]string{
	"code": "p.code",
	"name": "p.name",
	"status": `CASE p.status
		WHEN 'active' THEN 1
		WHEN 'pending' THEN 2
		WHEN 'on_hold' THEN 3
		WHEN 'completed' THEN 4
		WHEN 'cancelled' THEN 5
		ELSE 6
	END`,
	"client_owner":      "p.client_owner_name",
	"client_owner_name": "p.client_owner_name",
	"start_date":        "p.start_date",
	"end_date":          "p.end_date",
}

const projectDefaultOrder = `CASE p.status
		WHEN 'active' THEN 1
		WHEN 'pending' THEN 2
		WHEN 'on_hold' THEN 3
		WHEN 'completed' THEN 4
		WHEN 'cancelled' THEN 5
		ELSE 6
	END, p.name, p.id`

func (r *Repository) ListProjects(ctx context.Context, filter *ProjectFilter) ([]*Project, int, error) {
	var conditions []string
	var args []any
	argIndex := 1

	conditions = append(conditions, "p.deleted_at IS NULL")

	if filter.Name != "" {
		conditions = append(conditions, fmt.Sprintf("p.name ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Name+"%")
		argIndex++
	}
	if filter.Code != "" {
		conditions = append(conditions, fmt.Sprintf("p.code ILIKE $%d", argIndex))
		args = append(args, "%"+filter.Code+"%")
		argIndex++
	}
	if filter.ClientID != nil {
		conditions = append(conditions, fmt.Sprintf("p.client_id = $%d", argIndex))
		args = append(args, *filter.ClientID)
		argIndex++
	}
	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("p.status = $%d", argIndex))
		args = append(args, filter.Status)
		argIndex++
	}
	if filter.OwnerID != nil {
		conditions = append(conditions, fmt.Sprintf("p.owner_id = $%d", argIndex))
		args = append(args, *filter.OwnerID)
		argIndex++
	}
	if filter.ProjectManagerID != nil {
		conditions = append(conditions, fmt.Sprintf("p.project_manager_id = $%d", argIndex))
		args = append(args, *filter.ProjectManagerID)
		argIndex++
	}
	if filter.BUID != nil {
		if *filter.BUID == -1 {
			conditions = append(conditions, `(
				p.bu_id IS NULL AND (
					p.owner_id IS NULL OR NOT EXISTS (
						SELECT 1 FROM employee_departments ed
						JOIN departments d ON d.id = ed.department_id AND d.deleted_at IS NULL
						WHERE ed.employee_id = p.owner_id
					)
				)
			)`)
		} else {
			conditions = append(conditions, fmt.Sprintf(`COALESCE(
				p.bu_id,
				(
					WITH RECURSIVE anc AS (
						SELECT d.id, d.parent_id, ed.is_primary, d.id AS start_id, 0 AS depth
						FROM employee_departments ed
						JOIN departments d ON d.id = ed.department_id AND d.deleted_at IS NULL
						WHERE ed.employee_id = p.owner_id
						UNION ALL
						SELECT parent.id, parent.parent_id, anc.is_primary, anc.start_id, anc.depth + 1
						FROM departments parent
						JOIN anc ON anc.parent_id = parent.id
						WHERE parent.deleted_at IS NULL AND anc.depth < 20
					)
					SELECT id FROM anc
					WHERE parent_id IS NULL
					ORDER BY is_primary DESC, depth DESC, start_id ASC
					LIMIT 1
				)
			) = $%d`, argIndex))
			args = append(args, *filter.BUID)
			argIndex++
		}
	}
	if cond, scopeArgs, next := projectScopeCondition(ctx, argIndex); cond != "" {
		conditions = append(conditions, cond)
		args = append(args, scopeArgs...)
		argIndex = next
	}

	whereClause := strings.Join(conditions, " AND ")

	orderBy, err := sorting.OrderBy(filter.Sort, filter.Order, projectSortFields, projectDefaultOrder, "p.id")
	if err != nil {
		return nil, 0, err
	}

	// Count
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM projects p WHERE %s", whereClause)
	var total int
	err = r.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count projects: %w", err)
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

	// The headcount counts the people the request may see (a department-scoped request counts only its own
	// department's people, plus all members of projects where the caller is owner or project manager), so it
	// agrees with the member list the same request gets.
	memberScope := ""
	if ids, scoped := datascope.From(ctx); scoped {
		memberScope = " AND " + datascope.ConditionWithManagedProjects(ctx, "a.employee_id", "a.project_id", argIndex)
		args = append(args, ids)
		argIndex++
	}
	args = append(args, pageSize, offset)

	listQuery := fmt.Sprintf(`
		SELECT p.id, p.client_id, p.name, p.code, p.description, p.status, p.phase, p.owner_id, p.project_manager_id, p.bu_id,
			p.start_date, p.end_date, p.estimated_end_date, p.contract_amount, p.billing_type, p.billing_frequency, p.notes,
			p.level_system_name, p.level_values, p.level_labels, p.cert_levels,
			p.client_owner_name, p.client_owner_phone,
			p.created_at, p.updated_at, p.deleted_at,
			(SELECT COUNT(*) FROM project_assignments a
			 WHERE a.project_id = p.id AND a.status = 'active' AND a.deleted_at IS NULL%s) AS member_count,
			ip.id, ip.name, ip.address, ip.note, ip.use_count
		FROM projects p LEFT JOIN invoice_parties ip ON ip.id = p.invoice_party_id AND ip.deleted_at IS NULL
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, memberScope, whereClause, orderBy, argIndex, argIndex+1)

	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list projects: %w", err)
	}
	defer rows.Close()

	projects := make([]*Project, 0)
	for rows.Next() {
		project := &Project{}
		var partyID, partyUse *int
		var partyName, partyAddress, partyNote *string
		err := rows.Scan(
			&project.ID, &project.ClientID, &project.Name, &project.Code, &project.Description,
			&project.Status, &project.Phase, &project.OwnerID, &project.ProjectManagerID, &project.BUID,
			&project.StartDate, &project.EndDate, &project.EstimatedEndDate,
			&project.ContractAmount, &project.BillingType, &project.BillingFrequency, &project.Notes,
			&project.LevelSystemName, &project.LevelValues, &project.LevelLabels, &project.CertLevels,
			&project.ClientOwnerName, &project.ClientOwnerPhone,
			&project.CreatedAt, &project.UpdatedAt, &project.DeletedAt,
			&project.MemberCount,
			&partyID, &partyName, &partyAddress, &partyNote, &partyUse,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan project: %w", err)
		}
		project.InvoicePartyID, project.InvoiceParty = invoiceParty(partyID, partyName, partyAddress, partyNote, partyUse)
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return projects, total, nil
}

func (r *Repository) UpdateProject(ctx context.Context, project *Project) error {
	query := `
		UPDATE projects SET name = $2, code = $3, description = $4, phase = $5, owner_id = $6, project_manager_id = $7, bu_id = $8,
			start_date = $9, end_date = $10, estimated_end_date = $11, contract_amount = $12,
			billing_type = $13, billing_frequency = $14, notes = $15,
			level_system_name = $16, level_values = $17, level_labels = $18, cert_levels = $19,
			client_owner_name = $20, client_owner_phone = $21, invoice_party_id = $22, updated_at = $23
		WHERE id = $1 AND deleted_at IS NULL
	`

	now := time.Now()
	result, err := r.pool.Exec(ctx, query,
		project.ID, project.Name, project.Code, project.Description, project.Phase, project.OwnerID, project.ProjectManagerID, project.BUID,
		project.StartDate, project.EndDate, project.EstimatedEndDate, project.ContractAmount,
		project.BillingType, project.BillingFrequency, project.Notes,
		project.LevelSystemName, project.LevelValues, project.LevelLabels, project.CertLevels,
		project.ClientOwnerName, project.ClientOwnerPhone,
		project.InvoicePartyID,
		now,
	)

	if err != nil {
		return fmt.Errorf("failed to update project: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrProjectNotFound
	}

	project.UpdatedAt = now
	return nil
}

func (r *Repository) UpdateProjectStatus(ctx context.Context, id int, status ProjectStatus) error {
	query := `UPDATE projects SET status = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, status, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update project status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrProjectNotFound
	}
	return nil
}

func (r *Repository) DeleteProject(ctx context.Context, id int) error {
	query := `UPDATE projects SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrProjectNotFound
	}
	return nil
}

func (r *Repository) CreateStatusLog(ctx context.Context, log *ProjectStatusLog) error {
	query := `
		INSERT INTO project_status_logs (project_id, old_status, new_status, reason, changed_by, changed_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`

	err := r.pool.QueryRow(ctx, query,
		log.ProjectID, log.OldStatus, log.NewStatus, log.Reason, log.ChangedBy, log.ChangedAt,
	).Scan(&log.ID)

	if err != nil {
		return fmt.Errorf("failed to create status log: %w", err)
	}
	return nil
}

func (r *Repository) GetStatusLogs(ctx context.Context, projectID int) ([]*ProjectStatusLog, error) {
	query := `
		SELECT id, project_id, old_status, new_status, reason, changed_by, changed_at
		FROM project_status_logs WHERE project_id = $1 ORDER BY changed_at DESC
	`

	rows, err := r.pool.Query(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get status logs: %w", err)
	}
	defer rows.Close()

	logs := make([]*ProjectStatusLog, 0)
	for rows.Next() {
		log := &ProjectStatusLog{}
		err := rows.Scan(
			&log.ID, &log.ProjectID, &log.OldStatus, &log.NewStatus, &log.Reason, &log.ChangedBy, &log.ChangedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan status log: %w", err)
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return logs, nil
}

// Attachment operations

func (r *Repository) CreateAttachment(ctx context.Context, att *ProjectAttachment) error {
	query := `
		INSERT INTO project_attachments (project_id, name, file_type, file_path, file_size, description, uploaded_by, uploaded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, uploaded_at
	`

	err := r.pool.QueryRow(ctx, query,
		att.ProjectID, att.Name, att.FileType, att.FilePath, att.FileSize, att.Description, att.UploadedBy, att.UploadedAt,
	).Scan(&att.ID, &att.UploadedAt)

	if err != nil {
		return fmt.Errorf("failed to create attachment: %w", err)
	}
	return nil
}

func (r *Repository) GetAttachments(ctx context.Context, projectID int) ([]*ProjectAttachment, error) {
	query := `
		SELECT id, project_id, name, file_type, file_path, file_size, description, uploaded_by, uploaded_at, deleted_at
		FROM project_attachments WHERE project_id = $1 AND deleted_at IS NULL ORDER BY uploaded_at DESC
	`

	rows, err := r.pool.Query(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get attachments: %w", err)
	}
	defer rows.Close()

	attachments := make([]*ProjectAttachment, 0)
	for rows.Next() {
		att := &ProjectAttachment{}
		err := rows.Scan(
			&att.ID, &att.ProjectID, &att.Name, &att.FileType, &att.FilePath, &att.FileSize,
			&att.Description, &att.UploadedBy, &att.UploadedAt, &att.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan attachment: %w", err)
		}
		attachments = append(attachments, att)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return attachments, nil
}

func (r *Repository) DeleteAttachment(ctx context.Context, id int) error {
	query := `UPDATE project_attachments SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.pool.Exec(ctx, query, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to delete attachment: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrAttachmentNotFound
	}
	return nil
}

func (r *Repository) GetProjectByCode(ctx context.Context, code string) (*Project, error) {
	query := `
		SELECT id, client_id, name, code, description, status, phase, owner_id, project_manager_id, bu_id,
			start_date, end_date, estimated_end_date, contract_amount, billing_type, billing_frequency, notes,
			level_system_name, level_values, level_labels, cert_levels,
			client_owner_name, client_owner_phone, invoice_party_id,
			created_at, updated_at, deleted_at
		FROM projects WHERE code = $1 AND deleted_at IS NULL
	`

	project := &Project{}
	err := r.pool.QueryRow(ctx, query, code).Scan(
		&project.ID, &project.ClientID, &project.Name, &project.Code, &project.Description,
		&project.Status, &project.Phase, &project.OwnerID, &project.ProjectManagerID, &project.BUID,
		&project.StartDate, &project.EndDate, &project.EstimatedEndDate,
		&project.ContractAmount, &project.BillingType, &project.BillingFrequency, &project.Notes,
		&project.LevelSystemName, &project.LevelValues, &project.LevelLabels, &project.CertLevels,
		&project.ClientOwnerName, &project.ClientOwnerPhone, &project.InvoicePartyID,
		&project.CreatedAt, &project.UpdatedAt, &project.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get project by code: %w", err)
	}
	return project, nil
}

func (r *Repository) GetProjectByClientAndName(ctx context.Context, clientID int, name string) (*Project, error) {
	query := `
		SELECT id, client_id, name, code, description, status, phase, owner_id, project_manager_id, bu_id,
			start_date, end_date, estimated_end_date, contract_amount, billing_type, billing_frequency, notes,
			level_system_name, level_values, level_labels, cert_levels,
			client_owner_name, client_owner_phone, invoice_party_id,
			created_at, updated_at, deleted_at
		FROM projects WHERE client_id = $1 AND name = $2 AND deleted_at IS NULL
	`

	project := &Project{}
	err := r.pool.QueryRow(ctx, query, clientID, name).Scan(
		&project.ID, &project.ClientID, &project.Name, &project.Code, &project.Description,
		&project.Status, &project.Phase, &project.OwnerID, &project.ProjectManagerID, &project.BUID,
		&project.StartDate, &project.EndDate, &project.EstimatedEndDate,
		&project.ContractAmount, &project.BillingType, &project.BillingFrequency, &project.Notes,
		&project.LevelSystemName, &project.LevelValues, &project.LevelLabels, &project.CertLevels,
		&project.ClientOwnerName, &project.ClientOwnerPhone, &project.InvoicePartyID,
		&project.CreatedAt, &project.UpdatedAt, &project.DeletedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get project by client and name: %w", err)
	}
	return project, nil
}

// Invoice party operations

// GetInvoiceParty returns the saved customer entity with this id, or nil when there is none.
func (r *Repository) GetInvoiceParty(ctx context.Context, id int) (*InvoicePartyInfo, error) {
	party := &InvoicePartyInfo{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, address, note, use_count FROM invoice_parties WHERE id = $1 AND deleted_at IS NULL`, id,
	).Scan(&party.ID, &party.Name, &party.Address, &party.Note, &party.UseCount)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get the invoice party: %w", err)
	}
	return party, nil
}

// UpsertInvoiceParty saves an entity typed into the project form and returns its id. The same name and address
// (ignoring case and surrounding spaces) is the same entity, exactly as the toolbox sees it, so the project reuses
// the entry instead of adding a second one; its client is filled in when it was empty.
func (r *Repository) UpsertInvoiceParty(ctx context.Context, p *InvoicePartyInfo, clientID int, by string) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO invoice_parties (name, address, note, created_by, client_id)
		VALUES (btrim($1), btrim($2), btrim($3), $4, $5)
		ON CONFLICT (lower(btrim(name)), btrim(address)) WHERE deleted_at IS NULL DO UPDATE
		SET client_id = COALESCE(invoice_parties.client_id, EXCLUDED.client_id),
			note = CASE WHEN invoice_parties.note = '' THEN EXCLUDED.note ELSE invoice_parties.note END,
			updated_at = NOW()
		RETURNING id`, p.Name, p.Address, p.Note, by, clientID,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to save the invoice party: %w", err)
	}
	return id, nil
}

// ListInvoicePartyOptions returns the entities the caller may pick in a project form: the ones not claimed by any
// project yet (e.g. prepared in the invoicing tool first), or already used by a project the caller can see, so the
// saved customers of other departments' projects stay out of sight. keyword narrows them by name, address or note.
func (r *Repository) ListInvoicePartyOptions(ctx context.Context, keyword string, limit int) ([]*InvoicePartyInfo, error) {
	query := `SELECT ip.id, ip.name, ip.address, ip.note, ip.use_count
		FROM invoice_parties ip WHERE ip.deleted_at IS NULL`
	var args []any
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		query += fmt.Sprintf(` AND (ip.name ILIKE $%d OR ip.address ILIKE $%d OR ip.note ILIKE $%d)`, len(args), len(args), len(args))
	}
	scope, scopeArgs, _ := projectScopeCondition(ctx, len(args)+1)
	if scope != "" {
		args = append(args, scopeArgs...)
		query += fmt.Sprintf(` AND (
			NOT EXISTS (SELECT 1 FROM projects p WHERE p.invoice_party_id = ip.id AND p.deleted_at IS NULL)
			OR EXISTS (SELECT 1 FROM projects p WHERE p.invoice_party_id = ip.id AND p.deleted_at IS NULL AND %s)
		)`, scope)
	}
	args = append(args, limit)
	query += fmt.Sprintf(` ORDER BY ip.last_used_at DESC NULLS LAST, ip.use_count DESC, ip.name LIMIT $%d`, len(args))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list the invoice parties: %w", err)
	}
	defer rows.Close()
	out := make([]*InvoicePartyInfo, 0)
	for rows.Next() {
		party := &InvoicePartyInfo{}
		if err := rows.Scan(&party.ID, &party.Name, &party.Address, &party.Note, &party.UseCount); err != nil {
			return nil, fmt.Errorf("failed to scan the invoice party: %w", err)
		}
		out = append(out, party)
	}
	return out, rows.Err()
}

func (r *Repository) GetProjectOwner(ctx context.Context, ownerID int) (*EmployeeInfo, error) {
	query := `SELECT id, name, employee_no FROM employees WHERE id = $1 AND deleted_at IS NULL`

	info := &EmployeeInfo{}
	err := r.pool.QueryRow(ctx, query, ownerID).Scan(&info.ID, &info.Name, &info.EmployeeNo)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get project owner: %w", err)
	}
	return info, nil
}

// GetEmployeeBU resolves the top-level department (Business Unit) for an employee by walking up from their
// primary (or first) department to the root department (parent_id IS NULL).
func (r *Repository) GetEmployeeBU(ctx context.Context, employeeID int) (*BUInfo, error) {
	query := `
		WITH RECURSIVE anc AS (
			SELECT d.id, d.name, d.parent_id, ed.is_primary, d.id AS start_id, 0 AS depth
			FROM employee_departments ed
			JOIN departments d ON d.id = ed.department_id AND d.deleted_at IS NULL
			WHERE ed.employee_id = $1
			UNION ALL
			SELECT parent.id, parent.name, parent.parent_id, anc.is_primary, anc.start_id, anc.depth + 1
			FROM departments parent
			JOIN anc ON anc.parent_id = parent.id
			WHERE parent.deleted_at IS NULL AND anc.depth < 20
		)
		SELECT id, name FROM anc
		WHERE parent_id IS NULL
		ORDER BY is_primary DESC, depth DESC, start_id ASC
		LIMIT 1
	`
	bu := &BUInfo{}
	if err := r.pool.QueryRow(ctx, query, employeeID).Scan(&bu.ID, &bu.Name); err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get employee BU: %w", err)
	}
	return bu, nil
}

// GetBUByID returns a top-level department (parent_id IS NULL) by ID, or nil if not found / not top-level.
func (r *Repository) GetBUByID(ctx context.Context, buID int) (*BUInfo, error) {
	bu := &BUInfo{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, name FROM departments WHERE id = $1 AND parent_id IS NULL AND deleted_at IS NULL`, buID,
	).Scan(&bu.ID, &bu.Name)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get BU by id: %w", err)
	}
	return bu, nil
}

// GetBUByName returns a top-level department (parent_id IS NULL) by name (case-insensitive), or nil if not found.
func (r *Repository) GetBUByName(ctx context.Context, name string) (*BUInfo, error) {
	bu := &BUInfo{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, name FROM departments WHERE LOWER(name) = LOWER($1) AND parent_id IS NULL AND deleted_at IS NULL LIMIT 1`, name,
	).Scan(&bu.ID, &bu.Name)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get BU by name: %w", err)
	}
	return bu, nil
}

func (r *Repository) GetEmployeeByEmployeeNo(ctx context.Context, employeeNo string) (*EmployeeInfo, error) {
	query := `SELECT id, name, employee_no FROM employees WHERE employee_no = $1 AND deleted_at IS NULL`

	info := &EmployeeInfo{}
	err := r.pool.QueryRow(ctx, query, employeeNo).Scan(&info.ID, &info.Name, &info.EmployeeNo)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get employee by employee_no: %w", err)
	}
	return info, nil
}
