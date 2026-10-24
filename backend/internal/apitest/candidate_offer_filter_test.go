//go:build integration

package apitest

import (
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestCandidateListFiltersByTheStatusOfTheirOffer(t *testing.T) {
	env := testutil.New(t)
	company := env.DefaultCompanyID(t)
	sent := env.Candidate(t, "has-a-sent-offer", 0, "")
	draft := env.Candidate(t, "has-a-draft-offer", 0, "")
	env.Candidate(t, "has-no-offer", 0, "")
	both := env.Candidate(t, "has-a-draft-and-a-sent-offer", 0, "")
	for _, c := range []int{sent, both} {
		env.Exec(t, `INSERT INTO offers (candidate_id, status, company_id, company_snapshot, created_by_user_id, offer_token_hash, offer_token_expiry)
			VALUES ($1, '已发出', $2, '{"display_name":"我司"}'::jsonb, 'x', sha256($3::bytea), now() + interval '1 day')`, c, company, fmt.Sprintf("token-%d", c))
	}
	for _, c := range []int{draft, both} {
		env.Exec(t, `INSERT INTO offers (candidate_id, status, company_id, created_by_user_id) VALUES ($1, '草稿', $2, 'x')`, c, company)
	}

	list := func(query string) []string {
		got := names(listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates"+query, nil)))
		sort.Strings(got)
		return got
	}
	if got, w := list("?offer_status=已发出"), []string{"has-a-draft-and-a-sent-offer", "has-a-sent-offer"}; !reflect.DeepEqual(got, w) {
		t.Fatalf("sent offers: %v, want %v", got, w)
	}
	if got, w := list("?offer_status=草稿"), []string{"has-a-draft-and-a-sent-offer", "has-a-draft-offer"}; !reflect.DeepEqual(got, w) {
		t.Fatalf("draft offers: %v, want %v", got, w)
	}
	if got := list(""); len(got) != 4 {
		t.Fatalf("without the filter everybody is listed once: %v", got)
	}
	// the total counts people, not offers: the one with two offers is one person
	if p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?offer_status=草稿", nil)); p.Total != 2 {
		t.Fatalf("total = %d, want 2", p.Total)
	}
	// it combines with the other filters
	if got := list("?offer_status=已发出&keyword=draft-and"); !reflect.DeepEqual(got, []string{"has-a-draft-and-a-sent-offer"}) {
		t.Fatalf("combined: %v", got)
	}
}

func TestCandidateListRefusesAnOfferStatusThatDoesNotExist(t *testing.T) {
	env := testutil.New(t)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?offer_status=bogus", nil), 400)
}
