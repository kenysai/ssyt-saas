//go:build integration

package apitest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const phoneA = "13912345678" // middle four digits: 1234

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------- meta

func TestOfferLinkMeta(t *testing.T) {
	env := testutil.New(t)
	co := env.Company(t, "Legal Ltd", "LL", 3, 1)
	env.Exec(t, `UPDATE companies SET display_name = 'Brand', hr_phone = '021-5550' WHERE id = $1`, co)
	cand := newCandidate(t, env, recA, "Meta", phoneA, nil)
	oid := draftOffer(t, env, recA, cand, map[string]any{"company_id": co})
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 200)
	token := newLink(t, env, cand, oid)

	r := pub(t, env, "GET", linkPath(token, "/meta"), nil)
	want(t, r, 200)
	m := r.Map(t)
	if m["masked_phone"] != "139****5678" || m["company_name"] != "Brand" || m["company_hr_phone"] != "021-5550" {
		t.Fatalf("meta: %v", m)
	}
	if got := keysOf(m); strings.Join(got, ",") != "company_hr_phone,company_name,masked_phone" {
		t.Fatalf("meta shows more than it should: %v", got)
	}
	// the company as it was when the offer was sent, not as it is now
	env.Exec(t, `UPDATE companies SET display_name = 'Rebranded', hr_phone = '000' WHERE id = $1`, co)
	m = pub(t, env, "GET", linkPath(token, "/meta"), nil).Map(t)
	if m["company_name"] != "Brand" || m["company_hr_phone"] != "021-5550" {
		t.Fatalf("the snapshot moved: %v", m)
	}
	// a withdrawn offer still names its company: the page says it was withdrawn when the digits are asked for
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 200)
	want(t, pub(t, env, "GET", linkPath(token, "/meta"), nil), 200)
}

func TestOfferLinkRefusesWhatIsNotALink(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	body := map[string]any{"phone4": phone4(phoneA)}
	routes := []struct{ method, suffix string }{{"GET", "/meta"}, {"POST", "/verify"}, {"POST", "/detail"}, {"POST", "/accept"}, {"POST", "/decline"}}

	notFound := []string{
		strings.Repeat("a", 43),                   // the right shape, no such offer
		strings.Repeat("a", 42),                   // too short
		strings.Repeat("a", 44),                   // too long
		"%20" + strings.Repeat("a", 40),           // an encoded space
		strings.Repeat("a", 32),                   // a rims-style uuid hex
		strings.ToUpper(token)[:43],               // a mangled copy
		strings.Repeat("+", 43),                   // not the base64url alphabet
		strings.Replace(token, token[:1], "!", 1), // one bad character
	}
	for _, bad := range notFound {
		for _, rt := range routes {
			r := pub(t, env, rt.method, linkPath(bad, rt.suffix), body)
			wantErr(t, r, 404, "RECRUIT_OFFER_LINK_INVALID")
		}
	}
	// the guesses at tokens cost the real offer nothing and change nothing
	if attempts(t, env, oid) != 0 || offerStr(t, env, oid, "status") != "已发出" {
		t.Fatal("a bad token touched the offer")
	}
	_ = cand

	// the old methods and paths do not exist: no digits in a URL
	wantErr(t, pub(t, env, "GET", linkPath(token, "/detail")+"?phone4=1234", nil), 404, "ROUTE_NOT_FOUND")
	wantErr(t, pub(t, env, "GET", linkPath(token, ""), nil), 404, "ROUTE_NOT_FOUND")
}

// ---------------------------------------------------------------- verify

func TestOfferLinkVerify(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Verified Person", phoneA, nil)
	oid := draftOffer(t, env, recA, cand, map[string]any{"position": "Go Developer"})
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 200)
	token := newLink(t, env, cand, oid)

	r := pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"})
	want(t, r, 200)
	m := r.Map(t)
	if m["ok"] != true || m["candidate_name"] != "Verified Person" || m["position"] != "Go Developer" || m["readonly"] != false || m["status"] != "已发出" {
		t.Fatalf("verify: %v", m)
	}
	if strings.Join(keysOf(m), ",") != "candidate_name,ok,position,readonly,status" {
		t.Fatalf("verify shows more than it should: %v", keysOf(m))
	}

	// a typing mistake (not four digits) is a 400 and costs no guess
	for _, bad := range []any{"", "123", "12345", "12a4", "１２３４", " 123", nil} {
		r := pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": bad})
		wantErr(t, r, 400, "RECRUIT_OFFER_PHONE4_INVALID")
	}
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{}), 400, "RECRUIT_OFFER_PHONE4_INVALID")
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), "{nope"), 400, "REQUEST_BODY_INVALID")
	if attempts(t, env, oid) != 0 {
		t.Fatalf("typing mistakes were counted as guesses: %d", attempts(t, env, oid))
	}
}

