package invoice

import (
	"errors"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"strings"
	"testing"
)

func testSeller() *Seller {
	return &Seller{ID: 7, Name: "Seller Co", Address: "1 Road", InvoiceSuffix: "SH"}
}

func baseRequest() *CreateInvoiceRequest {
	return &CreateInvoiceRequest{
		SellerID: 7, InvoiceDate: "2026-08-07",
		BillTo: Party{Name: "Customer Ltd", Address: "2 Street"},
		Items:  []LineItemInput{{Quantity: 1, Description: "Fees for Technical Services", UnitPrice: 143980.77}},
	}
}

func TestIssueMatchesTheTemplateInvoice(t *testing.T) {
	inv, content, date, suffix, err := issue(baseRequest(), testSeller())
	if err != nil {
		t.Fatal(err)
	}
	if inv.Subtotal != 143980.77 || inv.TaxAmount != 0 || inv.Shipping != 0 || inv.Total != 143980.77 {
		t.Fatalf("totals: %+v", inv)
	}
	if inv.Currency != "USD" || suffix != "SH" || date.Format("2006-01-02") != "2026-08-07" {
		t.Fatalf("defaults: %s %s %v", inv.Currency, suffix, date)
	}
	if content.Items[0].Amount != 143980.77 {
		t.Fatalf("the amount is quantity x unit price: %+v", content.Items[0])
	}
	// no Ship To given: it is the same as Bill To, as in the template
	if content.ShipTo != content.BillTo {
		t.Fatalf("ship to should default to bill to: %+v", content.ShipTo)
	}
}

func TestIssueTotals(t *testing.T) {
	req := baseRequest()
	req.Items = []LineItemInput{
		{Quantity: 2.5, Description: "a", UnitPrice: 19.99}, // 49.98
		{Quantity: 3, Description: "b", UnitPrice: 100},     // 300.00
	}
	req.TaxRate = 6.25
	req.Shipping = 12.5
	inv, _, _, _, err := issue(req, testSeller())
	if err != nil {
		t.Fatal(err)
	}
	// subtotal 349.98; tax 6.25% = 21.87375 -> 21.87; total 349.98 + 21.87 + 12.50
	if inv.Subtotal != 349.98 || inv.TaxAmount != 21.87 || inv.Total != 384.35 {
		t.Fatalf("totals: %+v", inv)
	}
}

func TestIssueOverridesAndTidies(t *testing.T) {
	req := baseRequest()
	req.InvoiceSuffix = " es "
	req.Currency = "eur"
	req.BillTo = Party{Name: "  Customer  ", Address: "line1\r\nline2 "}
	req.ShipTo = &Party{Name: "Warehouse", Address: "elsewhere"}
	_, content, _, suffix, err := issue(req, testSeller())
	if err != nil {
		t.Fatal(err)
	}
	if suffix != "ES" || content.BillTo.Name != "Customer" || content.BillTo.Address != "line1\nline2" {
		t.Fatalf("not tidied: %q %+v", suffix, content.BillTo)
	}
	if content.ShipTo.Name != "Warehouse" {
		t.Fatalf("an explicit ship to must be kept: %+v", content.ShipTo)
	}
}

func TestIssueRejectsBadInput(t *testing.T) {
	cases := map[string]struct {
		mutate func(*CreateInvoiceRequest)
		want   error
	}{
		"no date":            {func(r *CreateInvoiceRequest) { r.InvoiceDate = "" }, ErrDateInvalid},
		"bad date":           {func(r *CreateInvoiceRequest) { r.InvoiceDate = "07/08/2026" }, ErrDateInvalid},
		"bad ship date":      {func(r *CreateInvoiceRequest) { r.ShipDate = "soon" }, ErrDateInvalid},
		"bad suffix":         {func(r *CreateInvoiceRequest) { r.InvoiceSuffix = "S-H" }, ErrInvalidSuffix},
		"unknown currency":   {func(r *CreateInvoiceRequest) { r.Currency = "XXX" }, ErrCurrency},
		"no customer":        {func(r *CreateInvoiceRequest) { r.BillTo.Name = "  " }, ErrBillToNameRequired},
		"no items":           {func(r *CreateInvoiceRequest) { r.Items = nil }, ErrItemsRequired},
		"too many items":     {func(r *CreateInvoiceRequest) { r.Items = make([]LineItemInput, 10) }, ErrItemsTooMany},
		"no description":     {func(r *CreateInvoiceRequest) { r.Items[0].Description = " " }, ErrItemDescription},
		"zero quantity":      {func(r *CreateInvoiceRequest) { r.Items[0].Quantity = 0 }, ErrItemQuantity},
		"negative quantity":  {func(r *CreateInvoiceRequest) { r.Items[0].Quantity = -1 }, ErrItemQuantity},
		"huge quantity":      {func(r *CreateInvoiceRequest) { r.Items[0].Quantity = 2_000_000 }, ErrItemQuantity},
		"negative price":     {func(r *CreateInvoiceRequest) { r.Items[0].UnitPrice = -1 }, ErrItemPrice},
		"three decimals":     {func(r *CreateInvoiceRequest) { r.Items[0].UnitPrice = 1.005 }, ErrItemPrice},
		"negative tax":       {func(r *CreateInvoiceRequest) { r.TaxRate = -1 }, ErrTaxRate},
		"tax over 100":       {func(r *CreateInvoiceRequest) { r.TaxRate = 100.01 }, ErrTaxRate},
		"negative shipping":  {func(r *CreateInvoiceRequest) { r.Shipping = -5 }, ErrShipping},
		"long description":   {func(r *CreateInvoiceRequest) { r.Items[0].Description = strings.Repeat("x", 2001) }, ErrFieldTooLong},
		"long customer name": {func(r *CreateInvoiceRequest) { r.BillTo.Name = strings.Repeat("x", 256) }, ErrFieldTooLong},
	}
	for name, c := range cases {
		req := baseRequest()
		c.mutate(req)
		if _, _, _, _, err := issue(req, testSeller()); !errors.Is(err, c.want) {
			t.Errorf("%s: want %v, got %v", name, c.want, err)
		}
	}
}

// When several fields are too long, the one reported is always the first in the form's order, not whichever a map
// happened to give first: a too long customer name is also the (copied) ship-to name.
func TestTooLongFieldIsReportedInFormOrder(t *testing.T) {
	for i := 0; i < 50; i++ {
		req := baseRequest()
		req.BillTo.Name = strings.Repeat("x", 256)
		_, _, _, _, err := issue(req, testSeller())
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) || appErr.Details.(map[string]any)["field"] != "bill_to_name" {
			t.Fatalf("run %d: err = %v, want bill_to_name", i, err)
		}
		_, err = normalizeSeller(&SellerRequest{Name: strings.Repeat("n", 256), SwiftCode: strings.Repeat("s", 51)})
		if !errors.As(err, &appErr) || appErr.Details.(map[string]any)["field"] != "name" {
			t.Fatalf("run %d: seller err = %v, want name", i, err)
		}
		_, err = normalizeParty(&SavedPartyRequest{Name: strings.Repeat("n", 256), Note: strings.Repeat("o", 256)})
		if !errors.As(err, &appErr) || appErr.Details.(map[string]any)["field"] != "name" {
			t.Fatalf("run %d: party err = %v, want name", i, err)
		}
	}
}
