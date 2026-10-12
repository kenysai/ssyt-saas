//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func listParties(t *testing.T, env *testutil.Env, who testutil.Identity, query string) []map[string]any {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/invoice-parties"+query, nil)
	want(t, r, 200)
	var out []map[string]any
	r.Decode(t, &out)
	return out
}

func TestInvoicePartyPermissions(t *testing.T) {
	env := testutil.New(t)
	pm := env.CreateUser(t, "u-pm", 0, "project_manager")
	finance := env.CreateUser(t, "u-fin", 0, "finance")
	none := testutil.User("t-none")
	body := map[string]any{"name": "ACME VN", "address": "Hanoi"}

	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/invoice-parties", nil), 401)
	want(t, env.Do(t, none, "GET", "/api/invoice-parties", nil), 403)
	want(t, env.Do(t, none, "POST", "/api/invoice-parties", body), 403)

	// a project manager adds and changes entries but cannot delete them
	created := env.Do(t, pm, "POST", "/api/invoice-parties", body)
	want(t, created, 201)
	id := itoa(idOf(created.Map(t)))
	want(t, env.Do(t, pm, "PUT", "/api/invoice-parties/"+id, map[string]any{"name": "ACME VN Ltd", "address": "Hanoi"}), 200)
	want(t, env.Do(t, pm, "DELETE", "/api/invoice-parties/"+id, nil), 403)
	want(t, env.Do(t, finance, "DELETE", "/api/invoice-parties/"+id, nil), 204)
	want(t, env.Do(t, finance, "DELETE", "/api/invoice-parties/"+id, nil), 404)
	if got := listParties(t, env, testutil.Admin, ""); len(got) != 0 {
		t.Fatalf("deleted entry still listed: %v", got)
	}
}

func TestInvoicePartyValidationAndDuplicates(t *testing.T) {
	env := testutil.New(t)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "  ", "address": "x"}), 400)

	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "Acme", "address": "Hanoi"}), 201)
	// same name and address ignoring case and spaces is one entry; another address is another entry
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": " ACME ", "address": "Hanoi "}), 409)
	other := env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "Acme", "address": "Saigon branch", "note": "branch"})
	want(t, other, 201)

	// editing one into the other's name and address is refused too
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-parties/"+itoa(idOf(other.Map(t))), map[string]any{"name": "acme", "address": "Hanoi"}), 409)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-parties/9999", map[string]any{"name": "x"}), 404)

	// a deleted entry frees its name and address
	first := listParties(t, env, testutil.Admin, "?keyword=Hanoi")
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-parties/"+itoa(idOf(first[0])), nil), 204)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "Acme", "address": "Hanoi"}), 201)
}

func TestInvoiceSavesAndCountsParties(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)

	// not asked to save: nothing is kept
	issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	if got := listParties(t, env, testutil.Admin, ""); len(got) != 0 {
		t.Fatalf("saved without being asked: %v", got)
	}

	body := invoiceBody(seller, "2026-08-07")
	body["save_party"] = true
	issueInvoice(t, env, testutil.Admin, body)
	got := listParties(t, env, testutil.Admin, "")
	if len(got) != 1 || got[0]["use_count"] != 1.0 || got[0]["name"] != "CÔNG TY TNHH FLOATING CUBE" {
		t.Fatalf("after first save: %v", got)
	}

	// the same customer again (any case) counts a use and is not duplicated, with or without the flag
	again := invoiceBody(seller, "2026-08-08")
	again["bill_to"] = map[string]any{"name": "công ty tnhh floating cube", "address": "Tầng 4, Việt Nam\nTax code: 123"}
	issueInvoice(t, env, testutil.Admin, again)
	got = listParties(t, env, testutil.Admin, "")
	if len(got) != 1 || got[0]["use_count"] != 2.0 {
		t.Fatalf("after reuse: %v", got)
	}

	// the same name at another address is a new entity
	branch := invoiceBody(seller, "2026-08-08")
	branch["bill_to"] = map[string]any{"name": "CÔNG TY TNHH FLOATING CUBE", "address": "Da Nang"}
	branch["save_party"] = true
	issueInvoice(t, env, testutil.Admin, branch)
	if got = listParties(t, env, testutil.Admin, ""); len(got) != 2 {
		t.Fatalf("branch not saved separately: %v", got)
	}
}

func TestFailedInvoiceDoesNotSaveParty(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	body := invoiceBody(seller, "2026-08-07")
	body["save_party"] = true
	body["items"] = []map[string]any{} // refused: an invoice needs a line
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoices", body), 400)
	var n int
	if err := env.Pool.QueryRow(context.Background(), `SELECT count(*) FROM invoice_parties`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused invoice saved a customer: n=%d err=%v", n, err)
	}
}