func TestOfferLinkWrongDigitsCountDown(t *testing.T) {
	env := testutil.New(t)
	_, oid, token := linkedOffer(t, env, phoneA)
	for i, remaining := range []float64{4, 3, 2, 1, 0} {
		r := pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"})
		wantErr(t, r, 403, "RECRUIT_OFFER_PHONE_MISMATCH") // not 401: the web client would try to refresh a login
		if errDetails(t, r)["remaining"] != remaining {
			t.Fatalf("guess %d: details %v", i+1, errDetails(t, r))
		}
		if !strings.Contains(errMessage(t, r), "还可尝试") {
			t.Fatalf("message: %s", errMessage(t, r))
		}
		if attempts(t, env, oid) != i+1 {
			t.Fatalf("after guess %d the counter is %d", i+1, attempts(t, env, oid))
		}
	}
	// locked: even the right digits are refused, on every route that asks for them
	for _, rt := range []struct{ suffix string }{{"/verify"}, {"/detail"}, {"/decline"}} {
		wantErr(t, pub(t, env, "POST", linkPath(token, rt.suffix), map[string]any{"phone4": "1234"}), 429, "RECRUIT_OFFER_LINK_LOCKED")
	}
	wantErr(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}), 429, "RECRUIT_OFFER_LINK_LOCKED")
	if attempts(t, env, oid) != 5 || offerStr(t, env, oid, "status") != "已发出" {
		t.Fatal("a locked link changed the offer")
	}
	// HR generates a new link: the old one is dead, the new one starts clean
	cand := env.QueryInt(t, `SELECT candidate_id FROM offers WHERE id = $1`, oid)
	fresh := newLink(t, env, cand, oid)
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"}), 404, "RECRUIT_OFFER_LINK_INVALID")
	want(t, pub(t, env, "POST", linkPath(fresh, "/verify"), map[string]any{"phone4": "1234"}), 200)
}

func TestOfferLinkRightDigitsStartTheGuessesOver(t *testing.T) {
	env := testutil.New(t)
	_, oid, token := linkedOffer(t, env, phoneA)
	for i := 0; i < 3; i++ {
		wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "9999"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
	}
	if attempts(t, env, oid) != 3 {
		t.Fatal("three guesses expected")
	}
	want(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"}), 200)
	if attempts(t, env, oid) != 0 {
		t.Fatalf("the right digits must reset the counter, it is %d", attempts(t, env, oid))
	}
	// and the full five are available again
	for remaining := 4; remaining >= 0; remaining-- {
		r := pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "9999"})
		if errDetails(t, r)["remaining"] != float64(remaining) {
			t.Fatalf("remaining: %v", errDetails(t, r))
		}
	}
}

func TestOfferLinkNeedsAUsableCandidatePhone(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	env.Exec(t, `UPDATE candidates SET phone = '未识别' WHERE id = $1`, cand) // the number was lost after the link was made
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"}), 400, "RECRUIT_OFFER_PHONE_INCOMPLETE")
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "未识别"}), 400, "RECRUIT_OFFER_PHONE4_INVALID")
	if attempts(t, env, oid) != 0 {
		t.Fatal("no guess was possible, none may be counted")
	}
}

func TestOfferLinkExpiry(t *testing.T) {
	env := testutil.New(t)
	_, oid, token := linkedOffer(t, env, phoneA)
	body := map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}
	env.Exec(t, `UPDATE offers SET offer_token_expiry = now() - interval '1 second' WHERE id = $1`, oid)
	for _, rt := range []struct{ method, suffix string }{{"GET", "/meta"}, {"POST", "/verify"}, {"POST", "/detail"}, {"POST", "/accept"}, {"POST", "/decline"}} {
		wantErr(t, pub(t, env, rt.method, linkPath(token, rt.suffix), body), 410, "RECRUIT_OFFER_LINK_EXPIRED")
	}
	// the wrong digits on an expired link: still just "expired", and no guess is counted
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"}), 410, "RECRUIT_OFFER_LINK_EXPIRED")
	if attempts(t, env, oid) != 0 || offerStr(t, env, oid, "status") != "已发出" {
		t.Fatal("an expired link changed the offer")
	}
	// a link that still has a second left works
	env.Exec(t, `UPDATE offers SET offer_token_expiry = now() + interval '1 minute' WHERE id = $1`, oid)
	want(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"}), 200)
}

