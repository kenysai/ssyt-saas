//go:build integration

package apitest

import (
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The offers table refuses states the code never produces, so a bug or a hand-written statement cannot leave one
// behind: each case below is a row (or change) that must be rejected by the named constraint.
func TestOfferSchemaConstraints(t *testing.T) {
	env := testutil.New(t)
	cand := env.Candidate(t, "Schema", 0, "t-rec-a")
	company := env.DefaultCompanyID(t)
	other := env.Company(t, "Other Co", "OC", 3, 1)
	wpOther := env.Workplace(t, other, "Other place")
	wpOwn := env.Workplace(t, company, "Own place")
	wpOnsite := env.OnsiteWorkplace(t, env.Client(t, "Some Client"), "On-site place")

	// a valid sent offer to start from
	sent := offerRow(t, env, cand, "已发出")
	hash := strings.Repeat("a", 32)

	cases := []struct {
		name, sql, constraint string
		args                  []any
	}{
		{"a workplace that does not exist", `UPDATE offers SET workplace_id = $2 WHERE id = $1`, "fk_offers_workplace", []any{sent, 999999}},
		{"a token without an expiry", `UPDATE offers SET offer_token_hash = $2::bytea WHERE id = $1`, "chk_offers_token_pair", []any{sent, hash}},
		{"an expiry without a token", `UPDATE offers SET offer_token_expiry = now() WHERE id = $1`, "chk_offers_token_pair", []any{sent}},
		{"a token hash of the wrong length", `UPDATE offers SET offer_token_hash = $2::bytea, offer_token_expiry = now() WHERE id = $1`, "chk_offers_token_hash_len", []any{sent, "short"}},
		{"a token on a draft", `INSERT INTO offers (candidate_id, status, company_id, created_by_user_id, offer_token_hash, offer_token_expiry)
			VALUES ($1, '草稿', $2, 'x', $3::bytea, now())`, "chk_offers_token_sent", []any{cand, company, hash}},
		{"six wrong guesses", `UPDATE offers SET phone_verify_attempts = 6 WHERE id = $1`, "chk_offers_attempts_cap", []any{sent}},
		{"a decision time on a sent offer", `UPDATE offers SET candidate_decided_at = now() WHERE id = $1`, "chk_offers_decided", []any{sent}},
		{"a signature on a sent offer", `UPDATE offers SET signature_data = 'data:image/png;base64,AAAA' WHERE id = $1`, "chk_offers_signature", []any{sent}},
		{"no company", `INSERT INTO offers (candidate_id, created_by_user_id) VALUES ($1, 'x')`, "", []any{cand}},
		{"a sent offer without a snapshot", `INSERT INTO offers (candidate_id, status, company_id, created_by_user_id) VALUES ($1, '已发出', $2, 'x')`, "chk_offers_snapshot", []any{cand, company}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := execErr(env, c.sql, c.args...)
			if err == nil {
				t.Fatal("the database accepted it")
			}
			if c.constraint != "" && constraintOf(err) != c.constraint {
				t.Fatalf("want constraint %s, got %v", c.constraint, err)
			}
		})
	}

	// the same columns, set the way the code sets them, are accepted
	// a workplace belongs to a company or a client, and an offer may be placed in any of them
	for name, id := range map[string]int{"own": wpOwn, "another company": wpOther, "on-site (client)": wpOnsite} {
		if err := execErr(env, `UPDATE offers SET workplace_id = $2 WHERE id = $1`, sent, id); err != nil {
			t.Fatalf("a workplace of %s: %v", name, err)
		}
	}
	if err := execErr(env, `UPDATE offers SET offer_token_hash = $2::bytea, offer_token_expiry = now() WHERE id = $1`, sent, hash); err != nil {
		t.Fatalf("a token on a sent offer: %v", err)
	}
	if err := execErr(env, `UPDATE offers SET status = '已接受', candidate_decided_at = now(), signature_data = 'data:image/png;base64,AAAA' WHERE id = $1`, sent); err != nil {
		t.Fatalf("an accepted offer with its signature: %v", err)
	}
	// a second offer cannot take the same token hash
	again := offerRow(t, env, cand, "已发出")
	err := execErr(env, `UPDATE offers SET offer_token_hash = $2::bytea, offer_token_expiry = now() WHERE id = $1`, again, hash)
	if constraintOf(err) != "uq_offers_token_hash" {
		t.Fatalf("a repeated token hash: %v", err)
	}
	// there is no plaintext token column any more
	if n := env.QueryInt(t, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'offers' AND column_name = 'offer_token'`); n != 0 {
		t.Fatal("offers still has a plaintext offer_token column")
	}
}
