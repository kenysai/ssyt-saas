//go:build integration

package apitest

import (
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// ---------------------------------------------------------------- create

func TestOfferCreateStartsEmpty(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Starts Empty", "13800000001", nil)
	r := env.Do(t, recA, "POST", offersPath(cand), map[string]any{"company_id": env.DefaultCompanyID(t)})
	want(t, r, 201)
	o := r.Map(t)
	if o["status"] != "草稿" || o["candidate_id"] != float64(cand) || o["company_name"] != "我司" || o["created_by_user_id"] != "t-rec-a" {
		t.Fatalf("a new offer: %v", o)
	}
	// the numbers have their defaults; no company's wording is written anywhere
	if o["contract_years"] != float64(3) || o["probation_months"] != float64(3) || o["probation_salary_rate"] != float64(80) {
		t.Fatalf("number defaults: %v", o)
	}
	for _, f := range []string{"position", "base", "onboard_time", "work_hours", "salary_text", "salary_structure",
		"social_insurance_note", "benefits", "work_location"} {
		if o[f] != "" {
			t.Errorf("%s must start empty, got %q", f, o[f])
		}
	}
	for _, f := range []string{"salary_value", "onboard_date", "notes", "workplace_id", "company_snapshot", "signature_data", "link_expires_at"} {
		if o[f] != nil {
			t.Errorf("%s must start null, got %v", f, o[f])
		}
	}
	if o["has_signature"] != false || o["link_locked"] != false {
		t.Errorf("flags: %v", o)
	}
	// and nothing in the stored row carries one company's text either
	row := offerStr(t, env, idOf(o), "to_jsonb(offers)")
	for _, hardCoded := range []string{"无锡", "软件园", "江苏银行", "社保", "9:00-9:30", "基本工资", "带薪年假"} {
		if strings.Contains(row, hardCoded) {
			t.Errorf("the stored offer contains %q: %s", hardCoded, row)
		}
	}
}

func TestOfferCreateWithAllFields(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "All Fields", "13800000002", nil)
	wp := env.Workplace(t, env.DefaultCompanyID(t), "Main office")
	r := env.Do(t, recA, "POST", offersPath(cand), map[string]any{
		"company_id": env.DefaultCompanyID(t), "workplace_id": wp, "position": "  Backend Engineer ", "base": "Wuxi", "contract_years": 5,
		"onboard_time": "10:00", "work_hours": "9-6", "salary_text": "20k", "salary_value": 20000, "salary_structure": "40/40/20",
		"probation_months": 6, "probation_salary_rate": 90, "social_insurance_note": "si", "benefits": "b", "onboard_date": "2026-12-01",
		"work_location": "somewhere", "notes": "  internal  "})
	want(t, r, 201)
	o := r.Map(t)
	for k, v := range map[string]any{
		"workplace_id": float64(wp), "workplace_name": "Main office", "position": "Backend Engineer", "base": "Wuxi", "contract_years": float64(5),
		"onboard_time": "10:00", "work_hours": "9-6", "salary_text": "20k", "salary_value": float64(20000), "salary_structure": "40/40/20",
		"probation_months": float64(6), "probation_salary_rate": float64(90), "social_insurance_note": "si", "benefits": "b",
		"onboard_date": "2026-12-01", "work_location": "somewhere", "notes": "internal",
	} {
		if o[k] != v {
			t.Errorf("%s: got %v want %v", k, o[k], v)
		}
	}
}

