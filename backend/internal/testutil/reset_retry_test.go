package testutil

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// The reset treats exactly the two conditions PostgreSQL raises when a statement may simply be run again: a deadlock
// (the application's workers polling while a test empties the tables) and a serialization failure. Anything else —
// including a plain connection error — stops at once instead of being retried.
func TestIsTransientDBError(t *testing.T) {
	if !isTransientDBError(&pgconn.PgError{Code: "40P01"}) {
		t.Error("deadlock_detected must be retried")
	}
	if !isTransientDBError(&pgconn.PgError{Code: "40001"}) {
		t.Error("serialization_failure must be retried")
	}
	if isTransientDBError(&pgconn.PgError{Code: "23505"}) {
		t.Error("a unique violation is not transient")
	}
	if isTransientDBError(errors.New("dial tcp: connection refused")) {
		t.Error("a non-PostgreSQL error is not transient")
	}
}
