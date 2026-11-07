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
	if rows := listParties(t, env, testutil.Admin, ""); len(rows) != 1 || rows[0]["in_use"] != true || rows[0]["used_by_projects"] != float64(0) {
		t.Fatalf("in_use stays true while an issued invoice references it: %v", rows)
	}
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-parties/"+partyID, nil), 409, "INVOICE_PARTY_IN_USE")

	// an entity nothing relies on can be deleted
	free := env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "Free", "address": "2 Road"})
	want(t, free, 201)
	if free.Map(t)["in_use"] != false {
		t.Fatalf("unused party reported in_use: %v", free.Map(t))
	}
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

// An invoice issued before the project link existed can still be filed under its project, from either side (the
// invoicing tool or the project), and taken back out; its printed content never changes.
func TestExistingInvoiceCanBeFiledUnderAProject(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	client := env.Client(t, "ACME")
	project := projectWithParty(t, env, client, "P", map[string]any{"name": "ACME Saigon", "address": "1 Road"})
	other := projectWithParty(t, env, client, "Q", map[string]any{"name": "ACME Hanoi", "address": "2 Road"})

	// issued on its own: no project, so no project shows it
	inv := issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))
	id := idOf(inv)
	if inv["project_id"] != nil {
		t.Fatalf("new invoice already carries a project: %v", inv)
	}
	if page := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?project_id="+itoa(idOf(project)), nil)); page.Total != 0 {
		t.Fatalf("project lists an unfiled invoice: %d", page.Total)
	}

	filed := env.Do(t, testutil.Admin, "PUT", "/api/invoices/"+itoa(id)+"/project", map[string]any{"project_id": idOf(project)})
	want(t, filed, 200)
	filedRow := filed.Map(t)
	if filedRow["project_id"] != float64(idOf(project)) || filedRow["project_name"] != "P" {
		t.Fatalf("filed invoice: %v", filedRow)
	}
	if name, _ := storedBillTo(t, env, id); name != "CÔNG TY TNHH FLOATING CUBE" {
		t.Fatalf("filing rewrote the Bill To: %q", name)
	}
	if page := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?project_id="+itoa(idOf(project)), nil)); page.Total != 1 {
		t.Fatalf("project does not list the filed invoice: %d", page.Total)
	}

	// it can be moved to another project, and taken out again
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoices/"+itoa(id)+"/project", map[string]any{"project_id": idOf(other)}), 200)
	if page := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?project_id="+itoa(idOf(project)), nil)); page.Total != 0 {
		t.Fatalf("the old project still lists it: %d", page.Total)
	}
	cleared := env.Do(t, testutil.Admin, "PUT", "/api/invoices/"+itoa(id)+"/project", map[string]any{"project_id": nil})
	want(t, cleared, 200)
	if cleared.Map(t)["project_id"] != nil || cleared.Map(t)["project_name"] != "" {
		t.Fatalf("cleared invoice: %v", cleared.Map(t))
	}

	// the project and the invoice must exist
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/invoices/"+itoa(id)+"/project", map[string]any{"project_id": 99999}), 404, "PROJECT_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/invoices/"+itoa(id)+"/project", map[string]any{"project_id": 0}), 404, "PROJECT_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/invoices/99999/project", map[string]any{"project_id": idOf(project)}), 404, "INVOICE_NOT_FOUND")
}

