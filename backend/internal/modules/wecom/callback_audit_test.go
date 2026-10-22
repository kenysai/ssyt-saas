package wecom

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/gin-gonic/gin"
)

type auditSink struct {
	mu  sync.Mutex
	evs []audit.Event
}

func (s *auditSink) Write(_ context.Context, evs []audit.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evs = append(s.evs, evs...)
	return nil
}

// newAuditedRouter is newTestRouter behind the audit middleware, as in the application.
func newAuditedRouter(t *testing.T) (r *gin.Engine, c *CallbackCrypto, fa *fakeApprovals, newEvents, allEvents func() []audit.Event) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c = newTestCrypto(t)
	fa, fc := &fakeApprovals{}, &fakeContacts{}
	sink := &auditSink{}
	rec := audit.NewRecorder(sink, audit.Config{}, nil)
	t.Cleanup(func() { rec.Close(context.Background()) })
	r = gin.New()
	r.Use(audit.Middleware(rec, nil, audit.Options{}))
	testCallbackHandler(c, fa, fc).RegisterPublicRoutes(r.Group("/api"))
	// newEvents flushes and returns what was recorded since the last call
	seen := 0
	newEvents = func() []audit.Event {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := rec.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		sink.mu.Lock()
		defer sink.mu.Unlock()
		out := append([]audit.Event(nil), sink.evs[seen:]...)
		seen = len(sink.evs)
		return out
	}
	allEvents = func() []audit.Event {
		sink.mu.Lock()
		defer sink.mu.Unlock()
		return append([]audit.Event(nil), sink.evs...)
	}
	return r, c, fa, newEvents, allEvents
}

// What a callback changed and every delivery that failed is in the audit trail; deliveries that changed nothing
// are not. The encrypted payload and the signature are never stored.
func TestCallbackHandler_AuditsChangesAndFailures(t *testing.T) {
	r, c, fa, newEvents, allEvents := newAuditedRouter(t)
	ev := func(body string) string {
		return `<xml><ToUserName>x</ToUserName><CreateTime>1</CreateTime><MsgType><![CDATA[event]]></MsgType>` + body + `</xml>`
	}
	one := func(what string) audit.Event {
		t.Helper()
		evs := newEvents()
		if len(evs) != 1 {
			t.Fatalf("%s: want one audit event, got %d: %+v", what, len(evs), evs)
		}
		e := evs[0]
		if e.Route != "/api/wecom/callback" || e.Action != "callback" || e.Resource != "wecom/callback" || e.UserID != "" {
			t.Errorf("%s: %+v", what, e)
		}
		return e
	}
	none := func(what string) {
		t.Helper()
		if evs := newEvents(); len(evs) != 0 {
			t.Errorf("%s changed nothing and is not recorded, got %+v", what, evs)
		}
	}

	// an approval status that was applied
	postEvent(t, r, c, approvalEventXML, testCorpID, false)
	if e := one("approval applied"); e.Outcome != audit.OutcomeSuccess || e.Category != audit.CategoryWrite ||
		e.Details["event"] != "sys_approval_change" || e.Details["sp_no"] == nil || e.Details["sp_status"] != 2 { // long digit runs are masked like everywhere
		t.Errorf("approval applied: %+v", e)
	}

	// a staged contact change
	postEvent(t, r, c, ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[create_user]]></ChangeType><UserID><![CDATA[lisi]]></UserID>`), testCorpID, false)
	if e := one("contact staged"); e.Outcome != audit.OutcomeSuccess || e.Details["change_type"] != "create_user" || e.Details["wecom_user_id"] != "lisi" {
		t.Errorf("contact staged: %+v", e)
	}
	postEvent(t, r, c, ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[update_party]]></ChangeType><Id>5</Id>`), testCorpID, false)
	if e := one("department staged"); e.Details["change_type"] != "update_party" || e.Details["party_id"] != 5 {
		t.Errorf("department staged: %+v", e)
	}

	// no-ops: an approval this system did not start, an unmapped status, a change that is not staged, other events
	fa.err = ErrApprovalNotFound
	postEvent(t, r, c, approvalEventXML, testCorpID, false)
	none("an untracked approval")
	fa.err = fmt.Errorf("%w: 9", ErrUnknownApprovalStatus)
	postEvent(t, r, c, approvalEventXML, testCorpID, false)
	none("an unmapped approval status")
	fa.err = nil
	postEvent(t, r, c, ev(`<Event><![CDATA[change_contact]]></Event><ChangeType><![CDATA[delete_user]]></ChangeType><UserID><![CDATA[wangwu]]></UserID>`), testCorpID, false)
	none("a deletion (not staged)")
	postEvent(t, r, c, ev(`<Event><![CDATA[enter_agent]]></Event>`), testCorpID, false)
	none("an ignored event")
	postEvent(t, r, c, `<xml><MsgType><![CDATA[text]]></MsgType><Content>hi</Content></xml>`, testCorpID, false)
	none("a message")

	// failures
	fa.err = errors.New("db down")
	if w := postEvent(t, r, c, approvalEventXML, testCorpID, false); w.Code != 500 {
		t.Fatalf("want 500, got %d", w.Code)
	}
	if e := one("handling failed"); e.Outcome != audit.OutcomeError || e.Status != 500 || e.Details["event"] != "sys_approval_change" {
		t.Errorf("handling failed: %+v", e)
	}
	fa.err = nil
	postEvent(t, r, c, approvalEventXML, testCorpID, true)
	if e := one("forged"); e.Outcome != audit.OutcomeDenied || e.Status != 403 {
		t.Errorf("forged: %+v", e)
	}

	// nothing secret was stored in any of them
	enc := encryptForTest(t, c, []byte(approvalEventXML), testCorpID)
	sig := c.Signature("1700000000", "nonce", enc)
	for _, e := range allEvents() {
		text := fmt.Sprintf("%+v", e)
		if strings.Contains(text, enc[:24]) || strings.Contains(text, sig) || strings.Contains(e.Query, "nonce=nonce") {
			t.Errorf("the payload, the signature or the nonce is stored: %s", text)
		}
	}
}
