//go:build integration

package apitest

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func invoiceBody(sellerID int, date string) map[string]any {
	return map[string]any{
		"seller_id": sellerID, "invoice_date": date,
		"bill_to": map[string]any{"name": "CÔNG TY TNHH FLOATING CUBE", "address": "Tầng 4, Việt Nam\nTax code: 123"},
		"salesperson": "Stephen",
		"items": []map[string]any{
			{"quantity": 1, "description": "Fees for Technical Services\nEpos VN Project - July 2026", "unit_price": 143980.77},
		},
	}
}

func issueInvoice(t *testing.T, env *testutil.Env, who testutil.Identity, body map[string]any) map[string]any {
	t.Helper()
	r := env.Do(t, who, "POST", "/api/invoices", body)
	want(t, r, 201)
	return r.Map(t)
}

func TestInvoicePermissions(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	pm := env.CreateUser(t, "u-pm", 0, "project_manager")
	finance := env.CreateUser(t, "u-fin", 0, "finance")
	none := testutil.User("t-none")

	inv := issueInvoice(t, env, finance, invoiceBody(seller, "2026-08-07"))
	id := itoa(idOf(inv))

	for _, path := range []string{"/api/invoices", "/api/invoices/" + id, "/api/invoices/" + id + "/pdf"} {
		want(t, env.Do(t, testutil.Anonymous, "GET", path, nil), 401)
		want(t, env.Do(t, none, "GET", path, nil), 403)
		want(t, env.Do(t, pm, "GET", path, nil), 200)
	}
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/invoices", invoiceBody(seller, "2026-08-07")), 401)
	want(t, env.Do(t, none, "POST", "/api/invoices", invoiceBody(seller, "2026-08-07")), 403)
	want(t, env.Do(t, pm, "POST", "/api/invoices", invoiceBody(seller, "2026-08-07")), 201) // a project manager may issue

	// voiding is for finance and admin, not for project managers
	reason := map[string]any{"reason": "wrong customer"}
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/invoices/"+id+"/void", reason), 401)
	want(t, env.Do(t, none, "POST", "/api/invoices/"+id+"/void", reason), 403)
	want(t, env.Do(t, pm, "POST", "/api/invoices/"+id+"/void", reason), 403)
	want(t, env.Do(t, finance, "POST", "/api/invoices/"+id+"/void", reason), 200)
}

func TestInvoiceNumberingAndStoredRecord(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)

	first := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	second := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	otherDay := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-08"))
	if first["invoice_no"] != "2026080701SH" || second["invoice_no"] != "2026080702SH" || otherDay["invoice_no"] != "2026080801SH" {
		t.Fatalf("numbers: %v %v %v", first["invoice_no"], second["invoice_no"], otherDay["invoice_no"])
	}

	// the totals are the server's, and what was printed is stored whole
	if first["subtotal"] != 143980.77 || first["tax_amount"] != 0.0 || first["total"] != 143980.77 || first["currency"] != "USD" {
		t.Fatalf("totals/currency: %v", first)
	}
	var content string
	var total float64
	var seq int
	err := env.Pool.QueryRow(context.Background(),
		`SELECT content::text, total::float8, seq FROM invoices WHERE id=$1`, idOf(first)).Scan(&content, &total, &seq)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CÔNG TY TNHH FLOATING CUBE", "Tax code: 123", "Seller", "000111222", "Fees for Technical Services", "143980.77"} {
		if !strings.Contains(content, want) {
			t.Errorf("stored content lacks %q: %s", want, content)
		}
	}
	if total != 143980.77 || seq != 1 {
		t.Fatalf("stored total/seq: %v %d", total, seq)
	}

	// a suffix can be chosen per invoice (upper-cased); otherwise the seller's own is used
	body := invoiceBody(seller, "2026-08-09")
	body["invoice_suffix"] = "es"
	if no := issueInvoice(t, env, testutil.Admin, body)["invoice_no"]; no != "2026080901ES" {
		t.Fatalf("suffix override: %v", no)
	}
	env.Exec(t, `UPDATE invoice_sellers SET invoice_suffix='XY' WHERE id=$1`, seller)
	if no := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-10"))["invoice_no"]; no != "2026081001XY" {
		t.Fatalf("seller suffix: %v", no)
	}
}

