//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A workplace carries the salary structure and the social insurance note an offer takes over when HR picks it;
// both are empty until somebody writes them, and a PUT that leaves them out keeps them.
func TestWorkplaceOfferDefaults(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)

	w := createWorkplace(t, env, cid, "Plain")
	if w["offer_salary_structure"] != "" || w["offer_social_insurance_note"] != "" {
		t.Fatalf("a new workplace has no offer defaults: %v", w)
	}

	r := env.Do(t, testutil.Admin, "POST", "/api/workplaces", map[string]any{
		"company_id": cid, "name": "Rich", "offer_salary_structure": " base 50% + bonus ", "offer_social_insurance_note": " note "})
	want(t, r, 201)
	w = r.Map(t)
	id := idOf(w)
	if w["offer_salary_structure"] != "base 50% + bonus" || w["offer_social_insurance_note"] != "note" {
		t.Fatalf("offer defaults on create: %v", w)
	}

	// PUT without them keeps them; with them replaces one; an empty string clears
	r = env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), map[string]any{"name": "Rich", "is_active": true})
	want(t, r, 200)
	if got := r.Map(t); got["offer_salary_structure"] != "base 50% + bonus" || got["offer_social_insurance_note"] != "note" {
		t.Fatalf("not sent must stay: %v", got)
	}
	r = env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), map[string]any{"name": "Rich", "is_active": true, "offer_salary_structure": "other"})
	want(t, r, 200)
	if got := r.Map(t); got["offer_salary_structure"] != "other" || got["offer_social_insurance_note"] != "note" {
		t.Fatalf("one replaced: %v", got)
	}
	r = env.Do(t, testutil.Admin, "PUT", "/api/workplaces/"+itoa(id), map[string]any{"name": "Rich", "is_active": true, "offer_social_insurance_note": ""})
	want(t, r, 200)
	if got := r.Map(t); got["offer_social_insurance_note"] != "" || got["offer_salary_structure"] != "other" {
		t.Fatalf("empty clears: %v", got)
	}

	// the list carries them too, for any signed-in user (the offer form reads it)
	for _, it := range listWorkplaces(t, env, testutil.User("t-rec-a"), "?company_id="+itoa(cid)) {
		if idOf(it) == id && it["offer_salary_structure"] != "other" {
			t.Fatalf("list: %v", it)
		}
	}
}

func TestWorkplaceOfferDefaultsTooLong(t *testing.T) {
	env := testutil.New(t)
	cid := env.DefaultCompanyID(t)
	before := env.QueryInt(t, `SELECT count(*) FROM workplaces`)
	for _, c := range []struct {
		field, code string
		max         int
	}{
		{"offer_salary_structure", "WORKPLACE_OFFER_SALARY_STRUCTURE_TOO_LONG", 500},
		{"offer_social_insurance_note", "WORKPLACE_OFFER_SOCIAL_INSURANCE_TOO_LONG", 1000},
	} {
		b := wpBody(cid, "Long "+c.field)
		b[c.field] = strings.Repeat("字", c.max+1)
		r := env.Do(t, testutil.Admin, "POST", "/api/workplaces", b)
		wantErr(t, r, 400, c.code)
		if errDetails(t, r)["max"] != float64(c.max) {
			t.Fatalf("details: %v", errDetails(t, r))
		}
		b[c.field] = strings.Repeat("字", c.max)
		want(t, env.Do(t, testutil.Admin, "POST", "/api/workplaces", b), 201) // the limit itself is fine
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM workplaces`); n != before+2 {
		t.Fatalf("a refused request stored a workplace: %d -> %d", before, n)
	}
}