// Filing needs invoice visibility as well as permission to issue invoices or edit the visible project.
func TestFiledUnderAProjectPermissions(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	client := env.Client(t, "ACME")
	project := projectWithParty(t, env, client, "P", map[string]any{"name": "ACME Saigon", "address": "1 Road"})
	id := itoa(idOf(issueInvoice(t, env, testutil.Admin, invoiceBody(seller, "2026-08-07"))))
	body := map[string]any{"project_id": idOf(project)}

	roleWithScope(t, env, "t_invoice_viewer", "all", "invoice:view")
	viewer := env.CreateUser(t, "u-inv-viewer", 0, "t_invoice_viewer")
	roleWithScope(t, env, "t_project_editor", "all", "project:edit")
	editor := env.CreateUser(t, "u-proj-editor", 0, "t_project_editor")
	issuerEmployee := env.Employee(t, "Invoice manager")
	env.Exec(t, `UPDATE projects SET owner_id=$1 WHERE id=$2`, issuerEmployee, idOf(project))
	issuer := env.CreateUser(t, "u-inv-issuer", issuerEmployee, "project_manager") // may issue invoices, may run projects

	want(t, env.Do(t, testutil.Anonymous, "PUT", "/api/invoices/"+id+"/project", body), 401)
	want(t, env.Do(t, testutil.User("t-none"), "PUT", "/api/invoices/"+id+"/project", body), 403)
	want(t, env.Do(t, viewer, "PUT", "/api/invoices/"+id+"/project", body), 403)
	want(t, env.Do(t, editor, "PUT", "/api/invoices/"+id+"/project", body), 403)
	want(t, env.Do(t, issuer, "PUT", "/api/invoices/"+id+"/project", body), 200)
}

// A saved customer can be told which client it is invoiced for (so the toolbox groups them), and answers which
// projects invoice to it by name.
func TestInvoicePartyCarriesItsClientAndProjects(t *testing.T) {
	env := testutil.New(t)
	acme := env.Client(t, "ACME")
	other := env.Client(t, "Other")
	projectWithParty(t, env, acme, "P", map[string]any{"name": "ACME Saigon", "address": "1 Road"})

	rows := listParties(t, env, testutil.Admin, "")
	if len(rows) != 1 || rows[0]["client_id"] != float64(acme) || rows[0]["client_name"] != "ACME" {
		t.Fatalf("client of the project's entity: %v", rows)
	}
	if names, ok := rows[0]["used_by_project_names"].([]any); !ok || len(names) != 1 || names[0] != "P" {
		t.Fatalf("projects invoicing to it: %v", rows[0])
	}

	// a new entry can be created with its client, changed to another one, and cleared again
	created := env.Do(t, testutil.Admin, "POST", "/api/invoice-parties",
		map[string]any{"name": "Other entity", "address": "2 Road", "client_id": other})
	want(t, created, 201)
	fresh := created.Map(t)
	if fresh["client_id"] != float64(other) || fresh["client_name"] != "Other" {
		t.Fatalf("created entry: %v", fresh)
	}
	id := itoa(idOf(fresh))

	updated := env.Do(t, testutil.Admin, "PUT", "/api/invoice-parties/"+id,
		map[string]any{"name": "Other entity", "address": "2 Road", "client_id": acme})
	want(t, updated, 200)
	if updated.Map(t)["client_name"] != "ACME" {
		t.Fatalf("changed client: %v", updated.Map(t))
	}
	cleared := env.Do(t, testutil.Admin, "PUT", "/api/invoice-parties/"+id,
		map[string]any{"name": "Other entity", "address": "2 Road", "client_id": nil})
	want(t, cleared, 200)
	if cleared.Map(t)["client_id"] != nil || cleared.Map(t)["client_name"] != "" {
		t.Fatalf("cleared client: %v", cleared.Map(t))
	}

	// a client that does not exist is refused rather than left dangling
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-parties",
		map[string]any{"name": "Nowhere", "address": "", "client_id": 99999}), 404, "CLIENT_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-parties/"+id,
		map[string]any{"name": "Other entity", "client_id": 0}), 404, "CLIENT_NOT_FOUND")

	// a soft-deleted client is no longer reported on the entity
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/clients/"+itoa(other), nil), 204)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-parties/"+id,
		map[string]any{"name": "Other entity", "address": "2 Road", "client_id": acme}), 200)
	env.Exec(t, `UPDATE clients SET deleted_at = NOW() WHERE id = $1`, acme)
	afterDel := env.Do(t, testutil.Admin, "GET", "/api/invoice-parties?keyword=Other", nil)
	want(t, afterDel, 200)
	var afterRows []map[string]any
	afterDel.Decode(t, &afterRows)
	if len(afterRows) != 1 || afterRows[0]["client_id"] != nil || afterRows[0]["client_name"] != "" {
		t.Fatalf("soft-deleted client still reported: %v", afterRows)
	}
}