func TestOfferLinkStatusGates(t *testing.T) {
	env := testutil.New(t)
	good := map[string]any{"phone4": "1234"}

	// withdrawn
	cand, oid, token := linkedOffer(t, env, phoneA)
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 200)
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), good), 409, "RECRUIT_OFFER_LINK_WITHDRAWN")
	wantErr(t, pub(t, env, "POST", linkPath(token, "/detail"), good), 409, "RECRUIT_OFFER_LINK_WITHDRAWN")
	wantErr(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}), 409, "RECRUIT_OFFER_LINK_NOT_ACCEPTABLE")
	wantErr(t, pub(t, env, "POST", linkPath(token, "/decline"), good), 409, "RECRUIT_OFFER_LINK_NOT_DECLINABLE")
	// wrong digits on a withdrawn offer: the state is told first, nothing is guessed
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"}), 409, "RECRUIT_OFFER_LINK_WITHDRAWN")
	if attempts(t, env, oid) != 0 {
		t.Fatal("guesses on a withdrawn offer were counted")
	}

	// the state "expired" is never produced but exists: it cannot be opened
	cand2, oid2, token2 := linkedOffer(t, env, "13987654321")
	env.Exec(t, `UPDATE offers SET status = '已过期' WHERE id = $1`, oid2)
	wantErr(t, pub(t, env, "POST", linkPath(token2, "/verify"), map[string]any{"phone4": "8765"}), 409, "RECRUIT_OFFER_LINK_UNAVAILABLE")
	_ = cand2

	// accepted and declined offers can be read, not changed
	for _, status := range []string{"已接受", "已拒绝"} {
		phone := map[string]string{"已接受": "13711112222", "已拒绝": "13733334444"}[status]
		_, o, tok := linkedOffer(t, env, phone)
		env.Exec(t, `UPDATE offers SET status = $2 WHERE id = $1`, o, status)
		r := pub(t, env, "POST", linkPath(tok, "/verify"), map[string]any{"phone4": phone4(phone)})
		want(t, r, 200)
		if m := r.Map(t); m["readonly"] != true || m["status"] != status {
			t.Fatalf("%s: %v", status, m)
		}
		want(t, pub(t, env, "POST", linkPath(tok, "/detail"), map[string]any{"phone4": phone4(phone)}), 200)
		wantErr(t, pub(t, env, "POST", linkPath(tok, "/accept"), map[string]any{"phone4": phone4(phone), "signature_data": signaturePNG(t)}), 409, "RECRUIT_OFFER_LINK_NOT_ACCEPTABLE")
		wantErr(t, pub(t, env, "POST", linkPath(tok, "/decline"), map[string]any{"phone4": phone4(phone)}), 409, "RECRUIT_OFFER_LINK_NOT_DECLINABLE")
	}
}

func TestOfferLinkOfACandidateInTheTrash(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	want(t, env.Do(t, recA, "DELETE", cpath(cand, ""), nil), 204)
	body := map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}
	for _, rt := range []struct{ method, suffix string }{{"GET", "/meta"}, {"POST", "/verify"}, {"POST", "/detail"}, {"POST", "/accept"}, {"POST", "/decline"}} {
		wantErr(t, pub(t, env, rt.method, linkPath(token, rt.suffix), body), 404, "RECRUIT_OFFER_LINK_INVALID")
	}
	if offerStr(t, env, oid, "status") != "已发出" || cstr(t, env, cand, "current_status") != "待审" {
		t.Fatal("a removed candidate's offer was changed through its link")
	}
	// restored, the link works again
	want(t, env.Do(t, recA, "POST", cpath(cand, "/restore"), nil), 200)
	want(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"}), 200)
}

// ---------------------------------------------------------------- detail

