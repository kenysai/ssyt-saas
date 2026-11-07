package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/modules/project"
	"github.com/dgt-saas/backend/internal/pkg/sorting"
	"github.com/jackc/pgx/v5"
)

// invoiceSeqLock is the first key of the advisory lock that serializes number allocation
// for one invoice date (the second key is the date as YYYYMMDD).
const invoiceSeqLock int32 = 0x494e56 // "INV"

// InsertInvoice saves a new invoice and gives it the next number of its day. Allocating the
// number and inserting happen in one transaction under a per-date lock, so two invoices
// issued at the same moment never get the same number; UNIQUE (invoice_date, seq) is the
// backstop. The caller sets everything but ID, InvoiceNo, CreatedAt.
func (r *Repository) InsertInvoice(ctx context.Context, inv *Invoice, date time.Time, suffix string, content *Content, saveParty bool) error {
	raw, err := json.Marshal(content)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	dayKey := int32(date.Year()*10000 + int(date.Month())*100 + date.Day())
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, invoiceSeqLock, dayKey); err != nil {
		return err
	}
	var seq int
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM invoices WHERE invoice_date = $1`, date).Scan(&seq); err != nil {
		return err
	}
	inv.InvoiceNo = fmt.Sprintf("%s%02d%s", date.Format("20060102"), seq, suffix)
	inv.InvoiceDate = date.Format("2006-01-02")

	err = tx.QueryRow(ctx, `
		INSERT INTO invoices (invoice_no, invoice_date, seq, seller_id, currency, subtotal, tax_amount, shipping,
			total, content, status, created_by, project_id, party_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'issued',$11,$12,$13)
		RETURNING id, created_at`,
		inv.InvoiceNo, date, seq, inv.SellerID, inv.Currency, inv.Subtotal, inv.TaxAmount, inv.Shipping,
		inv.Total, raw, inv.CreatedBy, inv.ProjectID, inv.PartyID).Scan(&inv.ID, &inv.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert invoice: %w", err)
	}
	inv.Status = StatusIssued
	if err := recordPartyUse(ctx, tx, inv.PartyID, content.BillTo.Name, content.BillTo.Address, saveParty, inv.CreatedBy); err != nil {
		return fmt.Errorf("record the customer's use: %w", err)
	}
	return tx.Commit(ctx)
}

// ProjectInvoiceParty returns the saved customer entity the project invoices to. found is false when the project does
// not exist (or is deleted); partyID is nil when it has none.
func (r *Repository) ProjectInvoiceParty(ctx context.Context, projectID int) (found bool, partyID *int, err error) {
	err = r.pool.QueryRow(ctx, `SELECT invoice_party_id FROM projects WHERE id = $1 AND deleted_at IS NULL`,
		projectID).Scan(&partyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, fmt.Errorf("get the project's invoice party: %w", err)
	}
	return true, partyID, nil
}

const invoiceColumns = `i.id, i.invoice_no, i.invoice_date::text, i.seller_id, i.currency,
	COALESCE(i.content->'bill_to'->>'name', ''), i.subtotal::float8, i.tax_amount::float8, i.shipping::float8,
	i.total::float8, i.status, i.void_reason, i.voided_at, i.created_by, COALESCE(u.name, i.created_by), i.created_at,
	pr.id, i.party_id, COALESCE(pr.name, '')`

// invoiceJoins brings in the name of the person who issued the invoice and the name of its project.
const invoiceJoins = ` LEFT JOIN users u ON u.id = i.created_by LEFT JOIN projects pr ON pr.id = i.project_id AND pr.deleted_at IS NULL`

// SetInvoiceProject files an invoice under a project (nil: under none). found is false when the invoice does not exist.
// Only the link changes: the bill-to keeps the text the invoice was issued with.
func (r *Repository) SetInvoiceProject(ctx context.Context, id int, projectID *int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE invoices SET project_id = $2 WHERE id = $1`, id, projectID)
	if err != nil {
		return false, fmt.Errorf("set the invoice's project: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func scanInvoice(row pgx.Row) (*Invoice, error) {
	inv := &Invoice{}
	err := row.Scan(&inv.ID, &inv.InvoiceNo, &inv.InvoiceDate, &inv.SellerID, &inv.Currency, &inv.BillToName,
		&inv.Subtotal, &inv.TaxAmount, &inv.Shipping, &inv.Total, &inv.Status, &inv.VoidReason, &inv.VoidedAt,
		&inv.CreatedBy, &inv.CreatedByName, &inv.CreatedAt, &inv.ProjectID, &inv.PartyID, &inv.ProjectName)
	return inv, err
}

// GetInvoice returns the invoice with its content, or nil when there is none.
func (r *Repository) GetInvoice(ctx context.Context, id int) (*Invoice, error) {
	var raw []byte
	row := r.pool.QueryRow(ctx, `SELECT `+invoiceColumns+`, i.content
		FROM invoices i`+invoiceJoins+` WHERE i.id = $1`, id)
	inv := &Invoice{}
	err := row.Scan(&inv.ID, &inv.InvoiceNo, &inv.InvoiceDate, &inv.SellerID, &inv.Currency, &inv.BillToName,
		&inv.Subtotal, &inv.TaxAmount, &inv.Shipping, &inv.Total, &inv.Status, &inv.VoidReason, &inv.VoidedAt,
		&inv.CreatedBy, &inv.CreatedByName, &inv.CreatedAt, &inv.ProjectID, &inv.PartyID, &inv.ProjectName, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get invoice: %w", err)
	}
	inv.Content = &Content{}
	if err := json.Unmarshal(raw, inv.Content); err != nil {
		return nil, fmt.Errorf("decode invoice content: %w", err)
	}
	return inv, nil
}

// ListInvoices returns one page of invoices, newest first, without their content.
// The direct invoice columns the list may sort by. The Bill To name lives inside the JSONB content and the
// project / issuer names come from joins, so they are not sortable here.
var invoiceSortFields = map[string]string{
	"invoice_no":   "i.invoice_no",
	"invoice_date": "i.invoice_date",
	"currency":     "i.currency",
	"total":        "i.total",
	"status":       "i.status",
	"created_at":   "i.created_at",
}

const invoiceDefaultOrder = "i.invoice_date DESC, i.seq DESC, i.id DESC"

func (r *Repository) ListInvoices(ctx context.Context, f *InvoiceFilter) ([]*Invoice, int, error) {
	conds := []string{"TRUE"}
	var args []any
	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("i.status = $%d", len(args)))
	}
	if f.Keyword != "" {
		args = append(args, "%"+f.Keyword+"%")
		conds = append(conds, fmt.Sprintf("(i.invoice_no ILIKE $%d OR i.content->'bill_to'->>'name' ILIKE $%d)", len(args), len(args)))
	}
	if f.ProjectID != nil {
		args = append(args, *f.ProjectID)
		conds = append(conds, fmt.Sprintf("i.project_id = $%d", len(args)))
	}
	where := strings.Join(conds, " AND ")

	orderBy, err := sorting.OrderBy(f.Sort, f.Order, invoiceSortFields, invoiceDefaultOrder, "i.id")
	if err != nil {
		return nil, 0, err
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM invoices i WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count invoices: %w", err)
	}

	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM invoices i%s
		WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		invoiceColumns, invoiceJoins, where, orderBy, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list invoices: %w", err)
	}
	defer rows.Close()

	items := make([]*Invoice, 0)
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan invoice: %w", err)
		}
		items = append(items, inv)
	}
	return items, total, rows.Err()
}

// VoidInvoice marks an issued invoice void. It reports whether a row changed; false means
// the invoice does not exist or was already void (the caller tells them apart).
func (r *Repository) VoidInvoice(ctx context.Context, id int, reason, by string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE invoices SET status = 'void', void_reason = $2, voided_at = NOW(), voided_by = $3
		WHERE id = $1 AND status = 'issued'`, id, reason, by)
	if err != nil {
		return false, fmt.Errorf("void invoice: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) projectVisible(ctx context.Context, id int) (bool, error) {
	return project.NewRepository(r.pool).ProjectInScope(ctx, id)
}