func TestOfferCreateRefusals(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Refusals", "13800000003", nil)
	def := env.DefaultCompanyID(t)
	long := func(n int) string { return strings.Repeat("字", n) }

	off := env.Company(t, "Disabled Co", "DC", 3, 1)
	env.Exec(t, `UPDATE companies SET is_active = FALSE WHERE id = $1`, off)
	gone := env.Company(t, "Deleted Co", "GC", 3, 1)
	env.Exec(t, `UPDATE companies SET deleted_at = now() WHERE id = $1`, gone)
	other := env.Company(t, "Other Co", "OC", 3, 1)
	wpOther := env.Workplace(t, other, "Other place")
	wpOff := env.Workplace(t, def, "Closed place")
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, wpOff)
	wpGone := env.Workplace(t, def, "Deleted place")
	env.Exec(t, `UPDATE workplaces SET deleted_at = now() WHERE id = $1`, wpGone)

	with := func(k string, v any) map[string]any { return map[string]any{"company_id": def, k: v} }
	cases := []struct {
		name   string
		body   any
		status int
		code   string
		field  string
	}{
		{"no company", map[string]any{}, 400, "RECRUIT_OFFER_COMPANY_REQUIRED", ""},
		{"null company", map[string]any{"company_id": nil}, 400, "RECRUIT_OFFER_COMPANY_REQUIRED", ""},
		{"zero company", map[string]any{"company_id": 0}, 400, "RECRUIT_OFFER_COMPANY_REQUIRED", ""},
		{"disabled company", map[string]any{"company_id": off}, 409, "RECRUIT_OFFER_COMPANY_INACTIVE", ""},
		{"deleted company", map[string]any{"company_id": gone}, 409, "RECRUIT_OFFER_COMPANY_INACTIVE", ""},
		{"unknown company", map[string]any{"company_id": 999999}, 409, "RECRUIT_OFFER_COMPANY_INACTIVE", ""},
		{"disabled workplace", with("workplace_id", wpOff), 400, "RECRUIT_OFFER_WORKPLACE_INVALID", ""},
		{"deleted workplace", with("workplace_id", wpGone), 400, "RECRUIT_OFFER_WORKPLACE_INVALID", ""},
		{"unknown workplace", with("workplace_id", 999999), 400, "RECRUIT_OFFER_WORKPLACE_INVALID", ""},
		{"contract years 0", with("contract_years", 0), 400, "RECRUIT_FIELD_INVALID", "contract_years"},
		{"contract years 11", with("contract_years", 11), 400, "RECRUIT_FIELD_INVALID", "contract_years"},
		{"probation 13", with("probation_months", 13), 400, "RECRUIT_FIELD_INVALID", "probation_months"},
		{"probation -1", with("probation_months", -1), 400, "RECRUIT_FIELD_INVALID", "probation_months"},
		{"rate 0", with("probation_salary_rate", 0), 400, "RECRUIT_FIELD_INVALID", "probation_salary_rate"},
		{"rate 101", with("probation_salary_rate", 101), 400, "RECRUIT_FIELD_INVALID", "probation_salary_rate"},
		{"salary -1", with("salary_value", -1), 400, "RECRUIT_FIELD_INVALID", "salary_value"},
		{"salary 1000001", with("salary_value", 1000001), 400, "RECRUIT_FIELD_INVALID", "salary_value"},
		{"date nonsense", with("onboard_date", "tomorrow"), 400, "RECRUIT_FIELD_INVALID", "onboard_date"},
		{"date 30 February", with("onboard_date", "2026-02-30"), 400, "RECRUIT_FIELD_INVALID", "onboard_date"},
		{"position too long", with("position", long(129)), 400, "RECRUIT_FIELD_TOO_LONG", "position"},
		{"work hours too long", with("work_hours", long(257)), 400, "RECRUIT_FIELD_TOO_LONG", "work_hours"},
		{"location too long", with("work_location", long(513)), 400, "RECRUIT_FIELD_TOO_LONG", "work_location"},
		{"structure too long", with("salary_structure", long(501)), 400, "RECRUIT_FIELD_TOO_LONG", "salary_structure"},
		{"insurance too long", with("social_insurance_note", long(1001)), 400, "RECRUIT_FIELD_TOO_LONG", "social_insurance_note"},
		{"benefits too long", with("benefits", long(1001)), 400, "RECRUIT_FIELD_TOO_LONG", "benefits"},
		{"notes too long", with("notes", long(4001)), 400, "RECRUIT_FIELD_TOO_LONG", "notes"},
		{"a number as text", with("contract_years", "three"), 400, "REQUEST_FIELD_INVALID", "contract_years"},
		{"not JSON", "{nope", 400, "REQUEST_BODY_INVALID", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := env.Do(t, recA, "POST", offersPath(cand), c.body)
			wantErr(t, r, c.status, c.code)
			if c.field != "" && errDetails(t, r)["field"] != c.field {
				t.Fatalf("details: %v", errDetails(t, r))
			}
			if n := offerCount(t, env, cand); n != 0 {
				t.Fatalf("a refused request stored %d offers", n)
			}
		})
	}

	// 000213: 任意在职职场均可用于 Offer，不再要求与 Offer 的公司一致
	if r := env.Do(t, recA, "POST", offersPath(cand), with("workplace_id", wpOther)); r.Status != 201 {
		t.Fatalf("an offer could not use another company's workplace: %s", r)
	}

	// the exact limits are accepted
	want(t, env.Do(t, recA, "POST", offersPath(cand), map[string]any{
		"company_id": def, "position": long(128), "base": long(64), "onboard_time": long(64), "work_hours": long(256),
		"salary_text": long(128), "salary_structure": long(500), "social_insurance_note": long(1000), "benefits": long(1000),
		"work_location": long(512), "notes": long(4000), "contract_years": 10, "probation_months": 12, "probation_salary_rate": 100,
		"salary_value": 1000000}), 201)
}

