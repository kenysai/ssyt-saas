package audit

import (
	"strings"
	"sync"
)

// Rule says how a route is audited. It is derived from the route pattern (gin FullPath), so a new route is
// covered without registering it anywhere; overrides (overrides.go) only fix what the derivation gets wrong.
type Rule struct {
	Category string
	Action   string
	// FailAction replaces Action when the request failed (a sign-in that fails is "login_failed").
	FailAction string
	// Resource is the route's collection: the literal segments before the first :param, e.g. employees,
	// candidates/trash, wecom/sync/pending.
	Resource string
	// Skip marks reference-data and bootstrap reads that would only be noise; a refused request is still recorded.
	Skip bool
	// Never is for routes that are not audited at all (health checks).
	Never bool
	// QuietSuccess: a success is recorded only when the handler annotated it (SetSummary or Detail: it changed
	// something); failures and refusals always are. For deliveries that are mostly no-ops (the WeCom callback).
	QuietSuccess bool
	// Sync forces a synchronous write; Async forces an asynchronous one. Neither: decided by Category.
	Sync  bool
	Async bool
}

// Classify returns the rule for an HTTP method and a gin route pattern such as /api/employees/:id.
func Classify(method, fullPath string) Rule {
	key := method + " " + fullPath
	if v, ok := ruleCache.Load(key); ok {
		return v.(Rule)
	}
	r := derive(method, fullPath)
	if o, ok := overrides[key]; ok {
		r = o.apply(r)
	}
	ruleCache.Store(key, r)
	return r
}

var ruleCache sync.Map

func isParam(seg string) bool { return strings.HasPrefix(seg, ":") || strings.HasPrefix(seg, "*") }

func derive(method, fullPath string) Rule {
	p := strings.Trim(strings.TrimPrefix(fullPath, "/api"), "/")
	segs := []string{}
	if p != "" {
		segs = strings.Split(p, "/")
	}
	first := -1
	for i, s := range segs {
		if isParam(s) {
			first = i
			break
		}
	}
	lits := segs
	if first >= 0 {
		lits = segs[:first]
	}

	r := Rule{}
	switch method {
	case "GET", "HEAD":
		// Anything addressed through an :id is a view of that record (including /employees/:id/hr-profile),
		// a collection without a parameter is a list.
		r.Action = "list"
		if first >= 0 {
			r.Action = "view"
		}
	case "POST":
		r.Action = "create"
		// POST /x/:id/status, /employees/import, /candidates/trash/restore: the trailing literal is the verb,
		// unless it is a plural noun (POST /assets/categories creates a category).
		if n := len(segs); n >= 2 && !isParam(segs[n-1]) && !isNoun(segs[n-1]) {
			r.Action = snake(segs[n-1])
			if first < 0 {
				lits = segs[:n-1]
			}
		}
	case "PUT", "PATCH":
		r.Action = "update"
	case "DELETE":
		r.Action = "delete"
	default:
		r.Action = strings.ToLower(method)
	}
	r.Resource = strings.Join(lits, "/")

	switch {
	case r.Action == "export" || r.Action == "download":
		r.Category = CategoryExport
	case method == "GET" || method == "HEAD":
		r.Category = CategoryRead
	case isSecurityResource(r.Resource):
		r.Category = CategorySecurity
	default:
		r.Category = CategoryWrite
	}
	return r
}

// isNoun reports whether a trailing path literal names a collection rather than a verb.
func isNoun(seg string) bool {
	return strings.HasSuffix(seg, "s") && seg != "status"
}

// isSecurityResource: who can sign in and what they may do. A write to these is a security event.
func isSecurityResource(res string) bool {
	head, _, _ := strings.Cut(res, "/")
	switch head {
	case "users", "roles", "admin", "permissions":
		return true
	}
	return strings.HasPrefix(res, "auth/me/password") ||
		strings.HasPrefix(res, "auth/passkey") ||
		strings.HasPrefix(res, "auth/me/wecom")
}

func snake(s string) string { return strings.ReplaceAll(strings.ToLower(s), "-", "_") }
