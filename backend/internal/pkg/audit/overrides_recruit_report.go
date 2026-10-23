package audit

// The overrides of the recruitment reports (M6). They are registered from here so that the table in overrides.go,
// which every milestone adds to, is left alone.
func init() {
	// Taking data out of the system: a report file holds the names of the candidates and the efficiency of recruiters
	// within the requester's scope. It goes back as the answer (nothing is stored), and is written at once.
	overrides["GET /api/reports/recruitment/export"] = override{Category: CategoryExport, Action: "export", Sync: true}
	// The AI insight is a stream answered with 200 whatever happens inside, so the event says what was asked for
	// (the handler adds the period and whether it was forced; the text of the insight is never recorded).
	overrides["POST /api/reports/recruitment-funnel/ai-summary-stream"] = override{Action: "ai_summary"}
}
