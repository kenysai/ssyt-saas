// Command fakewecom runs the fake WeCom address book (internal/testutil/fakewecom) as a program, for the E2E
// environment: scripts/test-backend.sh starts it and points the test backend's WECOM_API_BASE_URL at it, so no E2E
// test reaches a real WeCom. Control routes: POST /__fake/reset, GET /__fake/state.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/testutil/fakewecom"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:38160", "listen address")
	flag.Parse()
	srv := &http.Server{Addr: *addr, Handler: fakewecom.New().Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("fake WeCom listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
