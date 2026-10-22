package errors

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestFromDatabase(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want *AppError
	}{
		{"numeric out of range", &pgconn.PgError{Code: "22003"}, ValueOutOfRange},
		{"wrapped", fmt.Errorf("get x: %w", &pgconn.PgError{Code: "22003"}), ValueOutOfRange},
		{"NUL in text", &pgconn.PgError{Code: "22021"}, TextInvalid},
		{"NUL in jsonb", &pgconn.PgError{Code: "22P05"}, TextInvalid},
		{"driver int4", fmt.Errorf("failed to encode args[0]: unable to encode 3000000000 into binary format for int4 (OID 23): 3000000000 is greater than maximum value for int4"), ValueOutOfRange},
		{"driver int8 low", fmt.Errorf("unable to encode -9223372036854775809 into binary format for int8: -9223372036854775809 is less than minimum value for int8"), ValueOutOfRange},
		{"unique violation", &pgconn.PgError{Code: "23505"}, nil},
		{"plain", fmt.Errorf("connection refused"), nil},
	} {
		if got := FromDatabase(c.err); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