func TestOfferLinkDetailIsTheLetterAndNothingElse(t *testing.T) {
	env := testutil.New(t)
	co := env.Company(t, "Legal Ltd", "LL", 3, 1)
	env.Exec(t, `UPDATE companies SET display_name = 'Brand', hr_phone = '021-5550', offer_payroll_bank = 'Bank A',
		offer_internship_clause = 'Clause A', offer_valid_days = 4, offer_documents = 'ID card
Diploma' WHERE id = $1`, co)
	cand := newCandidate(t, env, recA, "Letter Person", phoneA, nil)
	oid := draftOffer(t, env, recA, cand, map[string]any{
		"company_id": co, "position": "Dev", "contract_years": 4, "probation_months": 2, "probation_salary_rate": 90, "salary_value": 18000,
		"salary_text": "18k", "salary_structure": "40/40/20", "social_insurance_note": "si", "benefits": "b", "onboard_date": "2026-12-01",
		"onboard_time": "10:00", "work_location": "Somewhere 1", "work_hours": "9-6", "notes": "SECRET INTERNAL NOTE"})
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 200)
	token := newLink(t, env, cand, oid)
	// the offer was written at 17:00 UTC = 01:00 the next day in Beijing
	env.Exec(t, `UPDATE offers SET created_at = '2026-10-20 17:00:00+00' WHERE id = $1`, oid)

	r := pub(t, env, "POST", linkPath(token, "/detail"), map[string]any{"phone4": "1234"})
	want(t, r, 200)
	m := r.Map(t)
	for k, v := range map[string]any{
		"company_name": "Brand", "company_hr_phone": "021-5550", "company_payroll_bank": "Bank A", "company_internship_clause": "Clause A",
		"company_valid_days": float64(4), "company_documents": "ID card\nDiploma", "candidate_name": "Letter Person", "position": "Dev",
		"contract_years": float64(4), "probation_months": float64(2), "probation_salary_rate": float64(90), "salary_value": float64(18000),
		"salary_text": "18k", "salary_structure": "40/40/20", "social_insurance_note": "si", "benefits": "b", "onboard_date": "2026-12-01",
		"onboard_time": "10:00", "work_location": "Somewhere 1", "work_hours": "9-6", "offer_date": "2026年10月21日", "status": "已发出",
		"candidate_decided_at": nil, "signature_data": nil,
	} {
		if m[k] != v {
			t.Errorf("%s: got %v want %v", k, m[k], v)
		}
	}
	// exactly these keys: no HR notes, no ids, no creator, no company id, no other offers
	wantKeys := "benefits,candidate_decided_at,candidate_name,company_documents,company_hr_phone,company_internship_clause,company_name," +
		"company_payroll_bank,company_valid_days,contract_years,offer_date,onboard_date,onboard_time,position,probation_months," +
		"probation_salary_rate,salary_structure,salary_text,salary_value,signature_data,social_insurance_note,status,work_hours,work_location"
	if got := strings.Join(keysOf(m), ","); got != wantKeys {
		t.Fatalf("the letter shows other things:\n got %s\nwant %s", got, wantKeys)
	}
	if strings.Contains(string(r.Body), "SECRET INTERNAL NOTE") {
		t.Fatal("the internal HR note reached the candidate")
	}
	// the digits are checked here too
	wantErr(t, pub(t, env, "POST", linkPath(token, "/detail"), map[string]any{"phone4": "0000"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
}

// ---------------------------------------------------------------- accept

func TestOfferLinkAccept(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	env.Exec(t, `UPDATE candidates SET current_status = '待录用' WHERE id = $1`, cand)

	// a signature with a trailing payload: it is stored re-encoded, without the payload
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(signaturePNG(t), "data:image/png;base64,"))
	dirty := "data:image/png;base64," + base64.StdEncoding.EncodeToString(append(append([]byte{}, raw...), []byte("TRAILING-GARBAGE")...))

	body := map[string]any{"phone4": "1234", "signature_data": dirty}
	r := fromIP(env, "198.51.100.23", "POST", linkPath(token, "/accept"), body)
	want(t, r, 200)
	if r.Map(t)["ok"] != true {
		t.Fatalf("answer: %s", r)
	}
	if offerStr(t, env, oid, "status") != "已接受" || cstr(t, env, cand, "current_status") != "待入职" {
		t.Fatal("the offer and the candidate must move")
	}
	if offerStr(t, env, oid, "candidate_ip") != "198.51.100.23" {
		t.Fatalf("candidate ip: %q", offerStr(t, env, oid, "candidate_ip"))
	}
	if env.QueryInt(t, `SELECT count(*) FROM offers WHERE id = $1 AND candidate_decided_at IS NOT NULL AND candidate_decided_at > now() - interval '1 minute'`, oid) != 1 {
		t.Fatal("the decision time is missing")
	}
	stored := offerStr(t, env, oid, "signature_data")
	if stored == dirty || strings.Contains(stored, "TRAILING") {
		t.Fatal("the signature was stored as it came in")
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, "data:image/png;base64,"))
	if err != nil || bytes.Contains(data, []byte("TRAILING-GARBAGE")) {
		t.Fatalf("the stored signature still has the payload (%v)", err)
	}
	if img, err := png.Decode(bytes.NewReader(data)); err != nil || img.Bounds() != image.Rect(0, 0, 240, 80) {
		t.Fatalf("the stored signature is not the drawing: %v", err)
	}
	// who: nobody. one Offer已接受 event with the move, no 状态变更, no operator, nobody rejected
	evs := events(t, env, cand)
	if last := evs[len(evs)-1]; last != [5]string{"Offer已接受", "候选人通过自助链接接受 Offer 并完成电子签名，等待入职", "待录用", "待入职", ""} {
		t.Fatalf("event: %v", last)
	}
	for _, e := range evs {
		if e[0] == "状态变更" {
			t.Fatalf("an extra 状态变更 event: %v", evs)
		}
	}
	if cstr(t, env, cand, "rejected_by_user_id") != "" {
		t.Fatal("rejected_by must stay empty")
	}

	// what HR sees: accepted, with the candidate's own decision time and signature
	var items []map[string]any
	env.Do(t, recA, "GET", offersPath(cand), nil).Decode(t, &items)
	if items[0]["status"] != "已接受" || items[0]["has_signature"] != true || items[0]["candidate_decided_at"] == nil || items[0]["signature_data"] != stored {
		t.Fatalf("HR's view: %v", items[0])
	}
	// the candidate can read it again, with the signature, and cannot accept twice
	m := pub(t, env, "POST", linkPath(token, "/detail"), map[string]any{"phone4": "1234"}).Map(t)
	if m["status"] != "已接受" || m["signature_data"] != stored || m["candidate_decided_at"] == nil {
		t.Fatalf("detail after accepting: %v", m)
	}
	wantErr(t, pub(t, env, "POST", linkPath(token, "/accept"), body), 409, "RECRUIT_OFFER_LINK_NOT_ACCEPTABLE")
	wantErr(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234"}), 409, "RECRUIT_OFFER_LINK_NOT_DECLINABLE")
}

// A bad signature or wrong digits write nothing at all.
func TestOfferLinkAcceptWritesNothingOnRefusal(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	nEvents := len(events(t, env, cand))
	unchanged := func(what string) {
		t.Helper()
		if offerStr(t, env, oid, "status") != "已发出" || offerStr(t, env, oid, "signature_data") != "" || offerStr(t, env, oid, "candidate_decided_at") != "" ||
			cstr(t, env, cand, "current_status") != "待审" || len(events(t, env, cand)) != nEvents {
			t.Fatalf("%s: something was written", what)
		}
	}
	blank := image.NewNRGBA(image.Rect(0, 0, 100, 40))
	var blankPNG bytes.Buffer
	_ = png.Encode(&blankPNG, blank)
	for name, sig := range map[string]any{
		"no signature":    nil,
		"empty":           "",
		"not a data URL":  "hello",
		"jpeg prefix":     "data:image/jpeg;base64,AAAA",
		"garbage in png":  "data:image/png;base64,AAAA",
		"not base64":      "data:image/png;base64,%%%",
		"transparent pad": "data:image/png;base64," + base64.StdEncoding.EncodeToString(blankPNG.Bytes()),
		"a number":        12,
	} {
		r := pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": sig})
		if name == "a number" {
			wantErr(t, r, 400, "REQUEST_FIELD_INVALID")
		} else {
			wantErr(t, r, 400, "RECRUIT_OFFER_SIGNATURE_INVALID")
		}
		unchanged(name)
	}
	if attempts(t, env, oid) != 0 {
		t.Fatal("a bad drawing cost a guess")
	}

	// too big: over 200 KB as a PNG (noise does not compress)
	noise := image.NewNRGBA(image.Rect(0, 0, 500, 500))
	rng := rand.New(rand.NewSource(7))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rng.Intn(256))
	}
	var big bytes.Buffer
	_ = png.Encode(&big, noise)
	r := pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": "data:image/png;base64," + base64.StdEncoding.EncodeToString(big.Bytes())})
	wantErr(t, r, 400, "RECRUIT_OFFER_SIGNATURE_TOO_LARGE")
	if errDetails(t, r)["max_kb"] != float64(200) {
		t.Fatalf("details: %v", errDetails(t, r))
	}
	unchanged("too big")
	// a body over 512 KB is cut off before it is read
	huge := `{"phone4":"1234","signature_data":"` + strings.Repeat("A", 600<<10) + `"}`
	wantErr(t, pub(t, env, "POST", linkPath(token, "/accept"), huge), 400, "RECRUIT_OFFER_SIGNATURE_TOO_LARGE")
	unchanged("huge body")

	// wrong digits with a good drawing
	wantErr(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "0000", "signature_data": signaturePNG(t)}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
	unchanged("wrong digits")
	if attempts(t, env, oid) != 1 {
		t.Fatal("the wrong digits must count")
	}
}