func TestOfferCreateStateOfCandidate(t *testing.T) {
	env := testutil.New(t)
	def := env.DefaultCompanyID(t)
	// in the talent pool: no offers until it is activated on a vacancy
	pooled := newCandidate(t, env, recA, "Pooled", "13800000004", nil)
	want(t, env.Do(t, recA, "POST", cpath(pooled, "/to-pool"), map[string]any{"reason": "later"}), 200)
	wantErr(t, env.Do(t, recA, "POST", offersPath(pooled), map[string]any{"company_id": def}), 400, "RECRUIT_OFFER_POOL")
	// in the recycle bin or unknown: not found, for every offer endpoint
	trashed := newCandidate(t, env, recA, "Trashed", "13800000005", nil)
	oid := sentOffer(t, env, recA, trashed)
	want(t, env.Do(t, recA, "DELETE", cpath(trashed, ""), nil), 204)
	for _, c := range []struct{ method, path string }{
		{"GET", offersPath(trashed)}, {"POST", offersPath(trashed)}, {"PUT", opath(trashed, oid, "")}, {"DELETE", opath(trashed, oid, "")},
		{"POST", opath(trashed, oid, "/send")}, {"POST", opath(trashed, oid, "/generate-link")}, {"POST", opath(trashed, oid, "/accept")},
		{"POST", opath(trashed, oid, "/reject")}, {"POST", opath(trashed, oid, "/withdraw")},
		{"GET", offersPath(999999)}, {"POST", opath(999999, 1, "/send")},
	} {
		wantErr(t, env.Do(t, recA, c.method, c.path, map[string]any{"company_id": def}), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	}
	if st := offerStr(t, env, oid, "status"); st != "已发出" {
		t.Fatalf("a refused request changed the offer: %s", st)
	}
}

// ---------------------------------------------------------------- access

func TestOfferPermissionsAndScope(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Guarded", "13800000006", nil)
	oid := draftOffer(t, env, recA, cand, nil)
	body := map[string]any{"company_id": env.DefaultCompanyID(t)}

	writes := []struct{ method, path string }{
		{"POST", offersPath(cand)}, {"PUT", opath(cand, oid, "")}, {"DELETE", opath(cand, oid, "")}, {"POST", opath(cand, oid, "/send")},
		{"POST", opath(cand, oid, "/generate-link")}, {"POST", opath(cand, oid, "/accept")}, {"POST", opath(cand, oid, "/reject")},
		{"POST", opath(cand, oid, "/withdraw")},
	}
	for _, w := range writes {
		want(t, env.Do(t, testutil.Anonymous, w.method, w.path, body), 401)
		want(t, env.Do(t, noPerm, w.method, w.path, body), 403)
		want(t, env.Do(t, recView, w.method, w.path, body), 403) // view only
		want(t, env.Do(t, recDept, w.method, w.path, body), 403) // view + edit, but no recruit:offer
		// a recruiter with the permission but another's candidate (scope own): not found, never "forbidden"
		wantErr(t, env.Do(t, recB, w.method, w.path, body), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	}
	want(t, env.Do(t, testutil.Anonymous, "GET", offersPath(cand), nil), 401)
	want(t, env.Do(t, noPerm, "GET", offersPath(cand), nil), 403)
	wantErr(t, env.Do(t, recB, "GET", offersPath(cand), nil), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	want(t, env.Do(t, recView, "GET", offersPath(cand), nil), 200) // view permission and scope all
	want(t, env.Do(t, recA, "GET", offersPath(cand), nil), 200)
	want(t, env.Do(t, testutil.Admin, "GET", offersPath(cand), nil), 200)

	// nothing changed by all the refused attempts
	if st := offerStr(t, env, oid, "status"); st != "草稿" || offerCount(t, env, cand) != 1 {
		t.Fatalf("refused requests changed something: %s, %d offers", st, offerCount(t, env, cand))
	}
	// the department scope sees what its departments entered
	dept := env.Department(t, "Recruiting", 0)
	emp := env.Employee(t, "Boss", dept)
	boss := env.CreateUser(t, "t-boss", emp, "t_rec_dept")
	env.Exec(t, `UPDATE users SET employee_id = $2 WHERE id = $1`, "t-rec-a", env.Employee(t, "Member", dept))
	want(t, env.Do(t, boss, "GET", offersPath(cand), nil), 200)
}

func TestOfferIdsAreChecked(t *testing.T) {
	env := testutil.New(t)
	a := newCandidate(t, env, recA, "Owner A", "13800000007", nil)
	b := newCandidate(t, env, recA, "Owner B", "13800000008", nil)
	oid := draftOffer(t, env, recA, a, nil)
	// an offer of another candidate is not found through this one
	wantErr(t, env.Do(t, recA, "PUT", opath(b, oid, ""), map[string]any{"position": "x"}), 404, "RECRUIT_OFFER_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "POST", opath(b, oid, "/send"), nil), 404, "RECRUIT_OFFER_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "DELETE", opath(b, oid, ""), nil), 404, "RECRUIT_OFFER_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "DELETE", opath(a, 999999, ""), nil), 404, "RECRUIT_OFFER_NOT_FOUND")
	wantErr(t, env.Do(t, recA, "PUT", offersPath(a)+"/abc", map[string]any{}), 400, "REQUEST_PARAM_INVALID")
	if got := errDetails(t, env.Do(t, recA, "PUT", offersPath(a)+"/abc", map[string]any{})); got["param"] != "oid" {
		t.Fatalf("details: %v", got)
	}
	if offerStr(t, env, oid, "status") != "草稿" {
		t.Fatal("the offer changed")
	}
}

// ---------------------------------------------------------------- list, update, delete

func TestOfferListIsNewestFirstAndOwnOnly(t *testing.T) {
	env := testutil.New(t)
	a := newCandidate(t, env, recA, "List A", "13800000009", nil)
	b := newCandidate(t, env, recA, "List B", "13800000010", nil)
	first := draftOffer(t, env, recA, a, map[string]any{"position": "first"})
	second := draftOffer(t, env, recA, a, map[string]any{"position": "second"})
	draftOffer(t, env, recA, b, map[string]any{"position": "other candidate"})
	var items []map[string]any
	env.Do(t, recA, "GET", offersPath(a), nil).Decode(t, &items)
	if len(items) != 2 || idOf(items[0]) != second || idOf(items[1]) != first {
		t.Fatalf("want [%d %d], got %v", second, first, items)
	}
	// a candidate without offers: an empty list, not null
	empty := newCandidate(t, env, recA, "No offers", "13800000011", nil)
	r := env.Do(t, recA, "GET", offersPath(empty), nil)
	want(t, r, 200)
	if !strings.Contains(string(r.Body), `"data":[]`) {
		t.Fatalf("want an empty array: %s", r.Body)
	}
}

func TestOfferUpdateIsPartial(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Partial", "13800000012", nil)
	oid := draftOffer(t, env, recA, cand, map[string]any{"base": "Wuxi", "notes": "memo", "onboard_date": "2026-11-01", "work_hours": "9-6"})

	r := env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"position": " Lead ", "salary_text": "30k"})
	want(t, r, 200)
	o := r.Map(t)
	if o["position"] != "Lead" || o["salary_text"] != "30k" || o["base"] != "Wuxi" || o["notes"] != "memo" ||
		o["onboard_date"] != "2026-11-01" || o["work_hours"] != "9-6" || o["salary_value"] != float64(20000) {
		t.Fatalf("fields that were not sent must stay: %v", o)
	}
	// null clears amounts, dates and notes, text becomes "", numbers with a default go back to it
	r = env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"salary_value": nil, "onboard_date": nil, "notes": nil, "base": nil,
		"contract_years": 7, "probation_months": nil})
	want(t, r, 200)
	o = r.Map(t)
	if o["salary_value"] != nil || o["onboard_date"] != nil || o["notes"] != nil || o["base"] != "" || o["contract_years"] != float64(7) ||
		o["probation_months"] != float64(3) {
		t.Fatalf("null clears: %v", o)
	}
	// a refused value changes nothing
	wantErr(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"position": "kept?", "contract_years": 99}), 400, "RECRUIT_FIELD_INVALID")
	if offerStr(t, env, oid, "position") != "Lead" {
		t.Fatal("a refused update changed the offer")
	}
}

