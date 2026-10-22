// Command fakeai runs the fake AI provider (internal/testutil/fakeai) as a program, for the E2E environment:
// scripts/test-backend.sh starts it and points the test backend's AI_BASE_URL at it, so no test reaches a real
// provider. Control routes: POST /__fake/mode {"kind","mode","times","delay_ms"}, POST /__fake/reset, GET /__fake/calls.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:38190", "listen address")
	flag.Parse()
	srv := &http.Server{Addr: *addr, Handler: fakeai.New().Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("fake AI listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
