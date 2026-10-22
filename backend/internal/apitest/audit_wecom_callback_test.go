//go:build integration

package apitest

import (
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func approvalEvent(spNo, status string) string {
	return `<xml><ToUserName><![CDATA[test-corp]]></ToUserName><CreateTime>1700000000</CreateTime><MsgType><![CDATA[event]]></MsgType>` +
		`<Event><![CDATA[sys_approval_change]]></Event><ApprovalInfo><SpNo>` + spNo + `</SpNo><SpStatus>` + status + `</SpStatus></ApprovalInfo></xml>`
}

func postCallback(t *testing.T, env *testutil.Env, inner string, forged bool) *testutil.Resp {
	t.Helper()
	path, body := env.WeComCallback(t, inner, forged)
	return env.DoRaw(t, testutil.Anonymous, "POST", path, "text/xml", body)
}

// The WeCom callback changes data with nobody signed in: what it changed and every delivery that failed is in the
// audit trail, deliveries that changed nothing are not, and the encrypted payload and the signature never are.
func TestAuditWeComCallback(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO approval_instances (business_type, business_id, wecom_instance_id, approval_status, title)
		VALUES ('offer', 1, 'SPAUDIT1', 'pending', 'offer')`)

	// applied: the approval is rejected in WeCom
	want(t, postCallback(t, env, approvalEvent("SPAUDIT1", "3"), false), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM approval_instances WHERE wecom_instance_id = 'SPAUDIT1' AND approval_status = 'rejected'`); n != 1 {
		t.Fatal("the callback did not apply the status")
	}
	// no-ops: an approval this system did not start, an event it ignores
	want(t, postCallback(t, env, approvalEvent("SPOTHER", "2"), false), 200)
	want(t, postCallback(t, env, `<xml><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[enter_agent]]></Event></xml>`, false), 200)
	// failures: a forged delivery, and a contact change WeCom cannot be asked about (the fake has no user/get)
	want(t, postCallback(t, env, approvalEvent("SPAUDIT1", "2"), true), 403)
	want(t, postCallback(t, env, `<xml><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[change_contact]]></Event>`+
		`<ChangeType><![CDATA[update_user]]></ChangeType><UserID><![CDATA[wx-zhang]]></UserID></xml>`, false), 500)
	// a URL verification that fails
	want(t, env.Do(t, testutil.Anonymous, "GET", "/api/wecom/callback?msg_signature=x&timestamp=1&nonce=n&echostr=bad", nil), 403)

	rows := auditRows(t, env, "route = '/api/wecom/callback'")
	got := map[string]auditRow{}
	for _, r := range rows {
		got[r.Method+" "+r.Outcome] = r
	}
	if len(rows) != 4 {
		t.Fatalf("want the change, the forged delivery, the failure and the failed verification, got %d: %+v", len(rows), rows)
	}
	if r := got["POST success"]; r.Category != "write" || r.Action != "callback" || r.Resource != "wecom/callback" || r.UserID != nil ||
		r.Details["event"] != "sys_approval_change" || r.Details["sp_status"] != float64(3) || s(r.Summary) != "wecom sys_approval_change" {
		t.Errorf("applied change: %+v", r)
	}
	if r := got["POST denied"]; r.Status != 403 || r.Action != "callback" {
		t.Errorf("forged delivery: %+v", r)
	}
	if r := got["POST error"]; r.Status != 500 || r.Details["change_type"] != "update_user" || r.Details["wecom_user_id"] != "wx-zhang" {
		t.Errorf("failed delivery: %+v", r)
	}
	if r := got["GET denied"]; r.Action != "verify" || r.Resource != "wecom/callback" {
		t.Errorf("failed verification: %+v", r)
	}
	path, body := env.WeComCallback(t, approvalEvent("SPAUDIT1", "3"), false)
	sig := strings.TrimPrefix(strings.SplitN(path, "&", 2)[0], "/api/wecom/callback?msg_signature=")
	enc := string(body)[strings.Index(string(body), "<Encrypt><![CDATA[")+len("<Encrypt><![CDATA[") : strings.Index(string(body), "]]></Encrypt>")]
	for _, r := range rows {
		if strings.Contains(r.Text, sig) || strings.Contains(r.Text, enc[:24]) || strings.Contains(r.Text, "test-nonce") || strings.Contains(r.Text, "echostr=bad") {
			t.Errorf("the signature, nonce or encrypted payload is stored: %s", r.Text)
		}
	}
}