func TestOfferUpdateCompanyAndWorkplace(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Moves", "13800000013", nil)
	def := env.DefaultCompanyID(t)
	other := env.Company(t, "Second Co", "SC", 3, 1)
	env.Exec(t, `UPDATE companies SET display_name = 'Second Brand' WHERE id = $1`, other)
	wpDef := env.Workplace(t, def, "Default place")
	wpOther := env.Workplace(t, other, "Second place")
	off := env.Company(t, "Off Co", "OF", 3, 1)
	env.Exec(t, `UPDATE companies SET is_active = FALSE WHERE id = $1`, off)

	oid := draftOffer(t, env, recA, cand, map[string]any{"workplace_id": wpDef})
	// 000213: 职场与公司已解耦 —— 改公司时保留原职场是允许的
	r := env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"company_id": other})
	want(t, r, 200)
	if o := r.Map(t); o["company_id"] != float64(other) || o["workplace_name"] != "Default place" {
		t.Fatalf("a company change dropped the workplace: %v", o)
	}
	// 任意在职职场均可选，不再限定必须属于 Offer 的公司
	r = env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"workplace_id": wpOther})
	want(t, r, 200)
	if o := r.Map(t); o["workplace_name"] != "Second place" {
		t.Fatalf("workplace not applied: %v", o)
	}
	// a disabled company
	wantErr(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"company_id": off, "workplace_id": nil}), 409, "RECRUIT_OFFER_COMPANY_INACTIVE_EDIT")
	wantErr(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"company_id": nil}), 400, "RECRUIT_OFFER_COMPANY_REQUIRED")
	if offerStr(t, env, oid, "company_id") != itoa(other) || offerStr(t, env, oid, "workplace_id") != itoa(wpOther) {
		t.Fatal("a refused update changed the offer")
	}
	// moving both at once works, and the offer's company name follows
	r = env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"company_id": def, "workplace_id": wpDef})
	want(t, r, 200)
	if o := r.Map(t); o["company_id"] != float64(def) || o["workplace_name"] != "Default place" {
		t.Fatalf("moved: %v", o)
	}
	// clearing the workplace
	r = env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"workplace_id": nil})
	want(t, r, 200)
	if r.Map(t)["workplace_id"] != nil {
		t.Fatalf("workplace not cleared: %s", r)
	}
	// editing other fields of a draft whose workplace was closed meanwhile still works
	r = env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"workplace_id": wpOther})
	want(t, r, 200)
	env.Exec(t, `UPDATE workplaces SET is_active = FALSE WHERE id = $1`, wpOther)
	want(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"notes": "still editable"}), 200)
}

