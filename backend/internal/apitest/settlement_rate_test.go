//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// rate is one POST /api/settlement/rates body.
func rate(level string, monthly float64, from string) map[string]any {
	return map[string]any{"base_level": level, "monthly_rate": monthly, "valid_from": from}
}

type rateCard struct {
	ID          int     `json:"id"`
	BaseLevel   string  `json:"base_level"`
	MonthlyRate float64 `json:"monthly_rate"`
	ValidFrom   string  `json:"valid_from"`
	CreatedBy   string  `json:"created_by"`
	EnteredBy   string  `json:"created_by_name"`
}

func (f *rateFixture) list(t *testing.T) []rateCard {
	t.Helper()
	r := f.env.Do(t, f.finance, "GET", "/api/settlement/rates", nil)
	want(t, r, 200)
	var cards []rateCard
	r.Decode(t, &cards)
	return cards
}

type rateFixture struct {
	env     *testutil.Env
	finance testutil.Identity
	leader  testutil.Identity
}

func newRateFixture(t *testing.T) *rateFixture {
	t.Helper()
	env := testutil.New(t)
	return &rateFixture{
		env:     env,
		finance: env.CreateUser(t, "u-rate-finance", 0, "finance"),  // settlement:view + settlement:manage
		leader:  env.CreateUser(t, "u-rate-leader", 0, "bu_leader"), // settlement:view only
	}
}

// A price is appended, never edited: the levels keep their own history and the list hands it back newest first, so
// the screen can show "since when" without asking for a second date.
func TestSettlementRateCardAppendsAndLists(t *testing.T) {
	f := newRateFixture(t)

	r := f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 30000, "2026-01-01"))
	want(t, r, 201)
	var first rateCard
	r.Decode(t, &first)
	if first.ID == 0 || first.BaseLevel != "mid" || first.MonthlyRate != 30000 || first.ValidFrom != "2026-01-01" {
		t.Fatalf("%+v", first)
	}
	if first.CreatedBy != "u-rate-finance" {
		t.Fatalf("created_by = %q, want the user who entered it", first.CreatedBy)
	}
	// the screen names who set the price, so the list carries the name and not only the id
	if first.EnteredBy != "u-rate-finance" {
		t.Fatalf("created_by_name = %q, want the name of the user who entered it", first.EnteredBy)
	}

	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 35000, "2026-07-01")), 201)
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("junior", 20000, "2026-01-01")), 201)

	// level ascending, then the newest date of the level first
	got := f.list(t)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	if got[0].BaseLevel != "junior" || got[1].ValidFrom != "2026-07-01" || got[1].MonthlyRate != 35000 ||
		got[2].ValidFrom != "2026-01-01" || got[2].MonthlyRate != 30000 {
		t.Fatalf("%+v", got)
	}
}

// A price that would start in the past is refused: the months it covers are behind us, and a closed month must keep
// the rate it was closed with. The same day is refused too - two rows there would make the month's price ambiguous.
func TestSettlementRateCardRefusesBackdating(t *testing.T) {
	f := newRateFixture(t)
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("senior", 40000, "2026-03-01")), 201)

	r := f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("senior", 45000, "2026-02-01"))
	wantCoded(t, r, 409, "RATE_CARD_BACKDATED", map[string]any{"latest": "2026-03-01"})

	wantCoded(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("senior", 45000, "2026-03-01")),
		409, "RATE_CARD_EXISTS", nil)

	// another level starts its own history, so the same date is fine there
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("staff", 45000, "2026-01-01")), 201)
	if got := f.list(t); len(got) != 2 {
		t.Fatalf("a refused price must not be stored: %+v", got)
	}
}

// What the form can get wrong, and the field the client is told about.
func TestSettlementRateCardValidation(t *testing.T) {
	f := newRateFixture(t)

	wantErr(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("ceo", 1, "2026-01-01")),
		400, "RATE_CARD_LEVEL_INVALID")
	wantErr(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("", 1, "2026-01-01")),
		400, "RATE_CARD_LEVEL_INVALID")
	wantErr(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 0, "2026-01-01")),
		400, "RATE_CARD_RATE_INVALID")
	wantErr(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", -100, "2026-01-01")),
		400, "RATE_CARD_RATE_INVALID")

	// the date has no default: "from when" is the whole meaning of the row
	wantCoded(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 30000, "")),
		400, "REQUEST_FIELD_REQUIRED", map[string]any{"field": "valid_from"})
	wantCoded(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 30000, "2026-13-01")),
		400, "REQUEST_FIELD_INVALID", map[string]any{"field": "valid_from"})

	if got := f.list(t); len(got) != 0 {
		t.Fatalf("nothing should have been stored: %+v", got)
	}
}

// Reading a settlement and keeping its prices are two permissions: a BU leader reads, finance writes.
func TestSettlementRatePermissions(t *testing.T) {
	f := newRateFixture(t)

	want(t, f.env.Do(t, testutil.Anonymous, "GET", "/api/settlement/rates", nil), 401)
	want(t, f.env.Do(t, testutil.User("t-none"), "GET", "/api/settlement/rates", nil), 403)
	want(t, f.env.Do(t, testutil.User("t-none"), "POST", "/api/settlement/rates", rate("mid", 30000, "2026-01-01")), 403)

	want(t, f.env.Do(t, f.leader, "GET", "/api/settlement/rates", nil), 200)
	want(t, f.env.Do(t, f.leader, "POST", "/api/settlement/rates", rate("mid", 30000, "2026-01-01")), 403)

	if got := f.list(t); len(got) != 0 {
		t.Fatalf("a leader must not be able to store a price: %+v", got)
	}
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 30000, "2026-01-01")), 201)
}
