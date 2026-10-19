//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestInvoiceErrorCodes(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	spare := env.InvoiceSeller(t, "Spare", false)
	gone := env.InvoiceSeller(t, "Gone", false)
	env.Exec(t, `UPDATE invoice_sellers SET deleted_at = NOW() WHERE id = $1`, gone)
	issued := idOf(issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07")))
	voided := idOf(issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07")))
	env.Exec(t, `UPDATE invoices SET status = 'void', void_reason = 'x', voided_at = NOW(), voided_by = 'admin' WHERE id = $1`, voided)
	party := env.QueryInt(t, `INSERT INTO invoice_parties (name, address, created_by) VALUES ('Acme', 'Hanoi', 'admin') RETURNING id`)
	env.QueryInt(t, `INSERT INTO invoice_parties (name, address, created_by) VALUES ('Other', 'Saigon', 'admin') RETURNING id`)

	inv := func(change func(b map[string]any)) map[string]any {
		b := invoiceBody(seller, "2026-08-07")
		if change != nil {
			change(b)
		}
		return b
	}
	item := func(qty, price any, desc string) []map[string]any {
		return []map[string]any{{"quantity": 1, "description": "ok", "unit_price": 1}, {"quantity": qty, "description": desc, "unit_price": price}}
	}
	fingerprint := func() int {
		return env.QueryInt(t, `SELECT (SELECT count(*) FROM invoices) * 10000 + (SELECT count(*) FROM invoices WHERE status = 'void') * 1000 +
			(SELECT count(*) FROM invoice_sellers WHERE deleted_at IS NULL) * 100 + (SELECT count(*) FROM invoice_parties WHERE deleted_at IS NULL)`)
	}
	before := fingerprint()

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/invoices", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/invoices", body: inv(nil), status: 403, code: "FORBIDDEN"},
		{name: "not JSON", method: "POST", path: "/api/invoices", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "items as text", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["items"] = "many" }),
			status: 400, code: "REQUEST_FIELD_INVALID", details: map[string]any{"field": "items"}},
		{name: "id", method: "GET", path: "/api/invoices/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},

		// issuing
		{name: "unknown seller", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["seller_id"] = 999999 }),
			status: 400, code: "INVOICE_SELLER_INVALID"},
		{name: "deleted seller", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["seller_id"] = gone }),
			status: 400, code: "INVOICE_SELLER_INVALID"},
		{name: "date", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["invoice_date"] = "2026/08/07" }),
			status: 400, code: "INVOICE_DATE_INVALID", details: map[string]any{"field": "invoice_date"}},
		{name: "ship date", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["ship_date"] = "soon" }),
			status: 400, code: "INVOICE_DATE_INVALID", details: map[string]any{"field": "ship_date"}},
		{name: "suffix", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["invoice_suffix"] = "S H" }),
			status: 400, code: "INVOICE_SUFFIX_INVALID"},
		{name: "currency", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["currency"] = "xxx" }),
			status: 400, code: "INVOICE_CURRENCY_UNSUPPORTED", details: map[string]any{"currency": "XXX"}},
		{name: "no customer", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["bill_to"] = map[string]any{"name": " "} }),
			status: 400, code: "INVOICE_BILL_TO_NAME_REQUIRED"},
		{name: "customer name too long", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["bill_to"] = map[string]any{"name": strings.Repeat("n", 256)} }),
			status: 400, code: "INVOICE_FIELD_TOO_LONG", details: map[string]any{"field": "bill_to_name", "max": float64(255)}},
		{name: "terms too long", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["terms"] = strings.Repeat("t", 256) }),
			status: 400, code: "INVOICE_FIELD_TOO_LONG", details: map[string]any{"field": "terms", "max": float64(255)}},
		{name: "no items", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["items"] = []any{} }),
			status: 400, code: "INVOICE_ITEMS_REQUIRED"},
		{name: "too many items", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) {
			items := make([]map[string]any, 10)
			for i := range items {
				items[i] = map[string]any{"quantity": 1, "description": "x", "unit_price": 1}
			}
			b["items"] = items
		}), status: 400, code: "INVOICE_ITEMS_TOO_MANY", details: map[string]any{"max": float64(9)}},
		{name: "item without description", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["items"] = item(1, 1, " ") }),
			status: 400, code: "INVOICE_ITEM_DESCRIPTION_REQUIRED", details: map[string]any{"item": float64(2)}},
		{name: "item description too long", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["items"] = item(1, 1, strings.Repeat("d", 2001)) }),
			status: 400, code: "INVOICE_FIELD_TOO_LONG", details: map[string]any{"field": "description", "max": float64(2000), "item": float64(2)}},
		{name: "item quantity", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["items"] = item(0, 1, "x") }),
			status: 400, code: "INVOICE_ITEM_QUANTITY_INVALID", details: map[string]any{"item": float64(2), "max": float64(1000000)}},
		{name: "item price", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["items"] = item(1, 1.005, "x") }),
			status: 400, code: "INVOICE_ITEM_PRICE_INVALID", details: map[string]any{"item": float64(2)}},
		{name: "tax rate", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["tax_rate"] = 101 }),
			status: 400, code: "INVOICE_TAX_RATE_INVALID"},
		{name: "shipping", method: "POST", path: "/api/invoices", body: inv(func(b map[string]any) { b["shipping"] = -1 }),
			status: 400, code: "INVOICE_SHIPPING_INVALID"},
		{name: "get unknown", method: "GET", path: "/api/invoices/999999", status: 404, code: "INVOICE_NOT_FOUND"},
		{name: "pdf of unknown", method: "GET", path: "/api/invoices/999999/pdf", status: 404, code: "INVOICE_NOT_FOUND"},

		// voiding
		{name: "void without reason", method: "POST", path: "/api/invoices/" + itoa(issued) + "/void", body: map[string]any{"reason": " "},
			status: 400, code: "INVOICE_VOID_REASON_REQUIRED"},
		{name: "void reason too long", method: "POST", path: "/api/invoices/" + itoa(issued) + "/void", body: map[string]any{"reason": strings.Repeat("r", 501)},
			status: 400, code: "INVOICE_FIELD_TOO_LONG", details: map[string]any{"field": "reason", "max": float64(500)}},
		{name: "void unknown", method: "POST", path: "/api/invoices/999999/void", body: map[string]any{"reason": "x"}, status: 404, code: "INVOICE_NOT_FOUND"},
		{name: "void twice", method: "POST", path: "/api/invoices/" + itoa(voided) + "/void", body: map[string]any{"reason": "x"}, status: 409, code: "INVOICE_ALREADY_VOID"},

		// sellers
		{name: "seller not JSON", method: "POST", path: "/api/invoice-sellers", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "seller without name", method: "POST", path: "/api/invoice-sellers", body: map[string]any{"name": " "}, status: 400, code: "INVOICE_SELLER_NAME_REQUIRED"},
		{name: "seller suffix", method: "POST", path: "/api/invoice-sellers", body: map[string]any{"name": "X", "invoice_suffix": "S-H"}, status: 400, code: "INVOICE_SUFFIX_INVALID"},
		{name: "seller field too long", method: "POST", path: "/api/invoice-sellers", body: map[string]any{"name": "X", "swift_code": strings.Repeat("S", 51)},
			status: 400, code: "INVOICE_FIELD_TOO_LONG", details: map[string]any{"field": "swift_code", "max": float64(50)}},
		{name: "seller id", method: "DELETE", path: "/api/invoice-sellers/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "update unknown seller", method: "PUT", path: "/api/invoice-sellers/999999", body: map[string]any{"name": "X"}, status: 404, code: "INVOICE_SELLER_NOT_FOUND"},
		{name: "delete unknown seller", method: "DELETE", path: "/api/invoice-sellers/999999", status: 404, code: "INVOICE_SELLER_NOT_FOUND"},
		{name: "delete the default seller", method: "DELETE", path: "/api/invoice-sellers/" + itoa(seller), status: 409, code: "INVOICE_DEFAULT_SELLER_UNDELETABLE"},
		{name: "unset the default seller", method: "PUT", path: "/api/invoice-sellers/" + itoa(seller), body: map[string]any{"name": "Seller", "is_default": false},
			status: 409, code: "INVOICE_DEFAULT_SELLER_REQUIRED"},

		// saved customers
		{name: "party without name", method: "POST", path: "/api/invoice-parties", body: map[string]any{"name": " ", "address": "x"}, status: 400, code: "INVOICE_PARTY_NAME_REQUIRED"},
		{name: "party note too long", method: "POST", path: "/api/invoice-parties", body: map[string]any{"name": "N", "note": strings.Repeat("n", 256)},
			status: 400, code: "INVOICE_FIELD_TOO_LONG", details: map[string]any{"field": "note", "max": float64(255)}},
		{name: "party taken", method: "POST", path: "/api/invoice-parties", body: map[string]any{"name": " ACME ", "address": "Hanoi"}, status: 409, code: "INVOICE_PARTY_TAKEN"},
		{name: "party renamed onto another", method: "PUT", path: "/api/invoice-parties/" + itoa(party), body: map[string]any{"name": "other", "address": "Saigon"},
			status: 409, code: "INVOICE_PARTY_TAKEN"},
		{name: "update unknown party", method: "PUT", path: "/api/invoice-parties/999999", body: map[string]any{"name": "x"}, status: 404, code: "INVOICE_PARTY_NOT_FOUND"},
		{name: "delete unknown party", method: "DELETE", path: "/api/invoice-parties/999999", status: 404, code: "INVOICE_PARTY_NOT_FOUND"},
	})

	if after := fingerprint(); after != before {
		t.Errorf("refused requests changed invoices, sellers or saved customers: %d, want %d", after, before)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM invoice_sellers WHERE id = $1 AND is_default`, seller); n != 1 {
		t.Error("a refused request changed the default seller")
	}
	_ = spare
}

// An internal error (the database refuses the write) is a 500 INTERNAL_ERROR that says nothing of it; before, the
// invoice handlers sent the database's own text.
func TestInvoiceInternalErrorsDoNotLeak(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	const secret = "secret-internal-detail-6618"
	failNextWrite(t, env, "invoices", secret)
	failNextWrite(t, env, "invoice_sellers", secret)
	for _, c := range []struct {
		path string
		body any
	}{
		{"/api/invoices", invoiceBody(seller, "2026-08-07")},
		{"/api/invoice-sellers", sellerBody("New")},
	} {
		r := env.Do(t, testutil.Admin, "POST", c.path, c.body)
		wantErr(t, r, 500, "INTERNAL_ERROR")
		noLeak(t, r, secret, "SQLSTATE")
	}
}