func TestOfferOnlyDraftsAreEditedOrDeleted(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Drafts Only", "13800000014", nil)
	for _, status := range []string{"已发出", "已接受", "已拒绝", "已撤回", "已过期"} {
		oid := offerRow(t, env, cand, status)
		wantErr(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"position": "x"}), 400, "RECRUIT_OFFER_NOT_DRAFT_EDIT")
		wantErr(t, env.Do(t, recA, "DELETE", opath(cand, oid, ""), nil), 400, "RECRUIT_OFFER_NOT_DRAFT_DELETE")
		if offerStr(t, env, oid, "position") != "" || offerStr(t, env, oid, "status") != status {
			t.Fatalf("%s: a refused request changed the offer", status)
		}
	}
	oid := draftOffer(t, env, recA, cand, nil)
	want(t, env.Do(t, recA, "DELETE", opath(cand, oid, ""), nil), 204)
	if n := env.QueryInt(t, `SELECT count(*) FROM offers WHERE id = $1`, oid); n != 0 {
		t.Fatal("the draft is still there")
	}
	wantErr(t, env.Do(t, recA, "DELETE", opath(cand, oid, ""), nil), 404, "RECRUIT_OFFER_NOT_FOUND")
}

// ---------------------------------------------------------------- send

func TestOfferSendFreezesTheCompany(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Frozen", "13800000015", nil)
	co := env.Company(t, "Legal Ltd", "LL", 3, 1)
	env.Exec(t, `UPDATE companies SET display_name = 'Brand', hr_phone = '021-111', offer_payroll_bank = 'Bank A',
		offer_internship_clause = 'clause A', offer_valid_days = 3, offer_documents = 'ID card' WHERE id = $1`, co)
	oid := draftOffer(t, env, recA, cand, map[string]any{"company_id": co, "position": "Dev", "salary_text": "15k"})
	if offerStr(t, env, oid, "company_snapshot") != "" {
		t.Fatal("a draft has no snapshot")
	}

	r := env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil)
	want(t, r, 200)
	o := r.Map(t)
	snap, _ := o["company_snapshot"].(map[string]any)
	if o["status"] != "已发出" || o["company_name"] != "Brand" || snap["display_name"] != "Brand" || snap["legal_name"] != "Legal Ltd" ||
		snap["hr_phone"] != "021-111" || snap["company_id"] != float64(co) || snap["payroll_bank"] != "Bank A" ||
		snap["internship_clause"] != "clause A" || snap["valid_days"] != float64(3) || snap["documents"] != "ID card" {
		t.Fatalf("sent offer: %v", o)
	}
	evs := events(t, env, cand)
	last := evs[len(evs)-1]
	if last[0] != "Offer已发出" || last[1] != "Offer 已发出｜岗位：Dev，月薪：15k" || last[4] != "t-rec-a" {
		t.Fatalf("event: %v", last)
	}

	// editing the company afterwards does not change the offer that was sent
	env.Exec(t, `UPDATE companies SET name = 'Renamed', display_name = 'New Brand', hr_phone = '999', offer_payroll_bank = 'Bank B',
		offer_valid_days = 9 WHERE id = $1`, co)
	var items []map[string]any
	env.Do(t, recA, "GET", offersPath(cand), nil).Decode(t, &items)
	snap, _ = items[0]["company_snapshot"].(map[string]any)
	if snap["display_name"] != "Brand" || snap["hr_phone"] != "021-111" || snap["payroll_bank"] != "Bank A" || snap["valid_days"] != float64(3) ||
		items[0]["company_name"] != "Brand" {
		t.Fatalf("the snapshot moved with the company: %v", items[0])
	}
}