// ---------------------------------------------------------------- decline

func TestOfferLinkDecline(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	env.Exec(t, `UPDATE candidates SET current_status = '待录用' WHERE id = $1`, cand)

	r := fromIP(env, "198.51.100.77", "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "reason": " 薪资差距 ", "note": " 想要更多 "})
	want(t, r, 200)
	if offerStr(t, env, oid, "status") != "已拒绝" || offerStr(t, env, oid, "rejection_reason") != "薪资差距" ||
		offerStr(t, env, oid, "candidate_note") != "想要更多" || offerStr(t, env, oid, "candidate_ip") != "198.51.100.77" ||
		offerStr(t, env, oid, "candidate_decided_at") == "" {
		t.Fatal("the offer does not record the decision")
	}
	if cstr(t, env, cand, "current_status") != "淘汰" || cstr(t, env, cand, "rejection_reason") != "候选人婉拒Offer" ||
		cstr(t, env, cand, "rejection_note") != "薪资差距" || cstr(t, env, cand, "rejected_by_user_id") != "" ||
		cstr(t, env, cand, "rejected_at") == "" {
		t.Fatal("the candidate was not rejected as a decline: reason 候选人婉拒Offer, note = the reason, nobody rejected")
	}
	evs := events(t, env, cand)
	if last := evs[len(evs)-1]; last != [5]string{"Offer已拒绝", "候选人通过自助链接婉拒 Offer，原因：薪资差距", "待录用", "淘汰", ""} {
		t.Fatalf("event: %v", last)
	}
	for _, e := range evs {
		if e[0] == "状态变更" {
			t.Fatalf("an extra 状态变更 event: %v", evs)
		}
	}
	wantErr(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234"}), 409, "RECRUIT_OFFER_LINK_NOT_DECLINABLE")
	// read-only afterwards
	if m := pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "1234"}).Map(t); m["readonly"] != true || m["status"] != "已拒绝" {
		t.Fatalf("after declining: %v", m)
	}
}

