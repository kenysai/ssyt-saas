package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The AI insight of the recruitment reports is a stream (the text arrives as the model writes it), answered by a POST
// to /api/reports/recruitment-funnel/ai-summary-stream. Behind the production nginx it works only with the location
// that stops nginx buffering the frames and gives the stream the time the model needs; the generic /api/ block holds
// the whole answer back and cuts it after 60 seconds. That location was once thought to be dead code (rims' route was
// removed from the backend for a while) and marked for removal; it is live again, and this test keeps it.
func TestNginxKeepsTheInsightStreamLocation(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "nginx.conf"))
	if err != nil {
		t.Fatal(err)
	}
	conf := stripComments(string(src))
	var body string
	count := 0
	for _, loc := range regexp.MustCompile(`(?s)location\s+([^{]+?)\s*\{(.*?)\n\s*\}`).FindAllStringSubmatch(conf, -1) {
		if strings.TrimSpace(loc[1]) == "/api/reports/recruitment-funnel/ai-summary-stream" {
			body, count = loc[2], count+1
		}
	}
	if count != 1 {
		t.Fatalf("nginx.conf needs exactly one location /api/reports/recruitment-funnel/ai-summary-stream (the AI insight stream), found %d", count)
	}
	has := func(line string) bool {
		return regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(line) + `\s*;`).MatchString(body)
	}
	for _, line := range []string{"proxy_pass http://backend:8080", "proxy_http_version 1.1", `proxy_set_header Connection ""`, "proxy_buffering off"} {
		if !has(line) {
			t.Errorf("the insight stream location lacks %q: the frames would be held back by nginx", line)
		}
	}
	m := regexp.MustCompile(`(?m)^\s*proxy_read_timeout\s+(\d+)s\s*;`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("the insight stream location has no proxy_read_timeout in seconds")
	}
	read, _ := strconv.Atoi(m[1])
	const defaultAITimeout = 180 // seconds: config.AI.Timeout when AI_TIMEOUT is not set (infra/config)
	if read < 300 || read < defaultAITimeout {
		t.Errorf("proxy_read_timeout is %ds: a stream may be silent while the model works (up to the AI timeout of %ds), and nginx must not cut it first", read, defaultAITimeout)
	}
	if regexp.MustCompile(`client_max_body_size`).MatchString(body) {
		t.Error("the request is a small JSON body: it needs no body limit of its own")
	}

	// the location is the route the backend serves (frontend and backend and proxy name the same path)
	routes, err := os.ReadFile(filepath.Join("..", "modules", "report", "recruit_routes.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(routes), `"/reports/recruitment-funnel/ai-summary-stream"`) {
		t.Error("the backend no longer serves /api/reports/recruitment-funnel/ai-summary-stream: nginx and the route have drifted apart")
	}
}