func TestOfferSendRefusals(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Send Refused", "13800000016", nil)
	oid := draftOffer(t, env, recA, cand, nil)
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 200)
	before := len(events(t, env, cand))
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 409, "RECRUIT_OFFER_SEND_CONFLICT")
	if len(events(t, env, cand)) != before {
		t.Fatal("a refused send wrote an event")
	}

	// the company was disabled or deleted between creating and sending: the draft stays a draft
	for name, down := range map[string]string{
		"disabled": `UPDATE companies SET is_active = FALSE WHERE id = $1`,
		"deleted":  `UPDATE companies SET deleted_at = now() WHERE id = $1`,
	} {
		co := env.Company(t, "Down "+name, "D"+name[:1], 3, 1)
		o2 := draftOffer(t, env, recA, cand, map[string]any{"company_id": co})
		env.Exec(t, down, co)
		n := len(events(t, env, cand))
		wantErr(t, env.Do(t, recA, "POST", opath(cand, o2, "/send"), nil), 409, "RECRUIT_OFFER_COMPANY_INACTIVE_SEND")
		if offerStr(t, env, o2, "status") != "草稿" || offerStr(t, env, o2, "company_snapshot") != "" || len(events(t, env, cand)) != n {
			t.Fatalf("%s: a refused send changed something", name)
		}
	}
}

// Two requests sending the same draft at once: exactly one wins, one event is written.
func TestOfferConcurrentSend(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Race", "13800000017", nil)
	oid := draftOffer(t, env, recA, cand, nil)
	const n = 6
	statuses := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil).Status
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, s := range statuses {
		switch s {
		case 200:
			ok++
		case 409:
			conflict++
		}
	}
	if ok != 1 || conflict != n-1 {
		t.Fatalf("want one 200 and %d 409, got %v", n-1, statuses)
	}
	sent := 0
	for _, e := range events(t, env, cand) {
		if e[0] == "Offer已发出" {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("want one Offer已发出 event, got %d", sent)
	}
}

// ---------------------------------------------------------------- accept, reject, withdraw

func TestOfferAcceptedByHR(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Accepted", "13800000018", nil)
	env.Exec(t, `UPDATE candidates SET current_status = '待录用' WHERE id = $1`, cand)
	oid := sentOffer(t, env, recA, cand)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, draftOffer(t, env, recA, cand, nil), "/accept"), nil), 400, "RECRUIT_OFFER_ACCEPT_NOT_SENT")

	r := env.Do(t, recA, "POST", opath(cand, oid, "/accept"), nil)
	want(t, r, 200)
	o := r.Map(t)
	if o["status"] != "已接受" || o["candidate_decided_at"] != nil || o["has_signature"] != false {
		t.Fatalf("offer: %v", o)
	}
	if got := cstr(t, env, cand, "current_status"); got != "待入职" {
		t.Fatalf("candidate status: %s", got)
	}
	// one Offer已接受 event with the move in it, and no separate 状态变更
	evs := events(t, env, cand)
	last := evs[len(evs)-1]
	if last != [5]string{"Offer已接受", "候选人接受 Offer，等待入职", "待录用", "待入职", "t-rec-a"} {
		t.Fatalf("event: %v", last)
	}
	for _, e := range evs {
		if e[0] == "状态变更" {
			t.Fatalf("an extra 状态变更 event: %v", evs)
		}
	}
	// final: nothing moves it again
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/accept"), nil), 400, "RECRUIT_OFFER_ACCEPT_NOT_SENT")
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/reject"), map[string]any{}), 400, "RECRUIT_OFFER_REJECT_NOT_SENT")
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 400, "RECRUIT_OFFER_WITHDRAW_NOT_ALLOWED")
}

