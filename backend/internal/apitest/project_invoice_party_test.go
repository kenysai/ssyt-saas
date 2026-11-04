//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// projectParty is the invoicing entity of a project as the API answers it.
func projectParty(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	p, _ := m["invoice_party"].(map[string]any)
	return p
}

func projectWithParty(t *testing.T, env *testutil.Env, clientID int, name string, party map[string]any) map[string]any {
	t.Helper()
	r := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id": clientID, "name": name, "bu_id": env.BU(t), "invoice_party": party})
	want(t, r, 201)
	return r.Map(t)
}

func listPartyOptions(t *testing.T, env *testutil.Env, who testutil.Identity, query string) []map[string]any {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/projects/invoice-parties"+query, nil)
	want(t, r, 200)
	var out []map[string]any
	r.Decode(t, &out)
	return out
}

// The entity an invoice is made out to belongs to the project: creating a project with one adds it to the saved
// customers, the same name and address is one entry, another address is another entry.
func TestProjectInvoicePartyIsSavedAndReused(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "ACME")

	first := projectWithParty(t, env, client, "P1", map[string]any{"name": "ACME Saigon", "address": "1 Road"})
	p1 := projectParty(t, first)
	if p1 == nil || p1["name"] != "ACME Saigon" || p1["address"] != "1 Road" {
		t.Fatalf("project created with an entity answers without it: %v", first)
	}
	partyID := int(p1["id"].(float64))
	if first["invoice_party_id"] != float64(partyID) {
		t.Fatalf("invoice_party_id = %v, want %d", first["invoice_party_id"], partyID)
	}
	// the entity is grouped under the project's client, so the toolbox can list it per customer
	if got := env.QueryInt(t, `SELECT client_id FROM invoice_parties WHERE id=$1`, partyID); got != client {
		t.Fatalf("client_id = %d, want %d", got, client)
	}

	// the same name and address is the same entry, spacing and case ignored
	second := projectWithParty(t, env, client, "P2", map[string]any{"name": " acme saigon ", "address": "1 Road "})
	if got := projectParty(t, second)["id"]; got != float64(partyID) {
		t.Fatalf("a second project with the same entity created another one: %v", got)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM invoice_parties`); n != 1 {
		t.Fatalf("want one entity, got %d", n)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM projects WHERE invoice_party_id=$1`, partyID); n != 2 {
		t.Fatalf("%d projects point at the entity, want 2", n)
	}

	// another address is another entity, even under the same name
	third := projectWithParty(t, env, client, "P3", map[string]any{"name": "ACME Saigon", "address": "2 Road"})
	if got := projectParty(t, third)["id"]; got == float64(partyID) {
		t.Fatal("another address must be another entity")
	}

	// a project can pick a saved entity instead of spelling it out
	fourth := env.Do(t, testutil.Admin, "POST", "/api/projects", map[string]any{
		"client_id": client, "name": "P4", "bu_id": env.BU(t), "invoice_party_id": partyID})
	want(t, fourth, 201)
	if got := projectParty(t, fourth.Map(t))["name"]; got != "ACME Saigon" {
		t.Fatalf("picked entity not answered: %v", got)
	}

	// the detail and the list carry it, so the page can prefill the form
	detail := env.Do(t, testutil.Admin, "GET", "/api/projects/"+itoa(idOf(first)), nil)
	want(t, detail, 200)
	if got := projectParty(t, detail.Map(t))["id"]; got != float64(partyID) {
		t.Fatalf("detail lost the entity: %v", got)
	}
	for _, item := range listPage(t, env.Do(t, testutil.Admin, "GET", "/api/projects?page_size=100", nil)).Items {
		if idOf(item) == idOf(first) && projectParty(t, item)["name"] != "ACME Saigon" {
			t.Fatalf("list lost the entity: %v", item)
		}
	}
}

