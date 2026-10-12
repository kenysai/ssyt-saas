package invoice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"go.uber.org/zap"
)

var (
	// ErrInvalidInput wraps every problem with what the caller submitted (a 400).
	ErrInvalidInput       = errors.New("invalid invoice")
	ErrInvoiceNotFound    = errors.New("invoice not found")
	ErrInvoiceAlreadyVoid = errors.New("invoice is already void")
)

const (
	maxItems       = 9 // the template has nine rows
	maxQuantity    = 1_000_000
	maxUnitPrice   = 1_000_000_000
	maxShipping    = 1_000_000_000
	maxDescription = 2000
	maxLongText    = 2000
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

func parseDate(field, v string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", v)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return time.Time{}, invalid("%s must be a date like 2026-08-07", field)
	}
	return d, nil
}

func checkLen(field, v string, max int) error {
	if utf8.RuneCountInString(v) > max {
		return invalid("%s is too long (max %d characters)", field, max)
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
		return nil, nil, zero, "", invalid("%s", ErrInvalidSuffix.Error())
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = defaultCurrency
	}
	if _, ok := currencySymbols[currency]; !ok {
		return nil, nil, zero, "", invalid("currency %q is not supported", currency)
	}

	billTo := Party{Name: tidy(req.BillTo.Name), Address: tidy(req.BillTo.Address)}
	if billTo.Name == "" {
		return nil, nil, zero, "", invalid("bill_to.name is required")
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
	for field, v := range map[string]struct {
		v   string
		max int
	}{
		"bill_to.name": {billTo.Name, 255}, "bill_to.address": {billTo.Address, maxLongText},
		"ship_to.name": {shipTo.Name, 255}, "ship_to.address": {shipTo.Address, maxLongText},
		"comments": {content.Comments, maxLongText}, "salesperson": {content.Salesperson, 100},
		"po_number": {content.PONumber, 100}, "ship_via": {content.ShipVia, 100},
		"fob_point": {content.FOBPoint, 100}, "terms": {content.Terms, 255},
	} {
		if err := checkLen(field, v.v, v.max); err != nil {
			return nil, nil, zero, "", err
		}
	}

	if len(req.Items) == 0 {
		return nil, nil, zero, "", invalid("at least one line item is required")
	}
	if len(req.Items) > maxItems {
		return nil, nil, zero, "", invalid("at most %d line items fit on an invoice", maxItems)
	}
	var subtotal int64
	for i, in := range req.Items {
		n := i + 1
		desc := tidy(in.Description)
		if desc == "" {
			return nil, nil, zero, "", invalid("item %d: description is required", n)
		}
		if err := checkLen(fmt.Sprintf("item %d description", n), desc, maxDescription); err != nil {
			return nil, nil, zero, "", err
		}
		qty, err := hundredths(in.Quantity)
		if err != nil || qty <= 0 || in.Quantity > maxQuantity {
			return nil, nil, zero, "", invalid("item %d: quantity must be a positive number with at most 2 decimals, up to %d", n, maxQuantity)
		}
		unit, err := hundredths(in.UnitPrice)
		if err != nil || unit < 0 || in.UnitPrice > maxUnitPrice {
			return nil, nil, zero, "", invalid("item %d: unit price must be 0 or more with at most 2 decimals", n)
		}
		amount := lineAmount(qty, unit)
		subtotal += amount
		content.Items = append(content.Items, LineItem{
			Quantity: fromCents(qty), Description: desc, UnitPrice: fromCents(unit), Amount: fromCents(amount),
		})
	}

	rate, err := hundredths(req.TaxRate)
	if err != nil || rate < 0 || rate > 10000 {
		return nil, nil, zero, "", invalid("tax_rate must be between 0 and 100 with at most 2 decimals")
	}
	content.TaxRate = fromCents(rate)
	ship, err := hundredths(req.Shipping)
	if err != nil || ship < 0 || req.Shipping > maxShipping {
		return nil, nil, zero, "", invalid("shipping must be 0 or more with at most 2 decimals")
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
		return nil, invalid("seller_id does not match a seller")
	}
	inv, content, date, suffix, err := issue(req, seller)
	if err != nil {
		return nil, err
	}
	inv.CreatedBy = userID
	if err := s.repo.InsertInvoice(ctx, inv, date, suffix, content, req.SaveParty); err != nil {
		return nil, err
	}
	zap.L().Info("invoice issued", zap.String("invoice_no", inv.InvoiceNo), zap.String("by", userID),
		zap.String("currency", inv.Currency), zap.Float64("total", inv.Total))
	return s.repo.GetInvoice(ctx, inv.ID)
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
		return nil, invalid("a reason is required to void an invoice")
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
