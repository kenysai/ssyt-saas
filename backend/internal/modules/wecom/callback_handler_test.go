package wecom

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakeApprovals struct {
	calls []ApprovalCallbackRequest
	err   error
}

func (f *fakeApprovals) HandleCallback(_ context.Context, req *ApprovalCallbackRequest) error {
	f.calls = append(f.calls, *req)
	return f.err
}

type fakeContacts struct {
	depts []string
	users []string
}

func (f *fakeContacts) HandleDepartmentCallback(_ context.Context, id int, ct string) error {
	f.depts = append(f.depts, fmt.Sprintf("%d:%s", id, ct))
	return nil
}

func (f *fakeContacts) HandleEmployeeCallback(_ context.Context, uid string, ct string) error {
	f.users = append(f.users, uid+":"+ct)
	return nil
}

// testCallbackHandler is the handler with its clock at the timestamp the tests sign their deliveries with.
func testCallbackHandler(c *CallbackCrypto, fa approvalCallbackProcessor, fc contactChangeProcessor) *CallbackHandler {
	h := NewCallbackHandler(c, fa, fc)
	h.now = func() time.Time { return time.Unix(1700000000, 0) }
	return h
}

func newTestRouter(t *testing.T) (*gin.Engine, *CallbackCrypto, *fakeApprovals, *fakeContacts) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c := newTestCrypto(t)
	fa, fc := &fakeApprovals{}, &fakeContacts{}
	r := gin.New()
	testCallbackHandler(c, fa, fc).RegisterPublicRoutes(r.Group("/api"))
	return r, c, fa, fc
}

func TestCallbackHandler_VerifyURL(t *testing.T) {
	r, c, _, _ := newTestRouter(t)
	enc := encryptForTest(t, c, []byte("echo-123"), testCorpID)

	q := url.Values{}
	q.Set("msg_signature", c.Signature("1", "2", enc))
	q.Set("timestamp", "1")
	q.Set("nonce", "2")
	q.Set("echostr", enc)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/wecom/callback?"+q.Encode(), nil))
	if w.Code != http.StatusOK || w.Body.String() != "echo-123" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}

	q.Set("msg_signature", strings.Repeat("0", 40))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/wecom/callback?"+q.Encode(), nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("bad signature: got %d", w.Code)
	}
}

func postEvent(t *testing.T, r *gin.Engine, c *CallbackCrypto, inner, receiveID string, tamper bool) *httptest.ResponseRecorder {
	t.Helper()
	enc := encryptForTest(t, c, []byte(inner), receiveID)
	sig := c.Signature("1700000000", "nonce", enc)
	if tamper {
		sig = strings.Repeat("a", 40)
	}
	body := "<xml><ToUserName><![CDATA[" + testCorpID + "]]></ToUserName><AgentID><![CDATA[1]]></AgentID><Encrypt><![CDATA[" + enc + "]]></Encrypt></xml>"
	target := "/api/wecom/callback?msg_signature=" + sig + "&timestamp=1700000000&nonce=nonce"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, target, strings.NewReader(body)))
	return w
}

const approvalEventXML = `<xml><ToUserName><![CDATA[wx5823bf96d3bd56c7]]></ToUserName><FromUserName><![CDATA[sys]]></FromUserName><CreateTime>1700000000</CreateTime><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[sys_approval_change]]></Event><AgentID>3010040</AgentID><ApprovalInfo><SpNo>202310220001</SpNo><SpName><![CDATA[offer]]></SpName><SpStatus>2</SpStatus><StatuChangeEvent>2</StatuChangeEvent></ApprovalInfo></xml>`

func TestCallbackHandler_ApprovalEvent(t *testing.T) {
	r, c, fa, _ := newTestRouter(t)
	w := postEvent(t, r, c, approvalEventXML, testCorpID, false)
	if w.Code != http.StatusOK || w.Body.String() != "success" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if len(fa.calls) != 1 || fa.calls[0].SpNo != "202310220001" || fa.calls[0].SpStatus != 2 || fa.calls[0].Timestamp != 1700000000 {
		t.Fatalf("unexpected calls: %+v", fa.calls)
	}
}

