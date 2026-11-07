package invoice

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"go.uber.org/zap"
)

const (
	maxItems       = 9 // the template has nine rows
	maxQuantity    = 1_000_000
	maxUnitPrice   = 1_000_000_000
	maxShipping    = 1_000_000_000
	maxDescription = 2000
	maxLongText    = 2000
)

func parseDate(field, v string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", v)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return time.Time{}, ErrDateInvalid.With("field", field)
	}
	return d, nil
}

// lengthLimit is the longest a field may be, in characters.
type lengthLimit struct {
	field, v string
	max      int
}

func checkLen(field, v string, max int) error {
	if utf8.RuneCountInString(v) > max {
		return fieldTooLong(field, max)
	}
	return nil
}

// tidy trims and unifies line endings so what is saved is what gets printed.
func tidy(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// issue validates the request and works out every printed number. It does not touch the
// database, so it is where the rules live and where they are tested.
func issue(req *CreateInvoiceRequest, seller *Seller) (*Invoice, *Content, time.Time, string, error) {
	var zero time.Time
	date, err := parseDate("invoice_date", strings.TrimSpace(req.InvoiceDate))
	if err != nil {
		return nil, nil, zero, "", err
	}

	suffix := strings.ToUpper(strings.TrimSpace(req.InvoiceSuffix))
	if suffix == "" {
		suffix = seller.InvoiceSuffix
	}
	if !suffixPattern.MatchString(suffix) {
		return nil, nil, zero, "", ErrInvalidSuffix
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = defaultCurrency
	}
	if _, ok := currencySymbols[currency]; !ok {
		return nil, nil, zero, "", ErrCurrency.With("currency", currency)
	}

	billTo := Party{Name: tidy(req.BillTo.Name), Address: tidy(req.BillTo.Address)}
	if billTo.Name == "" {
		return nil, nil, zero, "", ErrBillToNameRequired
	}
	shipTo := billTo
	if req.ShipTo != nil && (tidy(req.ShipTo.Name) != "" || tidy(req.ShipTo.Address) != "") {
		shipTo = Party{Name: tidy(req.ShipTo.Name), Address: tidy(req.ShipTo.Address)}
	}

	content := &Content{
		Seller: SellerInfo{
			Name: seller.Name, Address: seller.Address, Phone: seller.Phone, Fax: seller.Fax,
			VATNumber: seller.VATNumber, BankName: seller.BankName, BankAddress: seller.BankAddress,
			BankAccount: seller.BankAccount, AccountName: seller.AccountName, SwiftCode: seller.SwiftCode,
		},
		BillTo: billTo, ShipTo: shipTo,
		Comments: tidy(req.Comments), Salesperson: tidy(req.Salesperson), PONumber: tidy(req.PONumber),
		ShipVia: tidy(req.ShipVia), FOBPoint: tidy(req.FOBPoint), Terms: tidy(req.Terms),
	}
	if sd := strings.TrimSpace(req.ShipDate); sd != "" {
		if _, err := parseDate("ship_date", sd); err != nil {
			return nil, nil, zero, "", err
		}
		content.ShipDate = sd
	}
	for _, l := range []lengthLimit{ // in the form's order, so the first too long field is the one reported
		{"bill_to_name", billTo.Name, 255}, {"bill_to_address", billTo.Address, maxLongText},
		{"ship_to_name", shipTo.Name, 255}, {"ship_to_address", shipTo.Address, maxLongText},
		{"comments", content.Comments, maxLongText}, {"salesperson", content.Salesperson, 100},
		{"po_number", content.PONumber, 100}, {"ship_via", content.ShipVia, 100},
		{"fob_point", content.FOBPoint, 100}, {"terms", content.Terms, 255},
	} {
		if err := checkLen(l.field, l.v, l.max); err != nil {
			return nil, nil, zero, "", err
		}
	}

	if len(req.Items) == 0 {
		return nil, nil, zero, "", ErrItemsRequired
	}
	if len(req.Items) > maxItems {
		return nil, nil, zero, "", ErrItemsTooMany.With("max", maxItems)
	}
	var subtotal int64
	for i, in := range req.Items {
		n := i + 1
		desc := tidy(in.Description)
		if desc == "" {
			return nil, nil, zero, "", ErrItemDescription.With("item", n)
		}
		if utf8.RuneCountInString(desc) > maxDescription {
			return nil, nil, zero, "", fieldTooLong("description", maxDescription).With("item", n)
		}
		qty, err := hundredths(in.Quantity)
		if err != nil || qty <= 0 || in.Quantity > maxQuantity {
			return nil, nil, zero, "", ErrItemQuantity.With("item", n, "max", maxQuantity)
		}
		unit, err := hundredths(in.UnitPrice)
		if err != nil || unit < 0 || in.UnitPrice > maxUnitPrice {
			return nil, nil, zero, "", ErrItemPrice.With("item", n)
		}
		amount := lineAmount(qty, unit)
		subtotal += amount
		content.Items = append(content.Items, LineItem{
			Quantity: fromCents(qty), Description: desc, UnitPrice: fromCents(unit), Amount: fromCents(amount),
		})
	}

	rate, err := hundredths(req.TaxRate)
	if err != nil || rate < 0 || rate > 10000 {
		return nil, nil, zero, "", ErrTaxRate
	}
	content.TaxRate = fromCents(rate)
	ship, err := hundredths(req.Shipping)
	if err != nil || ship < 0 || req.Shipping > maxShipping {
		return nil, nil, zero, "", ErrShipping
	}
	tax := taxAmount(subtotal, rate)

	inv := &Invoice{
		SellerID: &seller.ID, Currency: currency, BillToName: billTo.Name,
		Subtotal: fromCents(subtotal), TaxAmount: fromCents(tax), Shipping: fromCents(ship),
		Total: fromCents(subtotal + tax + ship),
	}
	return inv, content, date, suffix, nil
}

// CreateInvoice issues an invoice: it validates, computes the totals, takes the next number
// of the day and saves the whole thing as a record.
func (s *Service) CreateInvoice(ctx context.Context, req *CreateInvoiceRequest, userID string) (*Invoice, error) {
	seller, err := s.repo.GetSeller(ctx, req.SellerID)
	if err != nil {
		return nil, err
	}
	if seller == nil {
		return nil, ErrSellerInvalid
	}
	partyID, err := s.invoiceParty(ctx, req)
	if err != nil {
		return nil, err
	}
	inv, content, date, suffix, err := issue(req, seller)
	if err != nil {
		return nil, err
	}
	inv.CreatedBy = userID
	inv.ProjectID, inv.PartyID = req.ProjectID, partyID
	if err := s.repo.InsertInvoice(ctx, inv, date, suffix, content, req.SaveParty); err != nil {
		return nil, err
	}
	zap.L().Info("invoice issued", zap.String("invoice_no", inv.InvoiceNo), zap.String("by", userID),
		zap.String("currency", inv.Currency), zap.Float64("total", inv.Total))
	return s.repo.GetInvoice(ctx, inv.ID)
}

// invoiceParty works out which saved customer entity the invoice is made out to and makes the Bill To say it: the one
// the request names, else the project's own. An invoice issued from a project is therefore addressed to that
// project's entity without the form having to repeat it, and a correction to the entity reaches every new invoice.
func (s *Service) invoiceParty(ctx context.Context, req *CreateInvoiceRequest) (*int, error) {
	partyID := req.PartyID
	explicit := partyID != nil
	if req.ProjectID != nil {
		found, projectParty, err := s.repo.ProjectInvoiceParty(ctx, *req.ProjectID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, apperrors.ProjectNotFound
		}
		if partyID == nil {
			partyID = projectParty
		}
	}
	if partyID == nil {
		return nil, nil
	}
	party, err := s.repo.GetParty(ctx, *partyID)
	if err != nil {
		return nil, err
	}
	if party == nil {
		if explicit {
			return nil, ErrPartyNotFound
		}
		return nil, nil // the project's entity was removed: the invoice keeps the Bill To it was given
	}
	req.BillTo = Party{Name: party.Name, Address: party.Address}
	return partyID, nil
}

func (s *Service) GetInvoice(ctx context.Context, id int) (*Invoice, error) {
	inv, err := s.repo.GetInvoice(ctx, id)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return nil, ErrInvoiceNotFound
	}
	return inv, nil
}

