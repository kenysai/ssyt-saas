//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const codeCandidateUnavailable = "RECRUIT_OFFER_CANDIDATE_UNAVAILABLE"

// poolBySQL puts a candidate into the talent pool the way MoveToPool leaves it, without the API (the API refuses
// while an offer is out, and rows of that shape can still exist from before).
func poolBySQL(t *testing.T, env *testutil.Env, cand int) {
	t.Helper()
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', job_id = NULL, reserve_reason = 'later', reserve_tags = '[]',
		reserved_at = now(), reserved_by_user_id = 't-rec-a' WHERE id = $1`, cand)
}

// A candidate in the talent pool cannot have an offer decided: the decision would write a pipeline status into
// the pool, where nobody sees it.
func TestOfferPoolCandidateRefusesDecisions(t *testing.T) {
	env := testutil.New(t)
	cand, oid, token := linkedOffer(t, env, phoneA)
	poolBySQL(t, env, cand)
	before := len(events(t, env, cand))
	status := cstr(t, env, cand, "current_status")

	sig := signaturePNG(t)
	wantErr(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": sig}), 409, codeCandidateUnavailable)
	wantErr(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "reason": "no"}), 409, codeCandidateUnavailable)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/accept"), nil), 409, codeCandidateUnavailable)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/reject"), map[string]any{"move_to_rejected": true, "reason": "x"}), 409, codeCandidateUnavailable)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/reject"), map[string]any{}), 409, codeCandidateUnavailable)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/generate-link"), nil), 409, codeCandidateUnavailable)

	if offerStr(t, env, oid, "status") != "已发出" || offerStr(t, env, oid, "signature_data") != "" || cstr(t, env, cand, "current_status") != status ||
		len(events(t, env, cand)) != before || attempts(t, env, oid) != 0 {
		t.Fatal("a refused decision wrote something")
	}
	// reading through the link and withdrawing stay possible
	want(t, pub(t, env, "POST", linkPath(token, "/detail"), map[string]any{"phone4": "1234"}), 200)
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 200)
}

// A wrong digit on a pooled candidate's link is still a wrong digit: the answer about the candidate's state is
// only given to someone who proved who they are.
func TestOfferPoolCandidateDoesNotAnswerBeforeDigits(t *testing.T) {
	env := testutil.New(t)
	cand, _, token := linkedOffer(t, env, phoneA)
	poolBySQL(t, env, cand)
	wantErr(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "0000"}), 403, "RECRUIT_OFFER_PHONE_MISMATCH")
}

// Moving a candidate to the pool while an offer is out is refused; with only drafts (or finished offers) it works.
func TestToPoolRefusedWhileOfferIsOut(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Has Offer", phoneA, nil)
	oid := sentOffer(t, env, recA, cand)
	wantErr(t, env.Do(t, recA, "POST", cpath(cand, "/to-pool"), map[string]any{"reason": "later"}), 409, "RECRUIT_POOL_HAS_OPEN_OFFER")
	if cstr(t, env, cand, "candidate_scope") != "pipeline" {
		t.Fatal("the candidate moved")
	}
	want(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 200)
	draftOffer(t, env, recA, cand, nil)
	want(t, env.Do(t, recA, "POST", cpath(cand, "/to-pool"), map[string]any{"reason": "later"}), 200)
}

// An offer decided after the candidate was set to 已入职 or 淘汰 by hand records the decision on the offer and the
// timeline, and leaves the candidate's own status, reason and who rejected alone.
func TestOfferDecisionDoesNotMoveFinishedCandidate(t *testing.T) {
	for _, st := range []string{"已入职", "淘汰"} {
		prep := func(t *testing.T, env *testutil.Env) (cand, oid int, token string) {
			cand, oid, token = linkedOffer(t, env, phoneA)
			if st == "淘汰" {
				env.Exec(t, `UPDATE candidates SET current_status = '淘汰', rejection_reason = 'salary', rejection_note = 'n1',
					rejected_at = now(), rejected_by_user_id = 't-rec-b' WHERE id = $1`, cand)
			} else {
				env.Exec(t, `UPDATE candidates SET current_status = '已入职' WHERE id = $1`, cand)
			}
			return
		}
		unmoved := func(t *testing.T, env *testutil.Env, cand int, evs [][5]string, wantType string) {
			t.Helper()
			if cstr(t, env, cand, "current_status") != st {
				t.Fatalf("%s: the candidate moved to %s", st, cstr(t, env, cand, "current_status"))
			}
			if st == "淘汰" && (cstr(t, env, cand, "rejection_reason") != "salary" || cstr(t, env, cand, "rejection_note") != "n1" || cstr(t, env, cand, "rejected_by_user_id") != "t-rec-b") {
				t.Fatalf("%s: the reason was overwritten", st)
			}
			last := evs[len(evs)-1]
			if last[0] != wantType || last[2] != "" || last[3] != "" {
				t.Fatalf("%s: want one %s event without a move, got %v", st, wantType, last)
			}
			for _, e := range evs {
				if e[0] == "状态变更" {
					t.Fatalf("%s: an extra 状态变更 event: %v", st, evs)
				}
			}
		}
		t.Run(st+"/link accept", func(t *testing.T) {
			env := testutil.New(t)
			cand, oid, token := prep(t, env)
			want(t, pub(t, env, "POST", linkPath(token, "/accept"), map[string]any{"phone4": "1234", "signature_data": signaturePNG(t)}), 200)
			if offerStr(t, env, oid, "status") != "已接受" {
				t.Fatal("the offer must record the acceptance")
			}
			unmoved(t, env, cand, events(t, env, cand), "Offer已接受")
		})
		t.Run(st+"/link decline", func(t *testing.T) {
			env := testutil.New(t)
			cand, oid, token := prep(t, env)
			want(t, pub(t, env, "POST", linkPath(token, "/decline"), map[string]any{"phone4": "1234", "reason": "other offer"}), 200)
			if offerStr(t, env, oid, "status") != "已拒绝" {
				t.Fatal("the offer must record the decline")
			}
			unmoved(t, env, cand, events(t, env, cand), "Offer已拒绝")
		})
		t.Run(st+"/HR accept", func(t *testing.T) {
			env := testutil.New(t)
			cand, oid, _ := prep(t, env)
			want(t, env.Do(t, recA, "POST", opath(cand, oid, "/accept"), nil), 200)
			if offerStr(t, env, oid, "status") != "已接受" {
				t.Fatal("the offer must record the acceptance")
			}
			unmoved(t, env, cand, events(t, env, cand), "Offer已接受")
		})
		t.Run(st+"/HR reject without move", func(t *testing.T) {
			env := testutil.New(t)
			cand, oid, _ := prep(t, env)
			want(t, env.Do(t, recA, "POST", opath(cand, oid, "/reject"), map[string]any{"reason": "x"}), 200)
			unmoved(t, env, cand, events(t, env, cand), "Offer已拒绝")
		})
	}
}

// A draft written before the candidate went to the pool cannot be sent from there.
func TestOfferSendRefusedForPoolCandidate(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Draft Pooled", phoneA, nil)
	oid := draftOffer(t, env, recA, cand, nil)
	want(t, env.Do(t, recA, "POST", cpath(cand, "/to-pool"), map[string]any{"reason": "later"}), 200)
	wantErr(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 409, codeCandidateUnavailable)
	if offerStr(t, env, oid, "status") != "草稿" {
		t.Fatal("the draft was sent")
	}
}

// ---------------------------------------------------------------- what an offer may say

// A letter with no usable salary prints "—": a draft may be saved without one, a sent offer must have one.
func TestOfferSendNeedsASalary(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "No Salary", phoneA, nil)
	for name, extra := range map[string]map[string]any{"zero": {"salary_value": 0}, "none": {"salary_value": nil}} {
		oid := draftOffer(t, env, recA, cand, extra)
		r := env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil)
		wantErr(t, r, 400, "RECRUIT_FIELD_INVALID")
		if errDetails(t, r)["field"] != "salary_value" || offerStr(t, env, oid, "status") != "草稿" {
			t.Fatalf("%s: %s", name, r)
		}
		want(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"salary_value": 1}), 200)
		want(t, env.Do(t, recA, "POST", opath(cand, oid, "/send"), nil), 200)
		want(t, env.Do(t, recA, "POST", opath(cand, oid, "/withdraw"), nil), 200)
	}
}

// A report-to date outside 2000-2100 is a typing mistake (a zero date would read as years overdue).
func TestOfferOnboardDateMustBeSane(t *testing.T) {
	env := testutil.New(t)
	cand := newCandidate(t, env, recA, "Dates", phoneA, nil)
	oid := draftOffer(t, env, recA, cand, nil)
	for _, d := range []string{"0001-01-01", "1999-12-31", "2101-01-01", "9999-12-31"} {
		r := env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"onboard_date": d})
		wantErr(t, r, 400, "RECRUIT_FIELD_INVALID")
		wantErr(t, env.Do(t, recA, "POST", offersPath(cand), map[string]any{"company_id": env.DefaultCompanyID(t), "onboard_date": d}), 400, "RECRUIT_FIELD_INVALID")
		if errDetails(t, r)["field"] != "onboard_date" || offerStr(t, env, oid, "onboard_date") != "" {
			t.Fatalf("%s: %s", d, r)
		}
	}
	for _, d := range []string{"2000-01-01", "2100-12-31"} {
		want(t, env.Do(t, recA, "PUT", opath(cand, oid, ""), map[string]any{"onboard_date": d}), 200)
	}
}

// ---------------------------------------------------------------- department scope

// A recruiter whose scope is a department (and who may make offers) sees the offers of the candidates their
// departments entered, and for everybody else's candidates gets "no such candidate" on every offer route and an
// overview that does not list them.
func TestOfferDepartmentScopeHidesOtherDepartmentsCandidates(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO roles (code, name, description, is_system, data_scope, recruit_data_scope)
		VALUES ('t_rec_dept_offer','t_rec_dept_offer','',false,'all','department')
		ON CONFLICT (code) DO UPDATE SET recruit_data_scope = 'department'`)
	env.Exec(t, `DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code = 't_rec_dept_offer')`)
	env.Exec(t, `INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.code = 't_rec_dept_offer' AND p.code IN ('recruit:view','recruit:edit','recruit:offer')`)
	mine := env.Department(t, "Mine", 0)
	other := env.Department(t, "Elsewhere", 0)
	me := env.CreateUser(t, "u-dept-offer", env.Employee(t, "Boss", mine), "t_rec_dept_offer")
	peer := env.CreateUser(t, "u-peer", env.Employee(t, "Peer", mine), "t_rec_own")
	stranger := env.CreateUser(t, "u-stranger", env.Employee(t, "Stranger", other), "t_rec_own")

	// what is in scope works
	inScope := newCandidate(t, env, peer, "In Scope", "13800000081", nil)
	oid := sentOffer(t, env, peer, inScope)
	want(t, env.Do(t, me, "GET", offersPath(inScope), nil), 200)
	want(t, env.Do(t, me, "POST", opath(inScope, oid, "/generate-link"), nil), 200)
	want(t, env.Do(t, me, "POST", opath(inScope, oid, "/accept"), nil), 200)
	draft := draftOffer(t, env, me, inScope, nil)
	want(t, env.Do(t, me, "POST", opath(inScope, draft, "/send"), nil), 200)

	// what is not: the candidate does not exist for me
	out := newCandidate(t, env, stranger, "Out Of Scope", "13800000082", nil)
	outSent := sentOffer(t, env, stranger, out)
	outDraft := draftOffer(t, env, stranger, out, nil)
	body := map[string]any{"company_id": env.DefaultCompanyID(t), "reason": "x"}
	for _, c := range []struct{ method, path string }{
		{"GET", offersPath(out)}, {"POST", offersPath(out)},
		{"PUT", opath(out, outDraft, "")}, {"DELETE", opath(out, outDraft, "")}, {"POST", opath(out, outDraft, "/send")},
		{"POST", opath(out, outSent, "/generate-link")}, {"POST", opath(out, outSent, "/accept")},
		{"POST", opath(out, outSent, "/reject")}, {"POST", opath(out, outSent, "/withdraw")},
	} {
		wantErr(t, env.Do(t, me, c.method, c.path, body), 404, "RECRUIT_CANDIDATE_NOT_FOUND")
	}
	if offerStr(t, env, outSent, "status") != "已发出" || offerStr(t, env, outDraft, "status") != "草稿" || offerCount(t, env, out) != 2 {
		t.Fatal("a refused request changed an offer of another department")
	}

	// the overview: only the candidate in scope who is waiting to onboard
	env.Exec(t, `UPDATE candidates SET current_status = '待入职' WHERE id = ANY($1)`, []int{inScope, out})
	acceptedOffer(t, env, out, "", "")
	p := getOverview(t, env, me, "")
	if p.TotalCount != 1 || p.Items[0]["candidate_id"] != float64(inScope) {
		t.Fatalf("the overview must list only the candidate of my department: %+v", p)
	}
}