func TestOfferLinkDeclineNotes(t *testing.T) {
	env := testutil.New(t)
	// no reason: the candidate's note becomes the rejection note; neither: no note
	cases := []struct {
		reason, note, wantNote, wantEvent string
	}{
		{"", "just a note", "just a note", "候选人通过自助链接婉拒 Offer"},
		{"", "", "", "候选人通过自助链接婉拒 Offer"},
		{"其他", "details", "其他", "候选人通过自助链接婉拒 Offer，原因：其他"},
	}
	for i, c := range cases {
		phone := "1371111000" + itoa(i)
		cand, oid, token := linkedOffer(t, env, phone)
		want(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": phone4(phone), "reason": c.reason, "note": c.note}), 200)
		if got := cstr(t, env, cand, "rejection_note"); got != c.wantNote {
			t.Errorf("case %d: rejection note %q, want %q", i, got, c.wantNote)
		}
		evs := events(t, env, cand)
		if got := evs[len(evs)-1][1]; got != c.wantEvent {
			t.Errorf("case %d: event %q", i, got)
		}
		_ = oid
	}
}

func TestOfferLinkDeclineLimits(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	r := pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "reason": strings.Repeat("字", 65)})
	wantErr(t, r, 400, "RECRUIT_FIELD_TOO_LONG")
	if d := errDetails(t, r); d["field"] != "reason" || d["max"] != float64(64) {
		t.Fatalf("details: %v", d)
	}
	r = pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "note": strings.Repeat("字", 501)})
	wantErr(t, r, 400, "RECRUIT_FIELD_TOO_LONG")
	if offerStr(t, env, oid, "status") != "已发出" || cstr(t, env, cand, "current_status") != "待审" || attempts(t, env, oid) != 0 {
		t.Fatal("a refused decline changed something or cost a guess")
	}
	want(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "reason": strings.Repeat("字", 64), "note": strings.Repeat("字", 500)}), 200)
}

// Whoever entered the candidate, the candidate's own link works.
func TestOfferLinkWorksForEveryRecruitersCandidates(t *testing.T) {
	env := testutil.New(t)
	for i, owner := range []testutil.Identity{recA, recB, recDept} {
		phone := "1360000000" + itoa(i)
		cand := newCandidate(t, env, owner, "Owned "+itoa(i), phone, nil)
		oid := sentOffer(t, env, testutil.Admin, cand)
		token := newLink(t, env, cand, oid)
		want(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": phone4(phone)}), 200)
		want(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": phone4(phone), "signature_data": signaturePNG(t)}), 200)
		if cstr(t, env, cand, "current_status") != "待入职" {
			t.Fatalf("owner %d: the candidate did not move", i)
		}
	}
}

// ---------------------------------------------------------------- brute force

// 30 requests guessing at once: the row lock lets exactly five guesses be compared, the rest are locked out.
func TestOfferLinkConcurrentGuessesAreCapped(t *testing.T) {
	env := testutil.New(t)
	_, oid, token := linkedOffer(t, env, phoneA)
	const n = 30
	statuses := make([]int, n)
	codes := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"})
			statuses[i] = r.Status
			var env struct {
				Error struct{ Code string } `json:"error"`
			}
			_ = json.Unmarshal(r.Body, &env)
			codes[i] = env.Error.Code
		}()
	}
	wg.Wait()
	mismatch, locked := 0, 0
	for i := range statuses {
		switch {
		case statuses[i] == 403 && codes[i] == "RECRUIT_OFFER_PHONE_MISMATCH":
			mismatch++
		case statuses[i] == 429 && codes[i] == "RECRUIT_OFFER_LINK_LOCKED":
			locked++
		}
	}
	if mismatch != 5 || locked != n-5 {
		t.Fatalf("want 5 wrong guesses and %d locked, got %d and %d (%v %v)", n-5, mismatch, locked, statuses, codes)
	}
	if attempts(t, env, oid) != 5 {
		t.Fatalf("the counter is %d", attempts(t, env, oid))
	}
}

