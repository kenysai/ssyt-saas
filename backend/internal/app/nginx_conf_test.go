package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
	locations := regexp.MustCompile(`(?s)location\s+([^{\s]+)\s*\{(.*?)\n\s*\}`).FindAllStringSubmatch(string(src), -1)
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
