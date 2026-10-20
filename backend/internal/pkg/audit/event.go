// Package audit records who did what in the system: sign-ins, reads, writes, exports and refused requests.
//
// A gin middleware derives one event per request from the matched route (no request or response bodies are
// read, so streaming, downloads and uploads are untouched); handlers only annotate (who signed in, why a
// sign-in failed). Events are written asynchronously in batches, except security-relevant ones (auth,
// security, export) which are written before the response is released. See doc in the migration 000051.
package audit

import "time"

// Categories.
const (
	CategoryAuth     = "auth"
	CategorySecurity = "security"
	CategoryWrite    = "write"
	CategoryExport   = "export"
	CategoryRead     = "read"
)

// Outcomes.
const (
	OutcomeSuccess = "success" // 2xx, 3xx
	OutcomeFailure = "failure" // 4xx except 401/403 (and failed sign-ins)
	OutcomeDenied  = "denied"  // 401, 403
	OutcomeError   = "error"   // 5xx or a panic
)

// Actor is who made a request.
type Actor struct {
	UserID     string
	Name       string
	EmployeeID int
	Roles      []string
	DataScope  string
}

// Event is one audit row (table audit_events). Empty strings are stored as NULL.
type Event struct {
	OccurredAt  time.Time
	Category    string
	Action      string
	Outcome     string
	UserID      string
	UserName    string
	EmployeeID  int
	Roles       []string
	DataScope   string
	IP          string
	UserAgent   string
	RequestID   string
	Method      string
	Route       string
	Path        string
	Query       string
	Resource    string
	ResourceID  string
	Status      int
	DurationMS  int
	RepeatCount int
	Summary     string
	Details     map[string]any
	// Authentic: sent by a party that proved who it is without a user session (see audit.Authentic); not stored.
	Authentic bool `json:"-"`
}
