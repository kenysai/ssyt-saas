// Command faketypesafe runs the fake TypeSafe System One service (internal/testutil/faketypesafe) as a program, for
// the E2E environment: scripts/test-backend.sh starts it and points the test backend's TYPESAFE_BASE_URL at it, so
// no test reaches the real service. Control routes: POST /__fake/mode {"mode","times","delay_ms"},
// POST /__fake/answer {"id","answer"}, POST /__fake/reset, GET /__fake/calls.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/testutil/faketypesafe"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:38170", "listen address")
	flag.Parse()
	srv := &http.Server{Addr: *addr, Handler: faketypesafe.New().Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("fake TypeSafe listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