// One client address trying many links is stopped by the address limit, before anything is compared.
func TestOfferLinkGuessesAcrossLinksAreCappedPerAddress(t *testing.T) {
	env := testutil.New(t)
	const spray = "203.0.113.9"
	var oids []int
	var tokens []string
	var phones []string
	for i := 0; i < 6; i++ {
		phone := "1355500000" + itoa(i)
		_, oid, token := linkedOffer(t, env, phone)
		oids, tokens, phones = append(oids, oid), append(tokens, token), append(phones, phone)
	}
	// 20 wrong guesses (4 on each of 5 links) are answered as wrong guesses
	for i := 0; i < 5; i++ {
		for g := 0; g < 4; g++ {
			wantErr(t, fromIP(env, spray, "POST", linkPath(tokens[i], "/verify"), map[string]any{"phone4": "0000"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
		}
	}
	count, err := env.Redis.Get(t.Context(), "ratelimit:offer-link-fail:"+spray).Int()
	if err != nil || count != 20 {
		t.Fatalf("the address counter: %d %v", count, err)
	}
	// the 21st, on a link nobody has touched: refused, and that link's guesses are untouched
	wantErr(t, fromIP(env, spray, "POST", linkPath(tokens[5], "/verify"), map[string]any{"phone4": "0000"}), 429, "RECRUIT_OFFER_LINK_TOO_MANY")
	if attempts(t, env, oids[5]) != 0 {
		t.Fatal("a refused request used a guess of the link")
	}
	// even the right digits from this address are refused now
	wantErr(t, fromIP(env, spray, "POST", linkPath(tokens[5], "/verify"), map[string]any{"phone4": phone4(phones[5])}), 429, "RECRUIT_OFFER_LINK_TOO_MANY")
	// another address is not affected
	want(t, fromIP(env, "203.0.113.10", "POST", linkPath(tokens[5], "/verify"), map[string]any{"phone4": phone4(phones[5])}), 200)
	// and the limit is only for guesses: a typing mistake is no guess, and the same address can still open the pages
	// that need no digits
	want(t, fromIP(env, spray, "GET", linkPath(tokens[5], "/meta"), nil), 200)
}

// ---------------------------------------------------------------- audit trail

func TestOfferLinkAuditTrailNeverHoldsTheToken(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	wantErr(t, pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
	want(t, pub(t, env, "POST", linkPath(token, "/detail"), map[string]any{"phone4": "1234"}), 200)
	want(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}), 200)

	// the decision is recorded at once (synchronously), with a summary and the ids, no user
	acc := auditOne(t, env, `route = '/api/offer-link/:token/accept'`)
	if acc.Action != "accept" || acc.Outcome != "success" || acc.UserID != nil || !strings.Contains(s(acc.Summary), "自助链接接受 Offer") {
		t.Fatalf("accept event: %+v", acc)
	}
	if acc.Details["offer_id"] != float64(oid) || acc.Details["candidate_id"] != float64(cand) {
		t.Fatalf("accept details: %v", acc.Details)
	}
	if strings.Contains(acc.Path, token) || acc.ResourceID != nil && *acc.ResourceID != "" {
		t.Fatalf("the path must be redacted and name no resource: %q %v", acc.Path, acc.ResourceID)
	}
	// nothing that was sent is anywhere: not the token, not the signature (the digits are four numbers in a sea of
	// others; the request body is never read by the audit middleware)
	for _, row := range auditRows(t, env, `route LIKE '/api/offer-link/%'`) {
		for _, secret := range []string{token, "data:image/png", "signature_data"} {
			if strings.Contains(row.Text, secret) {
				t.Errorf("an audit row contains %q: %s", secret, row.Text)
			}
		}
	}
	// the refused guess is recorded as a refusal, the opening of the page is not an event
	if rows := auditRows(t, env, `route = '/api/offer-link/:token/verify' AND status = 403`); len(rows) == 0 {
		t.Fatal("a wrong guess must be in the audit trail")
	}
	if rows := auditRows(t, env, `route = '/api/offer-link/:token/meta'`); len(rows) != 0 {
		t.Fatalf("opening the page is not an event: %+v", rows)
	}
}

// The whole group is limited per client address (60 requests a minute), whatever the requests are.
func TestOfferLinkRequestsPerAddressAreCapped(t *testing.T) {
	env := testutil.New(t)
	const ip = "203.0.113.50"
	bad := strings.Repeat("a", 43) // the right shape, no such offer: cheap to answer
	for i := 1; i <= 60; i++ {
		if r := fromIP(env, ip, "GET", linkPath(bad, "/meta"), nil); r.Status != 404 {
			t.Fatalf("request %d: %s", i, r)
		}
	}
	wantErr(t, fromIP(env, ip, "GET", linkPath(bad, "/meta"), nil), 429, "TOO_MANY_REQUESTS")
	wantErr(t, fromIP(env, ip, "POST", linkPath(bad, "/verify"), map[string]any{"phone4": "1234"}), 429, "TOO_MANY_REQUESTS")
	// another address is not affected
	wantErr(t, fromIP(env, "203.0.113.51", "GET", linkPath(bad, "/meta"), nil), 404, "RECRUIT_OFFER_LINK_INVALID")
}

// The same link used by several requests at once (a double click, two tabs): one decision is recorded, the others
// are told it is done.
func TestOfferLinkConcurrentAcceptAndDecline(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	sig := signaturePNG(t)
	const n = 6
	statuses := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				statuses[i] = pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": sig}).Status
			} else {
				statuses[i] = pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "reason": "late"}).Status
			}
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
		t.Fatalf("want one decision and %d refusals, got %v", n-1, statuses)
	}
	decisions := 0
	for _, e := range events(t, env, cand) {
		if e[0] == "Offer已接受" || e[0] == "Offer已拒绝" {
			decisions++
		}
	}
	status := offerStr(t, env, oid, "status")
	candStatus := cstr(t, env, cand, "current_status")
	if decisions != 1 || (status == "已接受") != (candStatus == "待入职") || (status == "已拒绝") != (candStatus == "淘汰") {
		t.Fatalf("one decision, and the candidate follows it: %d events, offer %s, candidate %s", decisions, status, candStatus)
	}
}

