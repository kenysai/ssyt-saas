//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func sellerBody(name string) map[string]any {
	return map[string]any{
		"name": name, "address": "1 Test Road\nTest City", "phone": "+00-000", "vat_number": "VAT-1",
		"bank_name": "Test Bank", "bank_account": "000111", "account_name": name, "swift_code": "TESTCNXX",
	}
}

func defaultSellerIDs(t *testing.T, env *testutil.Env) []int {
	t.Helper()
	rows, err := env.Pool.Query(context.Background(), `SELECT id FROM invoice_sellers WHERE is_default AND deleted_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestInvoiceSellerPermissions(t *testing.T) {
	env := testutil.New(t)
	// the real grants from the migration: a project manager can look sellers up but not manage them
	pm := env.CreateUser(t, "u-pm", 0, "project_manager")
	finance := env.CreateUser(t, "u-fin", 0, "finance")

	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/invoice-sellers", nil), 401)
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/invoice-sellers", nil), 403)
	want(t, env.Do(t, pm, "GET", "/api/invoice-sellers", nil), 200)
	want(t, env.Do(t, finance, "GET", "/api/invoice-sellers", nil), 200)

	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/invoice-sellers", sellerBody("A")), 401)
	want(t, env.Do(t, testutil.User("t-none"), "POST", "/api/invoice-sellers", sellerBody("A")), 403)
	want(t, env.Do(t, pm, "POST", "/api/invoice-sellers", sellerBody("A")), 403)
	r := env.Do(t, finance, "POST", "/api/invoice-sellers", sellerBody("A"))
	want(t, r, 201)
	id := idOf(r.Map(t))

	want(t, env.Do(t, pm, "PUT", "/api/invoice-sellers/"+itoa(id), sellerBody("A2")), 403)
	want(t, env.Do(t, pm, "DELETE", "/api/invoice-sellers/"+itoa(id), nil), 403)
	edit := sellerBody("A2")
	edit["is_default"] = true // A is the only seller, so the default; a PUT that leaves it out would unset it
	want(t, env.Do(t, finance, "PUT", "/api/invoice-sellers/"+itoa(id), edit), 200)
}

func TestInvoiceSellerCrudAndDefault(t *testing.T) {
	env := testutil.New(t)

	// validation: name required, suffix letters/digits only, lengths
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-sellers", map[string]any{"name": "  "}), 400)
	bad := sellerBody("S")
	bad["invoice_suffix"] = "S-H"
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-sellers", bad), 400)
	long := sellerBody("S")
	long["bank_account"] = strings.Repeat("9", 101)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/invoice-sellers", long), 400)

	// the first seller becomes the default on its own; the suffix defaults to SH, uppercase
	first := env.Do(t, testutil.Admin, "POST", "/api/invoice-sellers", sellerBody("First"))
	want(t, first, 201)
	firstID := idOf(first.Map(t))
	if got := first.Map(t); got["is_default"] != true || got["invoice_suffix"] != "SH" {
		t.Fatalf("first seller should be default with suffix SH: %v", got)
	}

	// a second seller is not the default unless asked; a new default takes the flag over
	second := sellerBody("Second")
	second["invoice_suffix"] = "es"
	r := env.Do(t, testutil.Admin, "POST", "/api/invoice-sellers", second)
	want(t, r, 201)
	secondID := idOf(r.Map(t))
	if r.Map(t)["is_default"] != false || r.Map(t)["invoice_suffix"] != "ES" {
		t.Fatalf("second seller: %v", r.Map(t))
	}
	if ids := defaultSellerIDs(t, env); len(ids) != 1 || ids[0] != firstID {
		t.Fatalf("default should still be the first seller: %v", ids)
	}
	upd := sellerBody("Second")
	upd["is_default"] = true
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-sellers/"+itoa(secondID), upd), 200)
	if ids := defaultSellerIDs(t, env); len(ids) != 1 || ids[0] != secondID {
		t.Fatalf("the flag should have moved to the second seller: %v", ids)
	}

	// the default cannot be unset or deleted; the old default can be deleted (soft)
	unset := sellerBody("Second")
	unset["is_default"] = false
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-sellers/"+itoa(secondID), unset), 409)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-sellers/"+itoa(secondID), nil), 409)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-sellers/"+itoa(firstID), nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM invoice_sellers WHERE id=$1 AND deleted_at IS NOT NULL`, firstID); n != 1 {
		t.Fatal("delete must be soft")
	}

	// deleted sellers disappear from the list and cannot be edited or deleted again
	list := env.Do(t, testutil.Admin, "GET", "/api/invoice-sellers", nil)
	want(t, list, 200)
	var items []map[string]any
	list.Decode(t, &items)
	if len(items) != 1 || int(items[0]["id"].(float64)) != secondID {
		t.Fatalf("list should only hold the second seller: %v", items)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/invoice-sellers/"+itoa(firstID), sellerBody("x")), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-sellers/"+itoa(firstID), nil), 404)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/invoice-sellers/abc", nil), 400)
}
