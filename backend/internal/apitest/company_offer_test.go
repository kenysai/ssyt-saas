//go:build integration

package apitest

import (
	"strings"
	"sync"
	"time"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func companyBody(name string, extra map[string]any) map[string]any {
	b := map[string]any{"name": name, "employee_no_prefix": "T", "employee_no_width": 4, "employee_no_next": 1}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func getCompany(t *testing.T, env *testutil.Env, id int) map[string]any {
	t.Helper()
	var items []map[string]any
	env.Do(t, testutil.Admin, "GET", "/api/companies", nil).Decode(t, &items)
	for _, c := range items {
		if idOf(c) == id {
			return c
		}
	}
	t.Fatalf("company %d is not in the list", id)
	return nil
}

// A company carries what an offer needs from its issuer; a new one starts from the legal name and empty clauses.
func TestCompanyOfferFields(t *testing.T) {
	env := testutil.New(t)

	r := env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Legal Name Ltd", nil))
	want(t, r, 201)
	c := r.Map(t)
	if c["display_name"] != "Legal Name Ltd" || c["hr_phone"] != "" || c["is_active"] != true || c["is_default"] != false ||
		c["version"] != float64(1) || c["offer_count"] != float64(0) {
		t.Fatalf("a new company: %v", c)
	}
	if c["offer_payroll_bank"] != "" || c["offer_internship_clause"] != "" || c["offer_valid_days"] != nil || c["offer_documents"] != "" {
		t.Fatalf("a new company must have no offer clauses: %v", c)
	}

	r = env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Second Ltd", map[string]any{
		"display_name": "  Second   Brand ", "hr_phone": " 021-1234 ", "offer_payroll_bank": "Test Bank",
		"offer_internship_clause": "a clause", "offer_valid_days": 5, "offer_documents": "ID card\nDiploma"}))
	want(t, r, 201)
	c = r.Map(t)
	if c["display_name"] != "Second Brand" || c["hr_phone"] != "021-1234" || c["offer_payroll_bank"] != "Test Bank" ||
		c["offer_internship_clause"] != "a clause" || c["offer_valid_days"] != float64(5) || c["offer_documents"] != "ID card\nDiploma" {
		t.Fatalf("a company with offer fields: %v", c)
	}
	id := idOf(c)

	// a display name that is empty means the legal name; one that is stored empty reads as the legal name
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Second Ltd", map[string]any{"display_name": "  "})), 200)
	if got := getCompany(t, env, id)["display_name"]; got != "Second Ltd" {
		t.Fatalf("an empty display name: %v", got)
	}
	env.Exec(t, `UPDATE companies SET display_name = '' WHERE id = $1`, id)
	if got := getCompany(t, env, id)["display_name"]; got != "Second Ltd" {
		t.Fatalf("a stored empty display name must read as the name: %v", got)
	}

	// a PUT that leaves the offer fields out keeps them; null clears the valid days
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Second Ltd", nil)), 200)
	c = getCompany(t, env, id)
	if c["hr_phone"] != "021-1234" || c["offer_payroll_bank"] != "Test Bank" || c["offer_valid_days"] != float64(5) || c["offer_documents"] != "ID card\nDiploma" {
		t.Fatalf("fields that were not sent must stay: %v", c)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Second Ltd", map[string]any{"offer_valid_days": nil, "hr_phone": ""})), 200)
	c = getCompany(t, env, id)
	if c["offer_valid_days"] != nil || c["hr_phone"] != "" || c["offer_payroll_bank"] != "Test Bank" {
		t.Fatalf("null clears the valid days, an empty string the phone: %v", c)
	}
}