// ---------------------------------------------------------------- headers of the public routes

// Every answer of the public offer routes (success, refusal, rate limit) is not cached, sends no referrer and is
// not indexed: the address carries the token.
func TestOfferLinkAnswersCarryPrivacyHeaders(t *testing.T) {
	env := testutil.New(t)
	_, _, token := linkedOffer(t, env, phoneA)
	check := func(what string, r *testutil.Resp) {
		t.Helper()
		for k, v := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex"} {
			if got := r.Header.Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q (HTTP %d)", what, k, got, v, r.Status)
			}
		}
	}
	good := map[string]any{"phone4": "1234"}
	check("meta", pub(t, env, "GET", linkPath(token, "/meta"), nil))
	check("verify", pub(t, env, "POST", linkPath(token, "/verify"), good))
	check("detail", pub(t, env, "POST", linkPath(token, "/detail"), good))
	check("wrong digits", pub(t, env, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"}))
	check("bad token", pub(t, env, "GET", linkPath(strings.Repeat("a", 43), "/meta"), nil))
	check("bad body", pub(t, env, "POST", linkPath(token, "/verify"), "{nope"))
	check("decline", pub(t, env, "POST", linkPath(token, "/decline"), good))
	check("accept", pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}))
}

// The counter of wrong guesses of an address always has an end: a counter left without one (a crash between the
// count and the expiry in an older call) is given one by the next failure, so that address is not blocked forever.
func TestOfferLinkFailureCounterAlwaysExpires(t *testing.T) {
	env := testutil.New(t)
	_, _, token := linkedOffer(t, env, phoneA)
	ctx := t.Context()
	const ip = "198.51.100.77"
	key := "ratelimit:offer-link-fail:" + ip

	wantErr(t, fromIP(env, ip, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0000"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
	if ttl := env.Redis.TTL(ctx, key).Val(); ttl <= 0 || ttl > time.Hour {
		t.Fatalf("a fresh counter must expire within the hour, ttl = %v", ttl)
	}
	// a counter that lost its expiry
	if err := env.Redis.Persist(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	wantErr(t, fromIP(env, ip, "POST", linkPath(token, "/verify"), map[string]any{"phone4": "0001"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
	if ttl := env.Redis.TTL(ctx, key).Val(); ttl <= 0 || ttl > time.Hour {
		t.Fatalf("a counter without an expiry must be given one, ttl = %v", ttl)
	}
	if n, _ := env.Redis.Get(ctx, key).Int(); n != 2 {
		t.Fatalf("two failures counted, got %d", n)
	}
}

// A body over 8 KB on the routes that carry only four digits and two short texts is "too large" in general words,
// not a signature problem; nothing is written and no guess is counted.
func TestOfferLinkOversizedBodyIsNotASignatureError(t *testing.T) {
	env := testutil.New(t)
	_, oid, token := linkedOffer(t, env, phoneA)
	huge := `{"phone4":"1234","note":"` + strings.Repeat("A", 9<<10) + `"}`
	for _, suffix := range []string{"/verify", "/detail", "/decline"} {
		wantErr(t, pub(t, env, "POST", linkPath(token, suffix), huge), 413, "RECRUIT_OFFER_BODY_TOO_LARGE")
	}
	if offerStr(t, env, oid, "status") != "已发出" || attempts(t, env, oid) != 0 {
		t.Fatal("a refused body changed something or cost a guess")
	}
}
