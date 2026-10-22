//go:build integration

package apitest

// The write routes of resume intake that the over-long-string test (overlong_test.go) does not drive with a JSON body:
// they take a file, or nothing. (The AI settings route is one of its cases.) Where the limits of their text fields are
// tested is said next to each.
func init() {
	for route, why := range map[string]string{
		"POST /api/candidates/:id/upload-resume-stream":   "one file, no text field",
		"POST /api/candidates/:id/rescore-stream":         "no body",
		"POST /api/candidates/:id/parse-structure-stream": "no body",
		"POST /api/candidates/:id/reanalyze":              "no body",
	} {
		noStringInput[route] = why
	}
	for route, why := range map[string]string{
		"POST /api/candidates/upload-stream": "multipart form, not JSON; the limits of its text fields: TestUploadStreamIsRefusedBeforeItOpens",
		"POST /api/resume/batch-upload":      "multipart form, not JSON; the limits of its text fields: TestBatchUploadIsRefusedBeforeItStarts",
	} {
		notFuzzed[route] = why
	}
}
