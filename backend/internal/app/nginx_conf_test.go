package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The production nginx (frontend/nginx.conf) is the only proxy in front of the backend, and the backend trusts it
// (TRUSTED_PROXIES): c.ClientIP() takes the address from the X-Forwarded-For it sends. nginx passes a header the
// client sent through unless it is set, so every location that proxies to the backend must overwrite
// X-Forwarded-For with the address of the connection; otherwise anyone can claim any address and get around the
// per-address sign-in limit and the audit trail's caps on anonymous requests.
func TestNginxOverwritesXForwardedForOnEveryProxiedLocation(t *testing.T) {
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
		if !regexp.MustCompile(`(?m)^\s*proxy_set_header\s+X-Forwarded-For\s+\$remote_addr\s*;`).MatchString(body) {
			t.Errorf("location %s proxies to the backend without proxy_set_header X-Forwarded-For $remote_addr;", loc[1])
		}
		if !regexp.MustCompile(`(?m)^\s*proxy_set_header\s+X-Real-IP\s+\$remote_addr\s*;`).MatchString(body) {
			t.Errorf("location %s proxies to the backend without proxy_set_header X-Real-IP $remote_addr;", loc[1])
		}
	}
	if proxied < 2 || proxied != strings.Count(stripComments(string(src)), "proxy_pass") {
		t.Fatalf("found %d proxied locations: the scan does not see every proxy_pass", proxied)
	}
}

func stripComments(s string) string {
	return regexp.MustCompile(`(?m)#.*$`).ReplaceAllString(s, "")
}
