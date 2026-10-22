package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
)

// In production users reach the system over HTTPS on a domain: a proxy in front of this nginx terminates TLS and
// appends the real client address to X-Forwarded-For. The backend trusts the proxies (TRUSTED_PROXIES) and
// c.ClientIP() walks X-Forwarded-For from the right, so it takes the address that front proxy appended, and a value
// the client wrote itself (further left) is skipped. This nginx must therefore pass X-Forwarded-For through
// unchanged: overwriting it with $remote_addr would name the front proxy (or the Docker gateway) as every user's
// address, so the whole company would share one sign-in limit and the audit trail could not tell users apart.
// X-Real-IP $remote_addr stays as the fallback for requests that arrive without X-Forwarded-For.
func TestNginxPassesXForwardedForThroughOnEveryProxiedLocation(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "nginx.conf"))
	if err != nil {
		t.Fatal(err)
	}
	// the header may hold a modifier and a pattern ("= /x", "~ ^/y$"), not just a prefix
	locations := regexp.MustCompile(`(?s)location\s+([^{]+?)\s*\{(.*?)\n\s*\}`).FindAllStringSubmatch(string(src), -1)
	proxied := 0
	for _, loc := range locations {
		body := stripComments(loc[2])
		if !strings.Contains(body, "proxy_pass") {
			continue
		}
		proxied++
		if regexp.MustCompile(`(?mi)^\s*proxy_set_header\s+X-Forwarded-For\s`).MatchString(body) {
			t.Errorf("location %s sets X-Forwarded-For; it must pass the front proxy's header through unchanged", loc[1])
		}
		if !regexp.MustCompile(`(?m)^\s*proxy_set_header\s+X-Real-IP\s+\$remote_addr\s*;`).MatchString(body) {
			t.Errorf("location %s proxies to the backend without proxy_set_header X-Real-IP $remote_addr;", loc[1])
		}
	}
	if regexp.MustCompile(`(?mi)^\s*(real_ip_header|set_real_ip_from)\s`).MatchString(stripComments(string(src))) {
		t.Error("nginx rewrites the client address (realip); the backend's TRUSTED_PROXIES is the single place that decides which proxies to believe")
	}
	if proxied < 2 || proxied != strings.Count(stripComments(string(src)), "proxy_pass") {
		t.Fatalf("found %d proxied locations: the scan does not see every proxy_pass", proxied)
	}
}

func stripComments(s string) string {
	return regexp.MustCompile(`(?m)#.*$`).ReplaceAllString(s, "")
}

// The resume intake routes (an upload of up to 20 MB, a batch of up to 200 MB, and the SSE streams that report the
// AI's progress) need what the generic /api/ block does not give: a larger body limit, unbuffered proxying in both
// directions and a long read timeout. Without them the production nginx answers a resume over 1 MB with an HTML
// 413 and cuts or holds back a stream. The tests run against Vite, which proxies without these limits, so this
// file is where the configuration is checked.
func TestNginxResumeIntakeLocations(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "nginx.conf"))
	if err != nil {
		t.Fatal(err)
	}
	conf := stripComments(string(src))
	locations := regexp.MustCompile(`(?s)location\s+([^{]+?)\s*\{(.*?)\n\s*\}`).FindAllStringSubmatch(conf, -1)
	find := func(header string) string {
		for _, loc := range locations {
			if strings.TrimSpace(loc[1]) == header || strings.HasPrefix(strings.TrimSpace(loc[1]), header) {
				return loc[2]
			}
		}
		t.Fatalf("no location %q in nginx.conf", header)
		return ""
	}
	size := func(body string) int64 {
		m := regexp.MustCompile(`(?m)^\s*client_max_body_size\s+(\d+)m\s*;`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("no client_max_body_size in megabytes in:\n%s", body)
		}
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return n << 20
	}
	seconds := func(body, directive string) int {
		m := regexp.MustCompile(`(?m)^\s*` + directive + `\s+(\d+)s\s*;`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("no %s in seconds in:\n%s", directive, body)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	has := func(body, line string) bool {
		return regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(line) + `\s*;`).MatchString(body)
	}

	// --- the single-file and stream routes
	var streamHeader, streamBody string
	for _, loc := range locations {
		if strings.HasPrefix(strings.TrimSpace(loc[1]), "~ ^/api/candidates/") {
			streamHeader, streamBody = strings.TrimSpace(loc[1]), loc[2]
		}
	}
	if streamHeader == "" {
		t.Fatal("no regex location for the upload and stream routes of /api/candidates")
	}
	re := regexp.MustCompile(strings.TrimSpace(strings.TrimPrefix(streamHeader, "~")))
	for path, want := range map[string]bool{
		"/api/candidates/upload-stream":                     true,
		"/api/candidates/7/upload-resume-stream":            true,
		"/api/candidates/7/rescore-stream":                  true,
		"/api/candidates/7/parse-structure-stream":          true,
		"/api/candidates":                                   false,
		"/api/candidates/7":                                 false,
		"/api/candidates/7/upload-stream":                   false,
		"/api/candidates/abc/rescore-stream":                false,
		"/api/candidates/7/rescore-stream/extra":            false,
		"/api/candidates/upload-stream/x":                   false,
		"/api/candidates/7/reanalyze":                       false,
		"/api/reports/recruitment-funnel/ai-summary-stream": false,
	} {
		if re.MatchString(path) != want {
			t.Errorf("stream location regex matches %s = %v, want %v", path, !want, want)
		}
	}
	if got := size(streamBody); got < resumetext.MaxFileBytes+resumetext.BodySlack {
		t.Errorf("stream routes allow %d bytes, the backend allows a file of %d plus %d slack: nginx would answer first with an HTML 413",
			got, resumetext.MaxFileBytes, resumetext.BodySlack)
	}
	for _, line := range []string{"proxy_buffering off", "proxy_request_buffering off", "proxy_http_version 1.1", `proxy_set_header Connection ""`} {
		if !has(streamBody, line) {
			t.Errorf("the stream routes lack %q", line)
		}
	}
	if seconds(streamBody, "proxy_read_timeout") < 600 {
		t.Error("a stream may be silent while the AI works: proxy_read_timeout must be at least 600s")
	}

	// --- the batch upload
	batch := find("= /api/resume/batch-upload")
	if got := size(batch); got < resumetext.MaxBatchBytes+resumetext.BodySlack {
		t.Errorf("batch upload allows %d bytes, the backend allows %d plus %d slack", got, resumetext.MaxBatchBytes, resumetext.BodySlack)
	}
	if !has(batch, "proxy_request_buffering off") || !has(batch, "proxy_http_version 1.1") {
		t.Error("the batch upload is not streamed to the backend")
	}
	if seconds(batch, "proxy_read_timeout") < 300 {
		t.Error("the batch upload response may take minutes after the last byte")
	}

	// --- everything else keeps the small default
	generic := find("/api/")
	if regexp.MustCompile(`client_max_body_size`).MatchString(generic) {
		t.Error("/api/ must keep nginx's default 1 MB body limit: only the intake routes take large bodies")
	}
}