func TestInvoiceComputesAmountsAndCurrency(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	body := invoiceBody(seller, "2026-08-07")
	body["currency"] = "eur"
	body["tax_rate"] = 6.25
	body["shipping"] = 12.5
	body["items"] = []map[string]any{
		{"quantity": 2.5, "description": "a", "unit_price": 19.99},
		{"quantity": 3, "description": "b", "unit_price": 100},
	}
	got := issueInvoice(t, env, testutil.Admin, body)
	if got["currency"] != "EUR" || got["subtotal"] != 349.98 || got["tax_amount"] != 21.87 || got["shipping"] != 12.5 || got["total"] != 384.35 {
		t.Fatalf("computed totals: %v", got)
	}
	items := got["content"].(map[string]any)["items"].([]any)
	if items[0].(map[string]any)["amount"] != 49.98 || items[1].(map[string]any)["amount"] != 300.0 {
		t.Fatalf("line amounts: %v", items)
	}
}

func TestInvoiceRejectsBadRequestsAndStoresNothing(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)

	mutate := map[string]func(map[string]any){
		"unknown seller": func(b map[string]any) { b["seller_id"] = 99999 },
		"no seller":      func(b map[string]any) { delete(b, "seller_id") },
		"bad date":       func(b map[string]any) { b["invoice_date"] = "2026/08/07" },
		"no customer":    func(b map[string]any) { b["bill_to"] = map[string]any{"name": ""} },
		"no items":       func(b map[string]any) { b["items"] = []any{} },
		"bad currency":   func(b map[string]any) { b["currency"] = "XXX" },
		"bad quantity":   func(b map[string]any) { b["items"] = []map[string]any{{"quantity": 0, "description": "a", "unit_price": 1}} },
		"three decimals": func(b map[string]any) { b["items"] = []map[string]any{{"quantity": 1, "description": "a", "unit_price": 1.005}} },
		"bad tax":        func(b map[string]any) { b["tax_rate"] = 101 },
		"bad suffix":     func(b map[string]any) { b["invoice_suffix"] = "S H" },
	}
	for name, m := range mutate {
		body := invoiceBody(seller, "2026-08-07")
		m(body)
		if r := env.Do(t, testutil.Admin, "POST", "/api/invoices", body); r.Status != 400 {
			t.Errorf("%s: want 400, got %s", name, r)
		}
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices", `{not json`), 400)
	if n := env.QueryInt(t, `SELECT count(*) FROM invoices`); n != 0 {
		t.Fatalf("rejected requests must store nothing, found %d invoices", n)
	}
	// a deleted seller cannot be invoiced from
	other := env.InvoiceSeller(t, "Gone", false)
	env.Exec(t, `UPDATE invoice_sellers SET deleted_at = NOW() WHERE id=$1`, other)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices", invoiceBody(other, "2026-08-07")), 400)
}

func TestInvoiceStaysAsIssuedWhenTheSellerChanges(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Original Co", true)
	spare := env.InvoiceSeller(t, "Spare Co", false)
	inv := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	id := itoa(idOf(inv))

	// rename it, change its bank account, make another the default, delete it
	edit := sellerBody("Renamed Co")
	edit["bank_account"] = "999999"
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-sellers/"+itoa(spare), map[string]any{"name": "Spare Co", "is_default": true}), 200)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-sellers/"+itoa(seller), edit), 200)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-sellers/"+itoa(seller), nil), 204)

	got := env.Do(t, testutil.Admin, "GET", "/api/invoices/"+id, nil)
	want(t, got, 200)
	seller0 := got.Map(t)["content"].(map[string]any)["seller"].(map[string]any)
	if seller0["name"] != "Original Co" || seller0["bank_account"] != "000111222" {
		t.Fatalf("an issued invoice must keep the seller as it was: %v", seller0)
	}
	// and it can still be printed
	pdf := env.Do(t, testutil.Admin, "GET", "/api/invoices/"+id+"/pdf", nil)
	want(t, pdf, 200)
	if !bytes.HasPrefix(pdf.Body, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
}

