package recruit

// How a statistic treats candidates in the talent pool (candidate_scope = 'pool'), which decides whether it
// may use PipelineOnly:
//
//   - a stock figure (how many people stand where right now) must use PipelineOnly, or people who were moved
//     to the pool keep counting in the funnel;
//   - an event figure (interviews held, offers sent, people hired, resumes added in a period) must NOT use
//     it, or moving a person to the pool would rewrite the history of reports already read.
//
// Every statistic query says which of the two it is in a "stock" or "event" comment.

// PipelineOnly is the SQL condition keeping the candidates of the hiring pipeline, not of the talent pool.
// It is the only place that spells the condition; scope_test.go fails if another file in this package or in
// the report package does.
func PipelineOnly(alias string) string {
	return alias + ".candidate_scope = 'pipeline'"
}

// NotDeleted is the SQL condition keeping candidates that are not in the recycle bin.
func NotDeleted(alias string) string {
	return alias + ".deleted_at IS NULL"
}