func (s *Service) ListInvoices(ctx context.Context, f *InvoiceFilter) (*InvoiceListResponse, error) {
	f.Page, f.PageSize = pagination.Normalize(f.Page, f.PageSize)
	f.Keyword = strings.TrimSpace(f.Keyword)
	items, total, err := s.repo.ListInvoices(ctx, f)
	if err != nil {
		return nil, err
	}
	return &InvoiceListResponse{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// VoidInvoice cancels an issued invoice. Its number stays taken and its record stays as it
// was; only the status and the reason are added.
func (s *Service) VoidInvoice(ctx context.Context, id int, reason, userID string) (*Invoice, error) {
	reason = tidy(reason)
	if reason == "" {
		return nil, ErrVoidReasonRequired
	}
	if err := checkLen("reason", reason, 500); err != nil {
		return nil, err
	}
	changed, err := s.repo.VoidInvoice(ctx, id, reason, userID)
	if err != nil {
		return nil, err
	}
	if !changed {
		if _, err := s.GetInvoice(ctx, id); err != nil {
			return nil, err
		}
		return nil, ErrInvoiceAlreadyVoid
	}
	zap.L().Info("invoice voided", zap.Int("invoice_id", id), zap.String("by", userID))
	return s.GetInvoice(ctx, id)
}

// SetInvoiceProject files an existing invoice under a project, or with nil under none. Only the link changes: the
// bill-to on the invoice is the text it was printed with, so a project's entity never rewrites an issued invoice.
func (s *Service) SetInvoiceProject(ctx context.Context, id int, projectID *int) (*Invoice, error) {
	inv, err := s.GetInvoice(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, p := range []*int{inv.ProjectID, projectID} {
		if p == nil {
			continue
		}
		visible, err := s.repo.projectVisible(ctx, *p)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, apperrors.ProjectNotFound
		}
	}
	if projectID != nil {
		if *projectID <= 0 {
			return nil, apperrors.ProjectNotFound
		}
		found, _, err := s.repo.ProjectInvoiceParty(ctx, *projectID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, apperrors.ProjectNotFound
		}
	}
	found, err := s.repo.SetInvoiceProject(ctx, id, projectID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrInvoiceNotFound
	}
	if projectID != nil {
		zap.L().Info("invoice filed under a project", zap.Int("invoice_id", id), zap.Int("project_id", *projectID))
	}
	return s.GetInvoice(ctx, id)
}

// RenderPDF draws an invoice from its saved record, so the same invoice always prints the same.
func (s *Service) RenderPDF(ctx context.Context, id int) ([]byte, string, error) {
	inv, err := s.GetInvoice(ctx, id)
	if err != nil {
		return nil, "", err
	}
	data, err := renderPDF(inv)
	if err != nil {
		return nil, "", err
	}
	return data, inv.InvoiceNo + ".pdf", nil
}