// Two different deliveries that fail within the merge window are two rows, each with what it was about: a delivery
// with a valid signature comes from WeCom, so it is not merged like the failures of anonymous requests (it was: the
// second one only raised the first row's repeat count and its details were lost). Forged deliveries are still merged.
func TestAuditWeComCallbackKeepsEveryFailedDelivery(t *testing.T) {
	env := testutil.New(t)
	contact := func(uid string) string {
		return `<xml><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[change_contact]]></Event>` +
			`<ChangeType><![CDATA[update_user]]></ChangeType><UserID><![CDATA[` + uid + `]]></UserID></xml>`
	}
	want(t, postCallback(t, env, contact("wx-first"), false), 500)
	want(t, postCallback(t, env, contact("wx-second"), false), 500)
	want(t, postCallback(t, env, contact("wx-second"), false), 500) // WeCom retries a delivery: each try is a row
	for i := 0; i < 3; i++ {
		want(t, postCallback(t, env, approvalEvent("SPFORGED", "2"), true), 403)
	}

	failed := auditRows(t, env, "route = '/api/wecom/callback' AND outcome = 'error'")
	var users []string
	for _, r := range failed {
		if r.RepeatCount != 1 {
			t.Errorf("a failed delivery was merged: %+v", r)
		}
		users = append(users, r.Details["wecom_user_id"].(string))
	}
	if strings.Join(users, ",") != "wx-first,wx-second,wx-second" {
		t.Fatalf("failed deliveries recorded: %v", users)
	}
	forged := auditRows(t, env, "route = '/api/wecom/callback' AND outcome = 'denied'")
	total := 0
	for _, r := range forged {
		total += r.RepeatCount
	}
	if total != 3 || len(forged) > 3 {
		t.Fatalf("forged deliveries: %d rows counting %d", len(forged), total)
	}
}

// A delivery that was signed by WeCom is accepted once: sending the same request again (a copy that was captured) is
// refused 403 and changes nothing, and so does a delivery whose timestamp is outside the window, however well signed.
// The refused ones are anonymous failures, merged and bounded in the audit trail: they cannot fill it.
func TestWeComCallbackReplayIsRefused(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO approval_instances (business_type, business_id, wecom_instance_id, approval_status, title)
		VALUES ('offer', 1, 'SPREPLAY', 'pending', 'offer')`)
	path, body := env.WeComCallback(t, approvalEvent("SPREPLAY", "3"), false)
	want(t, env.DoRaw(t, testutil.Anonymous, "POST", path, "text/xml", body), 200)
	env.Exec(t, `UPDATE approval_instances SET approval_status = 'pending' WHERE wecom_instance_id = 'SPREPLAY'`)
	for i := 0; i < 30; i++ {
		wantErr(t, env.DoRaw(t, testutil.Anonymous, "POST", path, "text/xml", body), 403, "WECOM_CALLBACK_REJECTED")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM approval_instances WHERE wecom_instance_id = 'SPREPLAY' AND approval_status = 'pending'`); n != 1 {
		t.Fatal("a replayed delivery changed the approval again")
	}
	env.AuditFlush(t)
	if n := len(auditRows(t, env, "route = '/api/wecom/callback'")); n > 3 {
		t.Fatalf("%d audit rows for one accepted delivery and 30 replays: the trail can be filled", n)
	}

	for _, off := range []time.Duration{-time.Hour, time.Hour} {
		p, b := env.WeComCallbackAt(t, approvalEvent("SPREPLAY", "3"), false, time.Now().Add(off))
		wantErr(t, env.DoRaw(t, testutil.Anonymous, "POST", p, "text/xml", b), 403, "WECOM_CALLBACK_REJECTED")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM approval_instances WHERE wecom_instance_id = 'SPREPLAY' AND approval_status = 'pending'`); n != 1 {
		t.Fatal("a delivery outside the window changed the approval")
	}

	// a delivery that failed is not remembered: WeCom's retry of it is handled
	p, b := env.WeComCallback(t, `<xml><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[change_contact]]></Event>`+
		`<ChangeType><![CDATA[update_user]]></ChangeType><UserID><![CDATA[wx-zhang]]></UserID></xml>`, false)
	wantErr(t, env.DoRaw(t, testutil.Anonymous, "POST", p, "text/xml", b), 500, "INTERNAL_ERROR")
	wantErr(t, env.DoRaw(t, testutil.Anonymous, "POST", p, "text/xml", b), 500, "INTERNAL_ERROR")
}
