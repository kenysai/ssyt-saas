//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestCompanyCRUD(t *testing.T) {
	env := testutil.New(t)
	body := map[string]any{"name": "Acme", "employee_no_prefix": "AC", "employee_no_width": 4, "employee_no_next": 1}
	r := env.Do(t, testutil.Admin, "POST", "/api/companies", body)
	want(t, r, 201)
	c := r.Map(t)
	id := idOf(c)
	if c["employee_no_prefix"] != "AC" || c["is_wecom_synced"] != false {
		t.Fatalf("unexpected company %v", c)
	}

	body["name"] = "Acme 2"
	r = env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), body)
	want(t, r, 200)
	if r.Map(t)["name"] != "Acme 2" {
		t.Fatalf("not renamed: %s", r)
	}

	var items []map[string]any
	r = env.Do(t, testutil.Admin, "GET", "/api/companies", nil)
	r.Decode(t, &items)
	if len(items) != 2 { // 我司 + Acme 2
		t.Fatalf("want 2 companies, got %d", len(items))
	}

	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(id), nil), 204)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), body), 404)
}

func TestCompanyDuplicateName409(t *testing.T) {
	env := testutil.New(t)
	b := map[string]any{"name": "Dup", "employee_no_prefix": "D", "employee_no_width": 3, "employee_no_next": 1}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies", b), 201)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies", b), 409)
	// default company name also taken
	b["name"] = "我司"
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies", b), 409)
}

// Marking a company as the WeCom-synced one transfers the flag; there is never more than one.
func TestCompanyAtMostOneWeComSynced(t *testing.T) {
	env := testutil.New(t)
	b := map[string]any{"name": "Second Synced", "employee_no_prefix": "S", "employee_no_width": 3, "employee_no_next": 1, "is_wecom_synced": true}
	r := env.Do(t, testutil.Admin, "POST", "/api/companies", b)
	want(t, r, 201)
	newID := idOf(r.Map(t))
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_wecom_synced AND deleted_at IS NULL`); n != 1 {
		t.Fatalf("want exactly 1 synced company, got %d", n)
	}
	if env.QueryInt(t, `SELECT id FROM companies WHERE is_wecom_synced AND deleted_at IS NULL`) != newID {
		t.Fatal("flag should have moved to the new company")
	}
	// moving the flag back via update keeps the invariant
	b["name"], b["employee_no_prefix"] = "我司", "SS"
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(env.DefaultCompanyID(t)), b), 200)
	if env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_wecom_synced AND deleted_at IS NULL`) != 1 {
		t.Fatal("exactly one synced company expected after update")
	}
}