func TestOfferRejectedByHR(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Rejected", "13800000019", nil)
	env.Exec(t, `UPDATE candidates SET current_status = '待录用' WHERE id = $1`, cand)

	// recorded only: the candidate stays where they are
	oid := sentOffer(t, env, recA, cand)
	r := env.Do(t, recA, "POST", opath(cand, oid, "/reject"), map[string]any{"reason": " 薪资差距 ", "note": "n1"})
	want(t, r, 200)
	o := r.Map(t)
	if o["status"] != "已拒绝" || o["rejection_reason"] != "薪资差距" || o["rejection_note"] != "n1" || o["candidate_decided_at"] != nil {
		t.Fatalf("offer: %v", o)
	}
	if cstr(t, env, cand, "current_status") != "待录用" {
		t.Fatal("the candidate must stay when not moved to 淘汰")
	}
	evs := events(t, env, cand)
	if last := evs[len(evs)-1]; last != [5]string{"Offer已拒绝", "候选人拒绝 Offer，原因：薪资差距", "", "", "t-rec-a"} {
		t.Fatalf("event: %v", last)
	}
	for _, e := range evs {
		if e[0] == "状态变更" {
			t.Fatalf("no status change was asked for: %v", evs)
		}
	}
	// without a reason the event has none either
	o2 := sentOffer(t, env, recA, cand)
	want(t, env.Do(t, recA, "POST", opath(cand, o2, "/reject"), map[string]any{}), 200)
	if evs = events(t, env, cand); evs[len(evs)-1][1] != "候选人拒绝 Offer" {
		t.Fatalf("event: %v", evs[len(evs)-1])
	}

	// moved to 淘汰: the reason is required, and the person is the HR who did it
	o3 := sentOffer(t, env, recA, cand)
	n := len(events(t, env, cand))
	wantErr(t, env.Do(t, recA, "POST", opath(cand, o3, "/reject"), map[string]any{"move_to_rejected": true, "reason": "  "}), 400, "RECRUIT_OFFER_REJECT_REASON_REQUIRED")
	if offerStr(t, env, o3, "status") != "已发出" || len(events(t, env, cand)) != n || cstr(t, env, cand, "current_status") != "待录用" {
		t.Fatal("a refused rejection wrote something")
	}
	r = env.Do(t, recA, "POST", opath(cand, o3, "/reject"), map[string]any{"move_to_rejected": true, "reason": "竞争对手", "note": "拿到更高 offer"})
	want(t, r, 200)
	if cstr(t, env, cand, "current_status") != "淘汰" || cstr(t, env, cand, "rejection_reason") != "竞争对手" ||
		cstr(t, env, cand, "rejection_note") != "拿到更高 offer" || cstr(t, env, cand, "rejected_by_user_id") != "t-rec-a" {
		t.Fatal("the candidate was not rejected with the HR's reason")
	}
	evs = events(t, env, cand)
	tail := evs[len(evs)-2:]
	if tail[0] != [5]string{"Offer已拒绝", "候选人拒绝 Offer，原因：竞争对手", "", "", "t-rec-a"} ||
		tail[1] != [5]string{"状态变更", "Offer 被拒绝，候选人移入淘汰", "待录用", "淘汰", "t-rec-a"} {
		t.Fatalf("events: %v", tail)
	}

	// a candidate who is 淘汰 already: the reason is refreshed, no second 状态变更
	o4 := sentOffer(t, env, recA, cand)
	n = len(events(t, env, cand))
	want(t, env.Do(t, recA, "POST", opath(cand, o4, "/reject"), map[string]any{"move_to_rejected": true, "reason": "个人原因"}), 200)
	if cstr(t, env, cand, "rejection_reason") != "个人原因" {
		t.Fatal("the rejection reason was not refreshed")
	}
	if got := len(events(t, env, cand)); got != n+1 { // only the Offer已拒绝 event
		t.Fatalf("want one new event, got %d", got-n)
	}

	// limits
	o5 := sentOffer(t, env, recA, cand)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, o5, "/reject"), map[string]any{"reason": strings.Repeat("字", 65)}), 400, "RECRUIT_REJECT_REASON_TOO_LONG")
	wantErr(t, env.Do(t, recA, "POST", opath(cand, o5, "/reject"), map[string]any{"note": strings.Repeat("字", 501)}), 400, "RECRUIT_REJECT_NOTE_TOO_LONG")
	wantErr(t, env.Do(t, recA, "POST", opath(cand, draftOffer(t, env, recA, cand, nil), "/reject"), map[string]any{}), 400, "RECRUIT_OFFER_REJECT_NOT_SENT")
}

