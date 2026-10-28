//go:build integration

package apitest

import (
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// invoiceBodyFor is an invoice body with its own Bill To, so a test can see whether the project's entity wins.
func invoiceBodyFor(sellerID int, projectID int, billTo map[string]any) map[string]any {
	body := invoiceBody(sellerID, "2026-08-07")
	body["bill_to"] = billTo
	body["project_id"] = projectID
	return body
}

func storedBillTo(t *testing.T, env *testutil.Env, id int) (name, address string) {
	t.Helper()
	err := env.Pool.QueryRow(context.Background(),
		`SELECT content->'bill_to'->>'name', COALESCE(content->'bill_to'->>'address', '') FROM invoices WHERE id=$1`, id).
		Scan(&name, &address)
	if err != nil {
		t.Fatal(err)
	}
	return name, address
}

// An invoice issued for a project is made out to the project's entity, whatever Bill To the form sent, and the
// record keeps the project so the history can be read by project.
func TestInvoiceFollowsTheProjectParty(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	client := env.Client(t, "ACME")
	project := projectWithParty(t, env, client, "P", map[string]any{"name": "ACME Saigon", "address": "1 Road"})
	pp := projectParty(t, project)
	if pp == nil {
		t.Fatalf("project answers without an entity: %v", project)
	}
	partyID := int(pp["id"].(float64))

	inv := issueInvoice(t, env, testutil.Admin, invoiceBodyFor(seller, idOf(project), map[string]any{"name": "Somewhere else", "address": "9 Elsewhere"}))
	if inv["project_id"] != float64(idOf(project)) || inv["project_name"] != "P" || inv["party_id"] != float64(partyID) {
		t.Fatalf("record does not carry the project/entity: %v", inv)
	}
	if name, address := storedBillTo(t, env, idOf(inv)); name != "ACME Saigon" || address != "1 Road" {
		t.Fatalf("stored Bill To = %q / %q, want the project's entity", name, address)
	}

	// a second project of the same client with another entity keeps its own Bill To
	other := projectWithParty(t, env, client, "Q", map[string]any{"name": "ACME Hanoi", "address": "2 Road"})
	second := issueInvoice(t, env, testutil.Admin, invoiceBodyFor(seller, idOf(other), map[string]any{"name": "ACME Saigon", "address": "1 Road"}))
	if name, _ := storedBillTo(t, env, idOf(second)); name != "ACME Hanoi" {
		t.Fatalf("second project invoiced to %q", name)
	}

	// issuing does not rewrite the entity: the printed content is the snapshot, the entity is a reference
	if n := env.QueryInt(t, `SELECT count(*) FROM invoice_parties WHERE id=$1 AND name='ACME Saigon'`, partyID); n != 1 {
		t.Fatal("the entity was rewritten by issuing")
	}

	// the history can be narrowed to one project
	page := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?project_id="+itoa(idOf(project)), nil))
	if page.Total != 1 || idOf(page.Items[0]) != idOf(inv) {
		t.Fatalf("filter by project: total=%d", page.Total)
	}

	// a project without an entity keeps the Bill To the form sent, and is still recorded
	plain := env.Project(t, client, "Plain", "PL")
	loose := issueInvoice(t, env, testutil.Admin, invoiceBodyFor(seller, plain, map[string]any{"name": "Typed by hand", "address": "3 Road"}))
	if looseName, _ := storedBillTo(t, env, idOf(loose)); loose["party_id"] != nil || looseName != "Typed by hand" {
		t.Fatalf("project without entity: %v", loose)
	}

	// an explicitly chosen entity is used when no project is given, and a missing one is refused
	explicit := env.Do(t, testutil.Admin, "POST", "/api/invoices", func() map[string]any {
		body := invoiceBody(seller, "2026-08-07")
		body["party_id"] = partyID
		return body
	}())
	want(t, explicit, 201)
	if name, _ := storedBillTo(t, env, idOf(explicit.Map(t))); name != "ACME Saigon" {
		t.Fatalf("explicit entity ignored: %q", name)
	}

	// unknown project and unknown entity are answered by their own codes
	missing := invoiceBody(seller, "2026-08-07")
	missing["project_id"] = 99999
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/invoices", missing), 404, "PROJECT_NOT_FOUND")
	unknown := invoiceBody(seller, "2026-08-07")
	unknown["party_id"] = 99999
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/invoices", unknown), 404, "INVOICE_PARTY_NOT_FOUND")
}

// An entity a project or an invoice relies on cannot be deleted, so no record is left pointing at nothing.
func TestInvoicePartyInUseCannotBeDeleted(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	client := env.Client(t, "ACME")
	project := projectWithParty(t, env, client, "P", map[string]any{"name": "In use", "address": "1 Road"})
	partyID := itoa(int(projectParty(t, project)["id"].(float64)))

	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-parties/"+partyID, nil), 409, "INVOICE_PARTY_IN_USE")

	// the entity of an issued invoice counts too, even after the project stops using it
	issueInvoice(t, env, testutil.Admin, invoiceBodyFor(seller, idOf(project), map[string]any{"name": "In use", "address": "1 Road"}))
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/projects/"+itoa(idOf(project)), map[string]any{"invoice_party_id": 0}), 200)
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-parties/"+partyID, nil), 409, "INVOICE_PARTY_IN_USE")

	// an entity nothing relies on can be deleted
	free := env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "Free", "address": "2 Road"})
	want(t, free, 201)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-parties/"+itoa(idOf(free.Map(t))), nil), 204)
}

// The toolbox list answers the client each entity is invoiced for and how many projects use it.
func TestInvoicePartyListShowsClientAndProjectUse(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "ACME")
	projectWithParty(t, env, client, "P", map[string]any{"name": "ACME Saigon", "address": "1 Road"})

	rows := listParties(t, env, testutil.Admin, "")
	if len(rows) != 1 {
		t.Fatalf("rows: %v", rows)
	}
	if rows[0]["client_name"] != "ACME" || rows[0]["used_by_projects"] != float64(1) {
		t.Fatalf("client/use: %v", rows[0])
	}
}