// Marking a company as ours transfers the marker; there is never more than one, so the dashboard has a single
// company to count instead of having to guess from a name.
func TestCompanyAtMostOneOwn(t *testing.T) {
	env := testutil.New(t)
	b := map[string]any{"name": "Our Group", "employee_no_prefix": "OG", "employee_no_width": 3, "employee_no_next": 1, "is_own": true}
	r := env.Do(t, testutil.Admin, "POST", "/api/companies", b)
	want(t, r, 201)
	newID := idOf(r.Map(t))
	if r.Map(t)["is_own"] != true {
		t.Fatalf("marker not kept: %s", r)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_own AND deleted_at IS NULL`); n != 1 {
		t.Fatalf("want exactly 1 company of ours, got %d", n)
	}
	if env.QueryInt(t, `SELECT id FROM companies WHERE is_own AND deleted_at IS NULL`) != newID {
		t.Fatal("the marker should sit on the company just created")
	}
	// moving the marker back via update keeps the invariant
	b["name"], b["employee_no_prefix"] = "我司", "SS"
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(env.DefaultCompanyID(t)), b), 200)
	if env.QueryInt(t, `SELECT id FROM companies WHERE is_own AND deleted_at IS NULL`) != env.DefaultCompanyID(t) {
		t.Fatal("marker should have moved to the company of the update")
	}
}

func TestCompanyDeleteBlocked(t *testing.T) {
	env := testutil.New(t)
	// synced company 我司 cannot be deleted
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(env.DefaultCompanyID(t)), nil), 409)

	// company with employees cannot be deleted
	cid := env.Company(t, "HasStaff", "H", 3, 1)
	env.Exec(t, `INSERT INTO employees (name, employee_no, status, company_id) VALUES ('x','H001','active',$1)`, cid)
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(cid), nil), 409)
}

func TestCompanyValidation400(t *testing.T) {
	env := testutil.New(t)
	ok := func() map[string]any {
		return map[string]any{"name": "V", "employee_no_prefix": "V", "employee_no_width": 4, "employee_no_next": 1}
	}
	mut := map[string]func(m map[string]any){
		"empty name":      func(m map[string]any) { m["name"] = "  " },
		"name too long":   func(m map[string]any) { m["name"] = strings.Repeat("n", 101) },
		"bad prefix":      func(m map[string]any) { m["employee_no_prefix"] = "A-B!" },
		"prefix too long": func(m map[string]any) { m["employee_no_prefix"] = strings.Repeat("A", 21) },
		"width zero":      func(m map[string]any) { m["employee_no_width"] = 0 },
		"width too big":   func(m map[string]any) { m["employee_no_width"] = 13 },
		"negative next":   func(m map[string]any) { m["employee_no_next"] = -1 },
	}
	for name, f := range mut {
		t.Run(name, func(t *testing.T) {
			b := ok()
			f(b)
			want(t, env.Do(t, testutil.Admin, "POST", "/api/companies", b), 400)
		})
	}
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies", "{not json"), 400)
}

// The switch in the company list: one company carries the flag, marking another moves it in the same transaction.
func TestCompanyWeComSyncedSwitch(t *testing.T) {
	env := testutil.New(t)
	synced := env.DefaultCompanyID(t)
	other := env.Company(t, "Switch Target", "SW", 3, 1)

	r := env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(other)+"/wecom-synced", map[string]any{"is_wecom_synced": true})
	want(t, r, 200)
	if r.Map(t)["is_wecom_synced"] != true {
		t.Fatalf("answer = %s, want the company marked", r)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_wecom_synced AND deleted_at IS NULL`); n != 1 {
		t.Fatalf("want exactly 1 synced company, got %d", n)
	}
	if env.QueryInt(t, `SELECT id FROM companies WHERE is_wecom_synced AND deleted_at IS NULL`) != other {
		t.Fatalf("the flag did not move to company %d", other)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE id = $1 AND NOT is_wecom_synced`, synced); n != 1 {
		t.Errorf("the previous company kept the flag")
	}

	// switching it off leaves no company marked
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(other)+"/wecom-synced", map[string]any{"is_wecom_synced": false}), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_wecom_synced AND deleted_at IS NULL`); n != 0 {
		t.Errorf("want no synced company, got %d", n)
	}

	// the same value again is a no-op, not an error
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(other)+"/wecom-synced", map[string]any{"is_wecom_synced": false}), 200)
}

func TestCompanyWeComSyncedSwitchRefusals(t *testing.T) {
	env := testutil.New(t)
	id := env.DefaultCompanyID(t)
	path := "/api/companies/" + itoa(id) + "/wecom-synced"

	wantErr(t, env.Do(t, testutil.User("t-none"), "PUT", path, map[string]any{"is_wecom_synced": true}), 403, "FORBIDDEN")
	if r := env.Do(t, testutil.Anonymous, "PUT", path, map[string]any{"is_wecom_synced": true}); r.Status != 401 {
		t.Errorf("anonymous: %s, want 401", r)
	}
	wantErr(t, env.Do(t, testutil.Admin, "PUT", path, map[string]any{}), 400, "COMPANY_WECOM_SYNC_REQUIRED")
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/999999/wecom-synced", map[string]any{"is_wecom_synced": true}), 404, "COMPANY_NOT_FOUND")
}
