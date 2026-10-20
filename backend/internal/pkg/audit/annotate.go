package audit

import "github.com/gin-gonic/gin"

const stateKey = "audit.state"

// state is what handlers add to the event of the request they are serving.
type state struct {
	actor     *Actor
	summary   string
	details   map[string]any
	authentic bool
}

func stateOf(c *gin.Context) *state {
	if v, ok := c.Get(stateKey); ok {
		if st, ok := v.(*state); ok {
			return st
		}
	}
	return nil
}

// SetActor tells the audit middleware who the request belongs to, for requests that are not authenticated by
// RequireAuth (the sign-in endpoints: the handler is the first to know the user). No-op without the middleware.
func SetActor(c *gin.Context, a Actor) {
	if st := stateOf(c); st != nil {
		st.actor = &a
	}
}

// Authentic says the request comes from a party that proved who it is without a user session (a WeCom callback
// whose signature is valid). Its failures are then recorded one row each, with their details, instead of being
// merged and bounded per address like the failures of anonymous requests, which anyone can produce.
func Authentic(c *gin.Context) {
	if st := stateOf(c); st != nil {
		st.authentic = true
	}
}

// SetSummary adds a short human-readable line to the event. Never put personal data of employees or candidates in it.
func SetSummary(c *gin.Context, s string) {
	if st := stateOf(c); st != nil {
		st.summary = s
	}
}

// Detail adds one key to the event's details. Only strings, booleans, numbers and string slices are kept, values
// are cut, and keys that look like secrets (password, token, resume, ...) are replaced by [redacted].
func Detail(c *gin.Context, key string, value any) {
	if st := stateOf(c); st != nil {
		if st.details == nil {
			st.details = map[string]any{}
		}
		st.details[key] = value
	}
}
