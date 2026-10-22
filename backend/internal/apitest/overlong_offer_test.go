//go:build integration

package apitest

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The offer routes join the over-long test (overlong_test.go) from here, so that file changes by one line.
func init() {
	for route, why := range map[string]string{
		"POST /api/candidates/:id/offers/:oid/send":          "no body",
		"POST /api/candidates/:id/offers/:oid/generate-link": "no body",
		"POST /api/candidates/:id/offers/:oid/accept":        "no body",
		"POST /api/candidates/:id/offers/:oid/withdraw":      "no body",
		"POST /api/companies/:id/default":                    "no body",
		"POST /api/companies/:id/disable":                    "no body",
		"POST /api/companies/:id/enable":                     "no body",
	} {
		noStringInput[route] = why
	}
}

// offerOverlongCases are the offer routes with free text: the HR ones and the public link's.
func offerOverlongCases(t *testing.T, env *testutil.Env) []writeCase {
	def := env.DefaultCompanyID(t)
	cand := env.Candidate(t, "超长Offer候选人", 0, "")
	draft := func() int { return offerRow(t, env, cand, "草稿") }
	sent := func() int { return offerRow(t, env, cand, "已发出") }

	linkSeq := 0
	// a sent offer with a link of its own, for a candidate whose phone digits are always 1234
	link := func(suffix string) func() string {
		return func() string {
			linkSeq++
			c := env.QueryInt(t, `INSERT INTO candidates (name, phone, resume_text) VALUES ('超长链接候选人', $1, 'r') RETURNING id`,
				fmt.Sprintf("1391234%04d", linkSeq))
			raw := make([]byte, 32)
			if _, err := rand.Read(raw); err != nil {
				t.Fatal(err)
			}
			token := base64.RawURLEncoding.EncodeToString(raw)
			env.Exec(t, `INSERT INTO offers (candidate_id, status, company_id, company_snapshot, created_by_user_id, offer_token_hash, offer_token_expiry)
				VALUES ($1, '已发出', $2, '{"display_name":"我司"}'::jsonb, 't-rec-a', sha256($3::bytea), now() + interval '1 day')`, c, def, token)
			return "/api/offer-link/" + token + suffix
		}
	}

	return []writeCase{
		{route: "POST /api/candidates/:id/offers", path: fixed(offersPath(cand)), ok: 201, body: map[string]any{
			"company_id": def, "position": "岗位", "base": "上海", "onboard_time": "9:00", "work_hours": "朝九晚六", "salary_text": "20k",
			"salary_structure": "结构", "social_insurance_note": "社保", "benefits": "福利", "onboard_date": "2026-12-01",
			"work_location": "地址", "notes": "备注"}},
		{route: "PUT /api/candidates/:id/offers/:oid", path: func() string { return opath(cand, draft(), "") }, ok: 200, body: map[string]any{
			"position": "岗位", "base": "上海", "onboard_time": "9:00", "work_hours": "朝九晚六", "salary_text": "20k",
			"salary_structure": "结构", "social_insurance_note": "社保", "benefits": "福利", "onboard_date": "2026-12-01",
			"work_location": "地址", "notes": "备注"}},
		{route: "POST /api/candidates/:id/offers/:oid/reject", path: func() string { return opath(cand, sent(), "/reject") }, ok: 200,
			body: map[string]any{"reason": "原因", "note": "备注", "move_to_rejected": false}},
		{route: "POST /api/offer-link/:token/verify", path: link("/verify"), ok: 200, body: map[string]any{"phone4": "1234"}},
		{route: "POST /api/offer-link/:token/detail", path: link("/detail"), ok: 200, body: map[string]any{"phone4": "1234"}},
		{route: "POST /api/offer-link/:token/accept", path: link("/accept"), ok: 200,
			body: map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}},
		{route: "POST /api/offer-link/:token/decline", path: link("/decline"), ok: 200,
			body: map[string]any{"phone4": "1234", "reason": "原因", "note": "备注"}},
	}
}
