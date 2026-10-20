package audit

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ActorResolver reads the authenticated identity from the gin context. It is injected by the router so this
// package does not import the auth module (auth imports this package to annotate sign-ins).
type ActorResolver func(c *gin.Context) Actor

// Options configures the middleware.
type Options struct {
	// SkipReads turns off recording of successful and failed reads (AUDIT_LOG_READS=false). Refused requests,
	// writes, sign-ins and exports are always recorded.
	SkipReads bool
}

const requestIDHeader = "X-Request-ID"

// Middleware records one event per request after the handler chain has run. It reads no request body and wraps
// no writer, so streaming, downloads and large uploads are unaffected. Mount it after Recovery and before
// authentication, so it sees the 401s and 403s that authentication produces.
func Middleware(rec *Recorder, resolve ActorResolver, opt Options) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		st := &state{}
		c.Set(stateKey, st)
		rid := newRequestID()
		c.Header(requestIDHeader, rid)

		completed := false
		defer func() {
			if completed {
				return
			}
			// A handler panicked; Recovery (outside us) writes the 500. Record it and let the panic go on.
			emit(c, rec, resolve, opt, st, rid, start, true)
		}()
		c.Next()
		completed = true
		emit(c, rec, resolve, opt, st, rid, start, false)
	}
}

func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func outcomeFor(status int, panicked bool) string {
	switch {
	case panicked || status >= 500:
		return OutcomeError
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return OutcomeDenied
	case status >= 400:
		return OutcomeFailure
	}
	return OutcomeSuccess
}

func emit(c *gin.Context, rec *Recorder, resolve ActorResolver, opt Options, st *state, rid string, start time.Time, panicked bool) {
	if rec == nil || c.Request.Method == http.MethodOptions {
		return
	}
	route := c.FullPath()
	if route == "" { // no route matched: scanners must not be able to fill the table
		return
	}
	rule := Classify(c.Request.Method, route)
	if rule.Never {
		return
	}
	status := c.Writer.Status()
	if panicked {
		status = http.StatusInternalServerError
	}
	outcome := outcomeFor(status, panicked)
	if rule.Skip && outcome != OutcomeDenied {
		return
	}
	if rule.QuietSuccess && outcome == OutcomeSuccess && st.summary == "" && len(st.details) == 0 {
		return // delivered, but nothing changed
	}

	var actor Actor
	if resolve != nil {
		actor = resolve(c)
	}
	if st.actor != nil {
		actor = *st.actor
	}

	action := rule.Action
	if rule.Category == CategoryAuth && outcome != OutcomeSuccess {
		if outcome == OutcomeDenied {
			outcome = OutcomeFailure // a refused sign-in is a failed attempt, not an authorization refusal
		}
		// A sign-in that ended in a server error signed nobody in either (its outcome keeps saying "error").
		if rule.FailAction != "" {
			action = rule.FailAction
		}
	}
	if rule.Category == CategoryRead {
		if actor.UserID == "" && outcome == OutcomeSuccess {
			return // a public page, not a user's query
		}
		if opt.SkipReads && outcome != OutcomeDenied {
			return
		}
	}

	path, resourceID := RedactPath(route, c.Params)
	details := RedactDetails(st.details)
	if n := c.Writer.Size(); n > 0 {
		if details == nil {
			details = map[string]any{}
		}
		details["bytes"] = n
	}
	summary := st.summary
	if status == http.StatusTooManyRequests && summary == "" {
		summary = "rate limited"
	}

	ev := Event{
		OccurredAt:  start,
		Category:    rule.Category,
		Action:      action,
		Outcome:     outcome,
		UserID:      clean(actor.UserID, 100),
		UserName:    clean(actor.Name, 100),
		EmployeeID:  actor.EmployeeID,
		Roles:       cleanAll(actor.Roles, 50),
		DataScope:   clean(actor.DataScope, 12),
		IP:          c.ClientIP(),
		UserAgent:   clean(c.Request.UserAgent(), 255),
		RequestID:   rid,
		Method:      c.Request.Method,
		Route:       clean(route, 200),
		Path:        path,
		Query:       RedactQuery(c.Request.URL.RawQuery),
		Resource:    clean(rule.Resource, 100),
		ResourceID:  resourceID,
		Status:      status,
		DurationMS:  int(time.Since(start).Milliseconds()),
		RepeatCount: 1,
		Summary:     clean(summary, 300),
		Details:     details,
		Authentic:   st.authentic,
	}

	sync := !panicked && !rule.Async && (rule.Sync || rule.Category == CategoryAuth ||
		rule.Category == CategorySecurity || rule.Category == CategoryExport)
	if sync {
		rec.RecordSync(ev)
	} else {
		rec.Record(ev)
	}
}

func cleanAll(in []string, max int) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = clean(s, max)
	}
	return out
}
