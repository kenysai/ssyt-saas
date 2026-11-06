//go:build integration

package apitest

import (
	"reflect"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func sortListNames(t *testing.T, env *testutil.Env, path string) []string {
	t.Helper()
	return sortListField(t, env, path, "name")
}

func sortListField(t *testing.T, env *testutil.Env, path, field string) []string {
	t.Helper()
	p := listPage(t, env.Do(t, testutil.Admin, "GET", path, nil))
	out := make([]string, 0, len(p.Items))
	for _, it := range p.Items {
		out = append(out, it[field].(string))
	}
	return out
}

func TestEmployeeListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	set := func(name, status, hireDate string) {
		id := env.Employee(t, name)
		var hire any
		if hireDate != "" {
			hire = hireDate
		}
		env.Exec(t, `UPDATE employees SET status=$1, hire_date=$2,
			resign_date = CASE WHEN $1::varchar = 'resigned' THEN business_today() - 30 END WHERE id=$3`, status, hire, id)
	}
	set("a-resigned", "resigned", "2024-01-01")
	set("b-active", "active", "2024-03-01")
	set("m-pending", "pending", "")
	set("z-active", "active", "2024-05-01")

	// An explicit sort covers every employee, not only the first page, and replaces the default status grouping.
	if got := sortListNames(t, env, "/api/employees?sort=name&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"a-resigned", "b-active", "m-pending", "z-active"}) {
		t.Fatalf("name asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/employees?sort=name&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"z-active", "m-pending", "b-active", "a-resigned"}) {
		t.Fatalf("name desc: %v", got)
	}

	// status sorts by the list's own order (active, pending, resigned), not by the stored text.
	if got := sortListNames(t, env, "/api/employees?sort=status&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"b-active", "z-active", "m-pending", "a-resigned"}) {
		t.Fatalf("status asc: %v", got)
	}

	// A descending date puts the newest first and people without a date last.
	if got := sortListNames(t, env, "/api/employees?sort=hire_date&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"z-active", "b-active", "a-resigned", "m-pending"}) {
		t.Fatalf("hire_date desc: %v", got)
	}

	// The order is stable across pages: page 1 + page 2 = the first four of the full order.
	p1 := sortListNames(t, env, "/api/employees?sort=name&order=asc&page_size=2&page=1")
	p2 := sortListNames(t, env, "/api/employees?sort=name&order=asc&page_size=2&page=2")
	if !reflect.DeepEqual(append(p1, p2...), []string{"a-resigned", "b-active", "m-pending", "z-active"}) {
		t.Fatalf("pages: %v %v", p1, p2)
	}

	want(t, env.Do(t, testutil.Admin, "GET", "/api/employees?sort=nope", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/employees?sort=name&order=sideways", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/employees?order=desc", nil), 400)
}

func TestProjectListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	client := env.Client(t, "C")
	alpha := env.Project(t, client, "Alpha", "P-A")
	zulu := env.Project(t, client, "Zulu", "P-Z")
	mid := env.Project(t, client, "Mid", "P-M")
	env.Exec(t, `UPDATE projects SET status='pending' WHERE id=$1`, zulu)
	env.Exec(t, `UPDATE projects SET status='completed' WHERE id=$1`, mid)
	env.Exec(t, `UPDATE projects SET client_owner_name='z-owner' WHERE id=$1`, zulu)
	env.Exec(t, `UPDATE projects SET client_owner_name='m-owner' WHERE id=$1`, mid)
	env.Exec(t, `UPDATE projects SET client_owner_name='a-owner' WHERE id=$1`, alpha)

	if got := sortListNames(t, env, "/api/projects?sort=name&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"Alpha", "Mid", "Zulu"}) {
		t.Fatalf("name asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/projects?sort=name&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"Zulu", "Mid", "Alpha"}) {
		t.Fatalf("name desc: %v", got)
	}
	// active (1), pending (2), completed (4), not the stored text order.
	if got := sortListNames(t, env, "/api/projects?sort=status&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"Alpha", "Zulu", "Mid"}) {
		t.Fatalf("status asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/projects?sort=code&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"Zulu", "Mid", "Alpha"}) {
		t.Fatalf("code desc: %v", got)
	}
	// The column the list calls client_owner sorts by the stored client-owner name.
	if got := sortListField(t, env, "/api/projects?sort=client_owner&order=asc&page_size=100", "client_owner_name"); !reflect.DeepEqual(got, []string{"a-owner", "m-owner", "z-owner"}) {
		t.Fatalf("client_owner asc: %v", got)
	}

	want(t, env.Do(t, testutil.Admin, "GET", "/api/projects?sort=nope", nil), 400)

	want(t, env.Do(t, testutil.Admin, "GET", "/api/projects?sort=member_count", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/projects?sort=name&order=up", nil), 400)
}

func TestClientListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	env.Client(t, "A客户")
	env.Client(t, "M客户")
	env.Client(t, "Z客户")

	if got := sortListNames(t, env, "/api/clients?sort=name&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"A客户", "M客户", "Z客户"}) {
		t.Fatalf("name asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/clients?sort=name&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"Z客户", "M客户", "A客户"}) {
		t.Fatalf("name desc: %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/clients?sort=notes", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/clients?sort=name&order=sideways", nil), 400)
}

func TestAssetListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO assets (name, asset_type, status, warranty_expiry) VALUES
		('Alpha','laptop','in_stock','2025-01-01'),
		('Zulu','phone','under_repair','2024-01-01'),
		('Mid','monitor','assigned',NULL)`)
	env.Exec(t, `INSERT INTO assets (name, asset_type, status, warranty_expiry) VALUES ('Beta','laptop','retired','2026-01-01')`)

	if got := sortListNames(t, env, "/api/assets?sort=name&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"Alpha", "Beta", "Mid", "Zulu"}) {
		t.Fatalf("name asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/assets?sort=name&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"Zulu", "Mid", "Beta", "Alpha"}) {
		t.Fatalf("name desc: %v", got)
	}
	// in_stock (0), assigned (1), under_repair (2), retired (3), not the stored text order.
	if got := sortListNames(t, env, "/api/assets?sort=status&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"Alpha", "Mid", "Zulu", "Beta"}) {
		t.Fatalf("status asc: %v", got)
	}
	// Descending expiry puts the newest first and the asset without one last.
	if got := sortListNames(t, env, "/api/assets?sort=warranty_expiry&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"Beta", "Alpha", "Zulu", "Mid"}) {
		t.Fatalf("warranty desc: %v", got)
	}

	want(t, env.Do(t, testutil.Admin, "GET", "/api/assets?sort=category_name", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/assets?sort=name&order=sideways", nil), 400)
}

func TestUserListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	for _, id := range []string{"u-sort-z", "u-sort-a", "u-sort-m"} {
		env.CreateUser(t, id, 0)
	}

	if got := sortListNames(t, env, "/api/users?search=u-sort&sort=name&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"u-sort-a", "u-sort-m", "u-sort-z"}) {
		t.Fatalf("name asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/users?search=u-sort&sort=name&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"u-sort-z", "u-sort-m", "u-sort-a"}) {
		t.Fatalf("name desc: %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/users?sort=roles", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/users?sort=name&order=sideways", nil), 400)
}

func TestInvoiceListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	seller := env.InvoiceSeller(t, "Seller", true)
	for _, date := range []string{"2026-01-03", "2026-01-01", "2026-01-02"} {
		issueInvoice(t, env, testutil.Admin, invoiceBody(seller, date))
	}

	if got := sortListField(t, env, "/api/invoices?sort=invoice_date&order=asc&page_size=100", "invoice_date"); !reflect.DeepEqual(got, []string{"2026-01-01", "2026-01-02", "2026-01-03"}) {
		t.Fatalf("invoice_date asc: %v", got)
	}
	// The default stays newest first.
	if got := sortListField(t, env, "/api/invoices?page_size=100", "invoice_date"); !reflect.DeepEqual(got, []string{"2026-01-03", "2026-01-02", "2026-01-01"}) {
		t.Fatalf("default: %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?sort=bill_to_name", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/invoices?sort=invoice_date&order=sideways", nil), 400)
}

func TestPendingChangeListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	run := env.QueryInt(t, `INSERT INTO wecom_sync_records (sync_type, status) VALUES ('department', 'completed') RETURNING id`)
	for _, id := range []string{"wx-z", "wx-a", "wx-m"} {
		env.Exec(t, `INSERT INTO wecom_sync_pending_changes (sync_record_id, entity_type, wecom_id, change_type, proposed_data, status)
			VALUES ($1, 'department', $2, 'create', '{}', 'pending')`, run, id)
	}

	if got := sortListField(t, env, "/api/wecom/sync/pending?sort=wecom_id&order=asc&page_size=100", "wecom_id"); !reflect.DeepEqual(got, []string{"wx-a", "wx-m", "wx-z"}) {
		t.Fatalf("wecom_id asc: %v", got)
	}
	if got := sortListField(t, env, "/api/wecom/sync/pending?sort=wecom_id&order=desc&page_size=100", "wecom_id"); !reflect.DeepEqual(got, []string{"wx-z", "wx-m", "wx-a"}) {
		t.Fatalf("wecom_id desc: %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/pending?sort=entity_name", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/pending?sort=wecom_id&order=sideways", nil), 400)
}

func TestTrashListSortsAllRows(t *testing.T) {
	env := testutil.New(t)
	ids := map[string]int{}
	for _, name := range []string{"z-candidate", "a-candidate", "m-candidate"} {
		ids[name] = env.Candidate(t, name, 0, "")
	}
	env.Exec(t, `UPDATE candidates SET deleted_at = '2026-01-01 10:00:00' WHERE id=$1`, ids["z-candidate"])
	env.Exec(t, `UPDATE candidates SET deleted_at = '2026-01-01 11:00:00' WHERE id=$1`, ids["a-candidate"])
	env.Exec(t, `UPDATE candidates SET deleted_at = '2026-01-01 12:00:00' WHERE id=$1`, ids["m-candidate"])

	if got := sortListNames(t, env, "/api/candidates/trash?sort=name&order=asc&page_size=100"); !reflect.DeepEqual(got, []string{"a-candidate", "m-candidate", "z-candidate"}) {
		t.Fatalf("name asc: %v", got)
	}
	if got := sortListNames(t, env, "/api/candidates/trash?sort=name&order=desc&page_size=100"); !reflect.DeepEqual(got, []string{"z-candidate", "m-candidate", "a-candidate"}) {
		t.Fatalf("name desc: %v", got)
	}
	// The default stays newest deletion first.
	if got := sortListNames(t, env, "/api/candidates/trash?page_size=100"); !reflect.DeepEqual(got, []string{"m-candidate", "a-candidate", "z-candidate"}) {
		t.Fatalf("default: %v", got)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates/trash?sort=job_title", nil), 400)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates/trash?sort=name&order=sideways", nil), 400)
}