func TestCallbackHandler_RejectsForgedAndForeign(t *testing.T) {
	r, c, fa, _ := newTestRouter(t)
	if w := postEvent(t, r, c, approvalEventXML, testCorpID, true); w.Code != http.StatusForbidden {
		t.Errorf("bad signature: got %d", w.Code)
	}
	if w := postEvent(t, r, c, approvalEventXML, "ww-other-corp", false); w.Code != http.StatusForbidden {
		t.Errorf("corp mismatch: got %d", w.Code)
	}
	if len(fa.calls) != 0 {
		t.Fatalf("handler must not be called, got %+v", fa.calls)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/wecom/callback", strings.NewReader("not xml")))
	if w.Code != http.StatusBadRequest {
		t.Errorf("bad body: got %d", w.Code)
	}
}

func TestCallbackHandler_BodyTooLarge(t *testing.T) {
	r, _, _, _ := newTestRouter(t)
	big := "<xml><Encrypt>" + strings.Repeat("A", callbackMaxBodyBytes+1) + "</Encrypt></xml>"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/wecom/callback", strings.NewReader(big)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d", w.Code)
	}
}

func TestCallbackHandler_ApprovalErrors(t *testing.T) {
	r, c, fa, _ := newTestRouter(t)

	for _, err := range []error{ErrApprovalNotFound, fmt.Errorf("%w: 6", ErrUnknownApprovalStatus)} {
		fa.err = err
		if w := postEvent(t, r, c, approvalEventXML, testCorpID, false); w.Code != http.StatusOK {
			t.Errorf("%v: want 200 ack, got %d", err, w.Code)
		}
	}

	fa.err = errors.New("db down")
	if w := postEvent(t, r, c, approvalEventXML, testCorpID, false); w.Code != http.StatusInternalServerError {
		t.Errorf("internal error: want 500 so WeCom retries, got %d", w.Code)
	}
}

func TestCallbackHandler_ContactAndUnknownEvents(t *testing.T) {
	r, c, fa, fc := newTestRouter(t)
	ev := func(body string) string {
		return `<xml><ToUserName>x</ToUserName><CreateTime>1</CreateTime><MsgType><![CDATA[event]]></MsgType>` + body + `</xml>`
	}
	inputs := []string{
		ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[create_party]]></ChangeType><Id>5</Id>`),
		ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[update_user]]></ChangeType><UserID><![CDATA[zhangsan]]></UserID><NewUserID><![CDATA[zhangsan2]]></NewUserID>`),
		ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[create_user]]></ChangeType><UserID><![CDATA[lisi]]></UserID>`),
		ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[delete_user]]></ChangeType><UserID><![CDATA[wangwu]]></UserID>`),
		ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[delete_party]]></ChangeType><Id>7</Id>`),
		ev(`<Event><![CDATA[enter_agent]]></Event>`),
		`<xml><MsgType><![CDATA[text]]></MsgType><Content>hi</Content></xml>`,
	}
	for _, in := range inputs {
		if w := postEvent(t, r, c, in, testCorpID, false); w.Code != http.StatusOK || w.Body.String() != "success" {
			t.Fatalf("%s: got %d %q", in, w.Code, w.Body.String())
		}
	}
	if strings.Join(fc.depts, ",") != "5:create" {
		t.Errorf("depts: %v", fc.depts)
	}
	if strings.Join(fc.users, ",") != "zhangsan2:update,lisi:create" {
		t.Errorf("users: %v", fc.users)
	}
	if len(fa.calls) != 0 {
		t.Errorf("approvals: %v", fa.calls)
	}
}

// The contact change caused by this system's own push is acknowledged without being staged as an inbound review item.
func TestCallbackHandler_PushEchoIsAcknowledgedWithoutStaging(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c := newTestCrypto(t)
	fa, fc := &fakeApprovals{}, &fakeContacts{}
	echo := NewPushEcho()
	echo.Remember("lisi")
	r := gin.New()
	testCallbackHandler(c, fa, fc).WithPushEcho(echo).RegisterPublicRoutes(r.Group("/api"))

	ev := func(body string) string {
		return `<xml><ToUserName>x</ToUserName><CreateTime>1</CreateTime><MsgType><![CDATA[event]]></MsgType>` + body + `</xml>`
	}
	for _, uid := range []string{"lisi", "wangwu"} {
		inner := ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[update_user]]></ChangeType><UserID><![CDATA[` + uid + `]]></UserID>`)
		if w := postEvent(t, r, c, inner, testCorpID, false); w.Code != http.StatusOK || w.Body.String() != "success" {
			t.Fatalf("%s: got %d %q", uid, w.Code, w.Body.String())
		}
	}
	if strings.Join(fc.users, ",") != "wangwu:update" {
		t.Fatalf("staged %v, want only the member this system did not write", fc.users)
	}
}