func TestProjectInvoicePartyUpdateAndValidation(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "ACME")
	created := projectWithParty(t, env, client, "P", map[string]any{"name": "Old entity"})
	id := idOf(created)
	path := "/api/projects/" + itoa(id)
	oldID := int(projectParty(t, created)["id"].(float64))

	kept := env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "New entity", "address": "X"})
	want(t, kept, 201)
	newID := idOf(kept.Map(t))

	// omitted = unchanged, so saving the form without touching the field keeps the entity
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"name": "P renamed"}), 200)
	if got := projectParty(t, env.Do(t, testutil.Admin, "GET", path, nil).Map(t))["id"]; got != float64(oldID) {
		t.Fatalf("omitted entity changed: %v", got)
	}

	// switching to a saved entity, then clearing with 0
	want(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"invoice_party_id": newID}), 200)
	if got := projectParty(t, env.Do(t, testutil.Admin, "GET", path, nil).Map(t))["id"]; got != float64(newID) {
		t.Fatalf("switch failed: %v", got)
	}
	r := env.Do(t, testutil.Admin, "PUT", path, map[string]any{"invoice_party_id": 0})
	want(t, r, 200)
	if got := r.Map(t)["invoice_party"]; got != nil {
		t.Fatalf("clearing failed: %v", got)
	}

	// unknown entity, blank name and an over-long field are refused by code
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"invoice_party_id": 99999}), 400, "PROJECT_INVOICE_PARTY_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{"invoice_party": map[string]any{"name": "  "}}), 400, "PROJECT_INVOICE_PARTY_NAME_REQUIRED")
	long := strings.Repeat("名", 256)
	r = env.Do(t, testutil.Admin, "PUT", path, map[string]any{"invoice_party": map[string]any{"name": long}})
	wantErr(t, r, 400, "PROJECT_INVOICE_PARTY_FIELD_TOO_LONG")
	if f := errDetails(t, r)["field"]; f != "invoice_party_name" {
		t.Fatalf("details.field = %v", f)
	}
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{
		"invoice_party": map[string]any{"name": "E", "address": strings.Repeat("A", 2001)}}), 400, "PROJECT_INVOICE_PARTY_FIELD_TOO_LONG")
}

// The page offers the entities not yet claimed by any project (e.g. prepared in the invoicing tool first), plus the
// ones already used by a project the caller can see, while hiding entities used only by other people's projects.
func TestProjectInvoicePartyOptionsFollowProjectScope(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "ACME")
	mine := env.Employee(t, "owner")
	theirs := env.Employee(t, "other")
	loose := env.Project(t, client, "Loose", "L") // no entity, must not appear

	mineProject := projectWithParty(t, env, client, "Mine", map[string]any{"name": "My entity", "address": "1 Road"})
	env.Exec(t, `UPDATE projects SET owner_id=$1 WHERE id=$2`, mine, idOf(mineProject))
	env.Exec(t, `UPDATE projects SET owner_id=$1 WHERE id=$2`, theirs, loose)
	theirProject := projectWithParty(t, env, client, "Theirs", map[string]any{"name": "Their entity", "address": "2 Road"})
	env.Exec(t, `UPDATE projects SET owner_id=$1 WHERE id=$2`, theirs, idOf(theirProject))

	// an entity created in the invoicing tool before any project points at it can be picked in the project form
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-parties", map[string]any{"name": "Prepared entity", "address": "3 Road"}), 201)

	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope) VALUES ('t_party_own','t_party_own','',false,'own')
		ON CONFLICT (code) DO UPDATE SET data_scope='own'`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code='t_party_own' AND p.code='project:view' ON CONFLICT DO NOTHING`)
	scoped := env.CreateUser(t, "u-party-own", mine, "t_party_own")

	// without project:view the list stays shut
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/projects/invoice-parties", nil), 403)

	if got := listPartyOptions(t, env, testutil.Admin, ""); len(got) != 3 {
		t.Fatalf("admin sees all three entities (including the prepared one): %v", got)
	}
	got := listPartyOptions(t, env, scoped, "")
	if len(got) != 2 || got[0]["name"] != "My entity" || got[1]["name"] != "Prepared entity" {
		t.Fatalf("a project owner sees his own project's entity and the unclaimed one, not other people's: %v", got)
	}
	if got := listPartyOptions(t, env, testutil.Admin, "?keyword=their"); len(got) != 1 || got[0]["name"] != "Their entity" {
		t.Fatalf("keyword filter: %v", got)
	}
}