func TestInvoicePDFDownload(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	inv := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	r := env.Do(t, testutil.Admin, "GET", "/api/invoices/"+itoa(idOf(inv))+"/pdf", nil)
	want(t, r, 200)
	if ct := r.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content type %q", ct)
	}
	if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "2026080701SH.pdf") {
		t.Fatalf("content disposition %q", cd)
	}
	if !bytes.HasPrefix(r.Body, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/invoices/99999/pdf", nil), 404)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/invoices/abc/pdf", nil), 400)
}

func TestInvoiceVoid(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	first := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	id := itoa(idOf(first))

	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices/"+id+"/void", map[string]any{"reason": "  "}), 400)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices/99999/void", map[string]any{"reason": "x"}), 404)

	r := env.Do(t, testutil.Admin, "POST", "/api/invoices/"+id+"/void", map[string]any{"reason": "wrong customer"})
	want(t, r, 200)
	if m := r.Map(t); m["status"] != "void" || m["void_reason"] != "wrong customer" || m["total"] != 143980.77 {
		t.Fatalf("voided invoice: %v", m)
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices/"+id+"/void", map[string]any{"reason": "again"}), 409)

	// the number stays used: the next invoice of the day does not take it over
	if no := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))["invoice_no"]; no != "2026080702SH" {
		t.Fatalf("a void invoice's number must not be reused, got %v", no)
	}
	// a void invoice can still be printed (marked VOID)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/invoices/"+id+"/pdf", nil), 200)
}

func TestInvoiceNumbersAreUniqueUnderConcurrency(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	const n = 12
	numbers := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := env.Do(t, testutil.Admin, "POST", "/api/invoices", invoiceBody(seller, "2026-08-07"))
			if r.Status != 201 {
				t.Errorf("issue %d: %s", i, r)
				return
			}
			numbers[i], _ = r.Map(t)["invoice_no"].(string)
		}(i)
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, no := range numbers {
		seen[no] = true
	}
	if len(seen) != n {
		t.Fatalf("invoice numbers collided: %v", numbers)
	}
	for i := 1; i <= n; i++ {
		if no := fmt.Sprintf("20260807%02dSH", i); !seen[no] {
			t.Errorf("the day's numbers should run 01..%02d without gaps; missing %s (got %v)", n, no, numbers)
		}
	}
}

func TestInvoiceList(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	a := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	other := invoiceBody(seller, "2026-08-08")
	other["bill_to"] = map[string]any{"name": "Acme Corp"}
	b := issueInvoice(t, env, testutil.Admin, other)
	issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-09"))
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices/"+itoa(idOf(a))+"/void", map[string]any{"reason": "x"}), 200)

	nos := func(path string) []string {
		t.Helper()
		p := listPage(t, env.Do(t, testutil.Admin, "GET", path, nil))
		out := []string{}
		for _, it := range p.Items {
			out = append(out, it["invoice_no"].(string))
			if _, has := it["content"]; has {
				t.Error("a list row must not carry the whole content")
			}
		}
		return out
	}
	if got := nos("/api/invoices"); strings.Join(got, ",") != "2026080901SH,2026080801SH,2026080701SH" {
		t.Fatalf("newest first: %v", got)
	}
	if got := nos("/api/invoices?status=void"); strings.Join(got, ",") != a["invoice_no"].(string) {
		t.Fatalf("void filter: %v", got)
	}
	if got := nos("/api/invoices?keyword=acme"); strings.Join(got, ",") != b["invoice_no"].(string) {
		t.Fatalf("customer keyword: %v", got)
	}
	if got := nos("/api/invoices?keyword=20260807"); len(got) != 1 {
		t.Fatalf("number keyword: %v", got)
	}
	p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?page=2&page_size=2", nil))
	if p.Total != 3 || len(p.Items) != 1 || p.Page != 2 {
		t.Fatalf("paging: total=%d items=%d page=%d", p.Total, len(p.Items), p.Page)
	}
	row := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?status=void", nil)).Items[0]
	if row["bill_to_name"] != "CÔNG TY TNHH FLOATING CUBE" || row["status"] != "void" || row["created_by"] == "" {
		t.Fatalf("list row: %v", row)
	}
}
