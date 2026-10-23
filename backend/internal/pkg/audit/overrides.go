package audit

// override changes the derived rule; zero fields keep the derived value.
type override struct {
	Category   string
	Action     string
	FailAction string
	Resource   string
	Skip       bool
	Never      bool
	Quiet      bool // QuietSuccess
	Sync       bool
	Async      bool
}

func (o override) apply(r Rule) Rule {
	if o.Category != "" {
		r.Category = o.Category
	}
	if o.Action != "" {
		r.Action = o.Action
	}
	if o.FailAction != "" {
		r.FailAction = o.FailAction
	}
	if o.Resource != "" {
		r.Resource = o.Resource
	}
	r.Skip = r.Skip || o.Skip
	r.Never = r.Never || o.Never
	r.QuietSuccess = r.QuietSuccess || o.Quiet
	r.Sync = r.Sync || o.Sync
	r.Async = r.Async || o.Async
	return r
}

// overrides is keyed by "METHOD /gin/route/pattern". Every key must be a real route: a test walks the engine
// and fails on a stale key.
var overrides = map[string]override{
	// Not audited at all.
	"GET /health":   {Never: true},
	"GET /api/ping": {Never: true},

	// Signing in and out. The identity is only known to the handler, which annotates it (SetActor).
	"POST /api/auth/login":                  {Category: CategoryAuth, Action: "login", FailAction: "login_failed", Resource: "auth", Sync: true},
	"POST /api/auth/login/local":            {Category: CategoryAuth, Action: "login", FailAction: "login_failed", Resource: "auth", Sync: true},
	"POST /api/auth/passkey/login/finish":   {Category: CategoryAuth, Action: "login", FailAction: "login_failed", Resource: "auth", Sync: true},
	"POST /api/auth/activate/:token/finish": {Category: CategoryAuth, Action: "activate", FailAction: "activate_failed", Resource: "auth", Sync: true},
	"POST /api/auth/logout":                 {Category: CategoryAuth, Action: "logout", Resource: "auth", Sync: true},
	"POST /api/auth/refresh":                {Category: CategoryAuth, Action: "token_refresh", Resource: "auth", Async: true},

	// Starting a ceremony is not an event of its own; its result is (a refused one is still recorded).
	"POST /api/auth/passkey/login/begin":   {Skip: true},
	"POST /api/auth/activate/:token/begin": {Skip: true},

	// Bootstrap and reference-data reads: every page load calls them, they say nothing about who looked at what.
	"GET /api/auth/me":                    {Skip: true},
	"GET /api/auth/me/menus":              {Skip: true},
	"GET /api/auth/me/permissions":        {Skip: true},
	"GET /api/auth/login-options":         {Skip: true},
	"GET /api/auth/mock-roles":            {Skip: true},
	"GET /api/auth/wecom/qr-url":          {Skip: true},
	"GET /api/auth/wecom/oauth-url":       {Skip: true},
	"GET /api/auth/activate/:token":       {Skip: true},
	"GET /api/departments/tree":           {Skip: true},
	"GET /api/employees/options":          {Skip: true},
	"GET /api/employees/base-cities":      {Skip: true},
	"GET /api/projects/options":           {Skip: true},
	"GET /api/position-configs/active":    {Skip: true},
	"GET /api/tech-stack-configs/active":  {Skip: true},
	"GET /api/candidates/creator-options": {Skip: true},
	"GET /api/assets/categories":          {Skip: true},
	"GET /api/companies":                  {Skip: true},
	"GET /api/menus":                      {Skip: true},
	"GET /api/permissions":                {Skip: true},
	"GET /api/base-cities":                {Skip: true},
	"GET /api/workplaces":                 {Skip: true},

	// WeCom calls these with no token of its own. A delivery is recorded when it changed something (the handler
	// annotates it) or failed; a URL verification or an ignored event is not. The middleware never reads the
	// encrypted body, and the signature, nonce and echostr in the query are redacted.
	"GET /api/wecom/callback":  {Action: "verify", Resource: "wecom/callback"},
	"POST /api/wecom/callback": {Action: "callback", Resource: "wecom/callback", Quiet: true},

	// The public offer link: no user, the candidate acts with the link and four phone digits. The token in the path is
	// redacted and the bodies (digits, signature) are never recorded. Opening the page is no event. Reading the letter
	// is a POST (the digits stay out of the URL) that also counts wrong guesses, so it is a write for the audit trail
	// like the other POSTs, named "view"; a decision is written at once.
	"GET /api/offer-link/:token/meta":     {Skip: true},
	"POST /api/offer-link/:token/detail":  {Action: "view"},
	"POST /api/offer-link/:token/accept":  {Sync: true},
	"POST /api/offer-link/:token/decline": {Sync: true},

	// Taking data out of the system.
	"GET /api/admin/export":     {Category: CategoryExport, Action: "export", Sync: true},
	"GET /api/reports/download": {Category: CategoryExport, Action: "download", Sync: true},
	"GET /api/invoices/:id/pdf": {Category: CategoryExport, Action: "download", Sync: true},
	"GET /api/audit/export":     {Category: CategoryExport, Action: "export", Resource: "audit", Sync: true},

	// Recruitment resume intake. The uploads are streams answered with 200 whatever happens inside, so the event says
	// what was asked for; the resume file is personal data going out. The batch progress is polled every second.
	"POST /api/candidates/upload-stream":              {Action: "upload_resume"},
	"POST /api/candidates/:id/upload-resume-stream":   {Action: "reupload_resume"},
	"POST /api/candidates/:id/rescore-stream":         {Action: "rescore"},
	"POST /api/candidates/:id/parse-structure-stream": {Action: "parse_structure"},
	"GET /api/candidates/:id/resume-file":             {Category: CategoryExport, Action: "download", Sync: true},
	"GET /api/resume/batch-progress/:task_id":         {Skip: true},

	// The derivation names these after their trailing literal.
	"POST /api/candidates/:id/timeline":             {Action: "add_note"},
	"POST /api/users/:id/invitation":                {Action: "invite"},
	"POST /api/wecom/sync/departments":              {Action: "sync", Resource: "wecom/sync/departments"},
	"POST /api/wecom/sync/employees":                {Action: "sync", Resource: "wecom/sync/employees"},
	"POST /api/wecom/sync/department-diff":          {Action: "diff", Resource: "wecom/sync/department-diff"},
	"POST /api/wecom/sync/department-map/employees": {Action: "map_employees", Resource: "wecom/sync/department-map"},

	// M3 interviews. The invitation parser changes nothing (a refused request is still recorded); the interviewer
	// options are reference data like the creator options.
	"POST /api/interviews/parse-link":         {Skip: true},
	"GET /api/interviews/interviewer-options": {Skip: true},
	// The interviewer's public feedback link (no login): a submission is a write (the middleware redacts :token).
	"POST /api/interview-feedback/:token": {Action: "submit_feedback"},

	// M5 talent pool and historical resume library. An import brings personal data in in bulk, deleting a batch or
	// clearing the expired ones destroys it for good: all three are written at once. The handlers record the batch,
	// the counts and the retention, never a record, a number or a name.
	"POST /api/resume-archive/import":        {Action: "import", Sync: true},
	"DELETE /api/resume-archive/batches/:id": {Sync: true},
	"POST /api/resume-archive/purge-expired": {Sync: true},
	"PUT /api/candidates/:id/pool":           {Action: "update_pool"},
	// The candidate's exam link (no login): the token in the path is redacted and the bodies (the answers) are never
	// recorded. Opening the page is no event; the start and the submission are, one row each. The answers are saved
	// every 15 seconds: hundreds of rows an exam, so a successful save is not recorded (a refused one still is).
	"GET /api/exam-link/:token":         {Skip: true},
	"POST /api/exam-link/:token/start":  {Action: "start_exam", Quiet: true}, // only the start that began the clock
	"PUT /api/exam-link/:token/answers": {Skip: true},
	"POST /api/exam-link/:token/submit": {Action: "submit_exam", Sync: true},
}

// OverrideKeys lists the "METHOD /route" keys of the override table (a test checks them against the real routes).
func OverrideKeys() []string {
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}
	return keys
}