func TestCompanyOfferFieldValidation(t *testing.T) {
	env := testutil.New(t)
	long := func(n int) string { return strings.Repeat("字", n) }
	cases := []struct {
		name  string
		extra map[string]any
		code  string
		max   float64
	}{
		{"display name", map[string]any{"display_name": long(129)}, "COMPANY_DISPLAY_NAME_TOO_LONG", 128},
		{"hr phone", map[string]any{"hr_phone": long(33)}, "COMPANY_HR_PHONE_TOO_LONG", 32},
		{"payroll bank", map[string]any{"offer_payroll_bank": long(65)}, "COMPANY_OFFER_PAYROLL_BANK_TOO_LONG", 64},
		{"internship clause", map[string]any{"offer_internship_clause": long(501)}, "COMPANY_OFFER_INTERNSHIP_CLAUSE_TOO_LONG", 500},
		{"documents", map[string]any{"offer_documents": long(2001)}, "COMPANY_OFFER_DOCUMENTS_TOO_LONG", 2000},
		{"valid days zero", map[string]any{"offer_valid_days": 0}, "COMPANY_OFFER_VALID_DAYS_INVALID", 0},
		{"valid days 91", map[string]any{"offer_valid_days": 91}, "COMPANY_OFFER_VALID_DAYS_INVALID", 0},
	}
	before := env.QueryInt(t, `SELECT count(*) FROM companies`)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Bad "+c.name, c.extra))
			wantErr(t, r, 400, c.code)
			if c.max > 0 && errDetails(t, r)["max"] != c.max {
				t.Fatalf("details: %v", errDetails(t, r))
			}
		})
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM companies`); n != before {
		t.Fatalf("refused requests stored %d companies", n-before)
	}
	// the exact limits are accepted
	r := env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Limits", map[string]any{
		"display_name": long(128), "hr_phone": long(32), "offer_payroll_bank": long(64), "offer_internship_clause": long(500),
		"offer_documents": long(2000), "offer_valid_days": 90}))
	want(t, r, 201)
}

func TestCompanyActiveOnlyAndOfferCount(t *testing.T) {
	env := testutil.New(t)
	off := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Off Co", nil)).Map(t))
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(off)+"/disable", nil), 200)
	var all, active []map[string]any
	env.Do(t, testutil.Admin, "GET", "/api/companies", nil).Decode(t, &all)
	env.Do(t, testutil.Admin, "GET", "/api/companies?active_only=true", nil).Decode(t, &active)
	if len(all) != 2 || len(active) != 1 || active[0]["name"] != "我司" {
		t.Fatalf("all %d, active %v", len(all), active)
	}
	wantErr(t, env.Do(t, testutil.Admin, "GET", "/api/companies?active_only=maybe", nil), 400, "REQUEST_PARAM_INVALID")

	// offer_count counts the offers of the company, of every status
	cand := env.Candidate(t, "Counted", 0, "t-rec-a")
	offerRow(t, env, cand, "草稿")
	offerRow(t, env, cand, "已撤回")
	if got := getCompany(t, env, env.DefaultCompanyID(t))["offer_count"]; got != float64(2) {
		t.Fatalf("offer_count: %v", got)
	}
}

func TestCompanyDefaultRules(t *testing.T) {
	env := testutil.New(t)
	def := env.DefaultCompanyID(t)
	a := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("A Co", nil)).Map(t))
	b := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("B Co", nil)).Map(t))
	defaults := func() []int {
		var ids []int
		rows, err := env.Pool.Query(t.Context(), `SELECT id FROM companies WHERE is_default AND deleted_at IS NULL ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		return ids
	}
	if got := defaults(); len(got) != 1 || got[0] != def {
		t.Fatalf("the seeded company is the default: %v", got)
	}

	// switching moves the flag, bumps both versions
	versionOf := func(id int) float64 { return getCompany(t, env, id)["version"].(float64) }
	vDef, vA := versionOf(def), versionOf(a)
	r := env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(a)+"/default", nil)
	want(t, r, 200)
	if r.Map(t)["is_default"] != true {
		t.Fatalf("answer: %s", r)
	}
	if got := defaults(); len(got) != 1 || got[0] != a {
		t.Fatalf("defaults after switching: %v", got)
	}
	if versionOf(def) != vDef+1 || versionOf(a) != vA+1 {
		t.Fatal("both companies must get a new version")
	}
	// again: a no-op
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(a)+"/default", nil), 200)
	if versionOf(a) != vA+1 {
		t.Fatal("making the default the default again must not change it")
	}

	// a disabled company cannot become the default; the default cannot be disabled
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(b)+"/disable", nil), 200)
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(b)+"/default", nil), 409, "COMPANY_INACTIVE_NOT_DEFAULT")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(a)+"/disable", nil), 409, "COMPANY_DEFAULT_NOT_DISABLE")
	if got := defaults(); len(got) != 1 || got[0] != a || env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_default AND NOT is_active`) != 0 {
		t.Fatalf("refused changes must change nothing: %v", got)
	}
	// disabling twice, enabling: fine
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(b)+"/disable", nil), 200)
	r = env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(b)+"/enable", nil)
	want(t, r, 200)
	if r.Map(t)["is_active"] != true {
		t.Fatalf("enable: %s", r)
	}

	// the default cannot be deleted (a company that is not the synced one, so only this rule can refuse it)
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(a), nil), 409, "COMPANY_IS_DEFAULT")
	want(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(b), nil), 204)
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(b)+"/default", nil), 404, "COMPANY_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/companies/999999/disable", nil), 404, "COMPANY_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/companies/x/enable", nil), 400, "REQUEST_PARAM_INVALID")
}

// With no default company the first one created becomes it (and an existing default stays).
func TestCompanyFirstCreatedBecomesDefault(t *testing.T) {
	env := testutil.New(t)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Not first", nil)).Map(t))
	if getCompany(t, env, id)["is_default"] != false {
		t.Fatal("a company created while a default exists must not take over")
	}
	env.Exec(t, `UPDATE companies SET is_default = FALSE`)
	first := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("First", nil)).Map(t))
	if getCompany(t, env, first)["is_default"] != true {
		t.Fatal("the company created while there is no default must become it")
	}
}

// Many requests setting different defaults at once leave exactly one.
func TestCompanyConcurrentDefault(t *testing.T) {
	env := testutil.New(t)
	ids := []int{env.DefaultCompanyID(t)}
	for _, n := range []string{"C1", "C2", "C3", "C4"} {
		ids = append(ids, idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody(n, nil)).Map(t)))
	}
	var wg sync.WaitGroup
	for round := 0; round < 3; round++ {
		for _, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r := env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(id)+"/default", nil); r.Status != 200 {
					t.Errorf("set default %d: %s", id, r)
				}
			}()
		}
	}
	wg.Wait()
	if n := env.QueryInt(t, `SELECT count(*) FROM companies WHERE is_default AND deleted_at IS NULL`); n != 1 {
		t.Fatalf("want exactly one default company, got %d", n)
	}
}

// The optimistic lock: a stale version is refused and changes nothing; no version means no check.
func TestCompanyVersionConflict(t *testing.T) {
	env := testutil.New(t)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Versioned", nil)).Map(t))
	if getCompany(t, env, id)["version"] != float64(1) {
		t.Fatal("a new company is at version 1")
	}
	r := env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Versioned", map[string]any{"version": 1, "hr_phone": "111"}))
	want(t, r, 200)
	if r.Map(t)["version"] != float64(2) {
		t.Fatalf("a write adds one to the version: %s", r)
	}
	// the same (now stale) version again
	r = env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Versioned", map[string]any{"version": 1, "hr_phone": "222"}))
	wantErr(t, r, 409, "COMPANY_VERSION_CONFLICT")
	if getCompany(t, env, id)["hr_phone"] != "111" {
		t.Fatal("a refused edit changed the company")
	}
	// without a version nothing is checked
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Versioned", map[string]any{"hr_phone": "333"})), 200)
	// a company that does not exist is 404, not a conflict
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/999999", companyBody("Nope", map[string]any{"version": 1})), 404, "COMPANY_NOT_FOUND")
	// disabling is a write too
	v := getCompany(t, env, id)["version"].(float64)
	want(t, env.Do(t, testutil.Admin, "POST", "/api/companies/"+itoa(id)+"/disable", nil), 200)
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/companies/"+itoa(id), companyBody("Versioned", map[string]any{"version": v})), 409, "COMPANY_VERSION_CONFLICT")
}

// A company with offers cannot be deleted, whatever their status.
func TestCompanyWithOffersCannotBeDeleted(t *testing.T) {
	env := testutil.New(t)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Issuer", nil)).Map(t))
	cand := env.Candidate(t, "Offered", 0, "t-rec-a")
	env.Exec(t, `INSERT INTO offers (candidate_id, company_id, created_by_user_id) VALUES ($1,$2,'t-rec-a')`, cand, id)
	wantErr(t, env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(id), nil), 409, "COMPANY_HAS_OFFERS")
	if env.QueryInt(t, `SELECT count(*) FROM companies WHERE id = $1 AND deleted_at IS NULL`, id) != 1 {
		t.Fatal("the company was deleted")
	}
}

func TestCompanyOfferEndpointsNeedConfigEdit(t *testing.T) {
	env := testutil.New(t)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Guarded", nil)).Map(t))
	for _, p := range []string{"default", "disable", "enable"} {
		path := "/api/companies/" + itoa(id) + "/" + p
		want(t, env.Do(t, testutil.Anonymous, "POST", path, nil), 401)
		want(t, env.Do(t, testutil.User("t-none"), "POST", path, nil), 403)
	}
	want(t, env.Do(t, testutil.User("t-none"), "GET", "/api/companies", nil), 200) // reads stay open
}

// The list is open to every signed-in user (the employee screens need the names), but what a company says in an
// offer letter (bank, documents, HR phone, clauses) and how many offers it has are for those who work with offers
// or edit the configuration.
func TestCompanyListHidesOfferDetailsFromOthers(t *testing.T) {
	env := testutil.New(t)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Private Ltd", map[string]any{
		"display_name": "Private Brand", "hr_phone": "021-0000", "offer_payroll_bank": "Secret Bank", "offer_internship_clause": "clause",
		"offer_valid_days": 7, "offer_documents": "ID"})).Map(t))
	cand := newCandidate(t, env, recA, "Counted", "13800000091", nil)
	draftOffer(t, env, recA, cand, map[string]any{"company_id": id})
	offerKeys := []string{"hr_phone", "offer_payroll_bank", "offer_internship_clause", "offer_valid_days", "offer_documents"}
	for _, tc := range []struct {
		who  testutil.Identity
		full bool
	}{
		{testutil.Admin, true}, {full, true}, {recA, true}, {recView, true}, // config:edit, recruit:offer, recruit:view
		{noPerm, false}, {testutil.User("t-dept"), false}, // nothing, or employee:view only
	} {
		r := env.Do(t, tc.who, "GET", "/api/companies", nil)
		want(t, r, 200)
		var items []map[string]any
		r.Decode(t, &items)
		var c map[string]any
		for _, it := range items {
			if idOf(it) == id {
				c = it
			}
		}
		if c == nil {
			t.Fatalf("%v: the company is not listed", tc.who)
		}
		// the fields the other screens use are there for everybody
		if c["name"] != "Private Ltd" || c["display_name"] != "Private Brand" || c["is_active"] != true || c["is_default"] != false || c["is_wecom_synced"] == nil {
			t.Fatalf("%v: %v", tc.who, c)
		}
		for _, k := range offerKeys {
			empty := c[k] == nil || c[k] == ""
			if tc.full == empty {
				t.Errorf("%v: %s = %v (full view: %v)", tc.who, k, c[k], tc.full)
			}
		}
		if wantCount := map[bool]float64{true: 1, false: 0}[tc.full]; c["offer_count"] != wantCount {
			t.Errorf("%v: offer_count %v, want %v", tc.who, c["offer_count"], wantCount)
		}
		if !tc.full && c["version"] != float64(0) {
			t.Errorf("%v: the edit version is for those who edit: %v", tc.who, c["version"])
		}
	}
}

// A recruiter who may make offers (recruit:view, edit, offer) but cannot edit the configuration cannot change the
// companies in any way.
func TestCompanyWritesNeedConfigEditEvenWithOfferPermissions(t *testing.T) {
	env := testutil.New(t)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Guarded Too", nil)).Map(t))
	base := "/api/companies/" + itoa(id)
	for _, who := range []testutil.Identity{recA, recView} {
		for _, w := range []struct {
			method, path string
			body         any
		}{
			{"POST", "/api/companies", companyBody("Sneaky", nil)}, {"PUT", base, companyBody("Renamed", nil)}, {"DELETE", base, nil},
			{"POST", base + "/default", nil}, {"POST", base + "/disable", nil}, {"POST", base + "/enable", nil},
		} {
			want(t, env.Do(t, who, w.method, w.path, w.body), 403)
		}
	}
	if env.QueryInt(t, `SELECT count(*) FROM companies WHERE name = 'Guarded Too' AND deleted_at IS NULL AND is_active AND NOT is_default`) != 1 ||
		env.QueryInt(t, `SELECT count(*) FROM companies WHERE name IN ('Sneaky', 'Renamed')`) != 0 {
		t.Fatal("a refused request changed a company")
	}
}

// Deleting a company while an offer is being created in its name: one of them wins, never both (an offer of a
// deleted company). The offer takes the company FOR SHARE, the delete takes it FOR UPDATE and then counts offers.
func TestCompanyDeleteRacesOfferCreate(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Racer", phoneA, nil)
	deleted, created := 0, 0
	for round := 0; round < 25; round++ {
		id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Race "+itoa(round), nil)).Map(t))
		start := make(chan struct{})
		var wg sync.WaitGroup
		var delResp, offerResp *testutil.Resp
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			delResp = env.Do(t, testutil.Admin, "DELETE", "/api/companies/"+itoa(id), nil)
		}()
		go func() {
			defer wg.Done()
			<-start
			offerResp = env.Do(t, recA, "POST", offersPath(cand), map[string]any{"company_id": id})
		}()
		close(start)
		wg.Wait()

		offers := env.QueryInt(t, `SELECT count(*) FROM offers WHERE company_id = $1`, id)
		gone := env.QueryInt(t, `SELECT count(*) FROM companies WHERE id = $1 AND deleted_at IS NOT NULL`, id)
		switch {
		case delResp.Status == 204 && offerResp.Status == 409 && offers == 0 && gone == 1:
			deleted++
		case delResp.Status == 409 && offerResp.Status == 201 && offers == 1 && gone == 0:
			created++
			wantErr(t, delResp, 409, "COMPANY_HAS_OFFERS")
		default:
			t.Fatalf("round %d: delete %d, create %d, %d offers, deleted=%d: %s / %s", round, delResp.Status, offerResp.Status, offers, gone, delResp.Body, offerResp.Body)
		}
	}
	t.Logf("delete won %d rounds, create won %d", deleted, created)
}

// The same race, made certain: a delete that holds the company's row lock and has not committed yet. Creating an
// offer in that company must wait for it (not read the company as still there and write an offer of a company
// that is deleted a moment later), and then find the company gone.
func TestOfferCreateWaitsForACompanyDeleteInProgress(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Waiter", phoneA, nil)
	id := idOf(env.Do(t, testutil.Admin, "POST", "/api/companies", companyBody("Going Away", nil)).Map(t))

	tx, err := env.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), `SELECT id FROM companies WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan *testutil.Resp, 1)
	go func() { done <- env.Do(t, recA, "POST", offersPath(cand), map[string]any{"company_id": id}) }()

	deadline := time.Now().Add(10 * time.Second)
	for env.QueryInt(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		select {
		case r := <-done:
			t.Fatalf("the offer was answered while the company was locked by a delete: %s", r)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the offer request never waited for the company lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := tx.Exec(t.Context(), `UPDATE companies SET deleted_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantErr(t, <-done, 409, "RECRUIT_OFFER_COMPANY_INACTIVE")
	if env.QueryInt(t, `SELECT count(*) FROM offers WHERE company_id = $1`, id) != 0 {
		t.Fatal("an offer was written for a deleted company")
	}
}