func TestOfferWithdraw(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Withdrawn", "13800000020", nil)
	for _, sent := range []bool{false, true} {
		oid := draftOffer(t, env, recA, cand, nil)
		if sent {
			want(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 200)
		}
		r := env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil)
		want(t, r, 200)
		if r.Map(t)["status"] != "已撤回" {
			t.Fatalf("sent=%v: %s", sent, r)
		}
		evs := events(t, env, cand)
		if last := evs[len(evs)-1]; last != [5]string{"Offer已撤回", "Offer 已撤回", "", "", "t-rec-a"} {
			t.Fatalf("event: %v", last)
		}
		wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 400, "RECRUIT_OFFER_WITHDRAW_NOT_ALLOWED")
	}
	if cstr(t, env, cand, "current_status") != "待审" {
		t.Fatal("withdrawing an offer does not move the candidate")
	}
	for _, status := range []string{"已接受", "已拒绝", "已过期"} {
		oid := offerRow(t, env, cand, status)
		wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 400, "RECRUIT_OFFER_WITHDRAW_NOT_ALLOWED")
	}
}

// ---------------------------------------------------------------- link generation

func TestOfferGenerateLink(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Linked", "13912345678", nil)
	draft := draftOffer(t, env, recA, cand, nil)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, draft, "/generate-link"), nil), 400, "RECRUIT_OFFER_LINK_NOT_SENT")
	oid := sentOffer(t, env, recA, cand)

	r := env.Do(t, recA, "POST", opath(cand, oid, "/generate-link"), nil)
	want(t, r, 200)
	link := r.Map(t)["link"].(string)
	if !strings.HasPrefix(link, "/public/offer/") || len(strings.TrimPrefix(link, "/public/offer/")) != 43 {
		t.Fatalf("link: %q", link)
	}
	token := strings.TrimPrefix(link, "/public/offer/")
	// only the SHA-256 is stored: the token is nowhere in the row, and the hash column is what sha256(token) says
	row := offerStr(t, env, oid, "to_jsonb(offers)")
	if strings.Contains(row, token) {
		t.Fatalf("the plaintext token is stored: %s", row)
	}
	if env.QueryInt(t, `SELECT count(*) FROM offers WHERE id = $1 AND offer_token_hash = sha256($2::bytea)`, oid, token) != 1 {
		t.Fatal("the stored hash is not sha256(token)")
	}
	if env.QueryInt(t, `SELECT count(*) FROM offers WHERE id = $1 AND offer_token_expiry BETWEEN now() + interval '6 days 23 hours' AND now() + interval '7 days 1 hour'`, oid) != 1 {
		t.Fatal("the link must last 7 days")
	}
	// the response and the HR list never carry the token or its hash
	var items []map[string]any
	env.Do(t, recA, "GET", offersPath(cand), nil).Decode(t, &items)
	for _, it := range items {
		for k := range it {
			if strings.Contains(k, "token") || strings.Contains(k, "hash") {
				t.Fatalf("the offer shows %s", k)
			}
		}
	}
	for _, it := range items {
		if idOf(it) == oid && it["link_expires_at"] == nil {
			t.Fatal("link_expires_at missing")
		}
	}

	// a new link replaces the old one and starts the guesses over
	env.Exec(t, `UPDATE offers SET phone_verify_attempts = 5 WHERE id = $1`, oid)
	r = env.Do(t, recA, "POST", opath(cand, oid, "/generate-link"), nil)
	want(t, r, 200)
	next := strings.TrimPrefix(r.Map(t)["link"].(string), "/public/offer/")
	if next == token {
		t.Fatal("a new link must have a new token")
	}
	if env.QueryInt(t, `SELECT count(*) FROM offers WHERE offer_token_hash = sha256($1::bytea)`, token) != 0 {
		t.Fatal("the old token still works")
	}
	if offerStr(t, env, oid, "phone_verify_attempts") != "0" {
		t.Fatal("the failed guesses must start over")
	}
}

func TestOfferGenerateLinkNeedsAUsablePhone(t *testing.T) {
	env := testutil.New(t)
	i := 0
	for name, phone := range map[string]string{"placeholder": "未识别", "short": "1234567", "twelve digits": "013912345678", "long": "8613912345678901234"} {
		i++
		cand := newCandidate(t, env, recA, "Phone "+name, "1380009990"+itoa(i), nil)
		oid := sentOffer(t, env, recA, cand)
		env.Exec(t, `UPDATE candidates SET phone = $2 WHERE id = $1`, cand, phone)
		wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/generate-link"), nil), 409, "RECRUIT_OFFER_PHONE_UNUSABLE")
		if offerStr(t, env, oid, "offer_token_hash") != "" {
			t.Fatalf("%s: a link was stored", name)
		}
	}
}
