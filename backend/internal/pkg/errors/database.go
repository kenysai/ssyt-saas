package errors

import (
	stderrors "errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// FromDatabase tells the client's own bad value from a real failure: the errors a database or its driver gives for
// a number that does not fit its column (SQLSTATE 22003, or pgx refusing to encode a number outside int4/int8) and
// for text Postgres cannot store (22021 and 22P05: a NUL character) are 400s, ValueOutOfRange and TextInvalid.
// It returns nil for anything else, which stays an internal error.
func FromDatabase(err error) *AppError {
	var pgErr *pgconn.PgError
	if stderrors.As(err, &pgErr) {
		switch pgErr.Code {
		case "22003", "2201W", "2201X": // numeric_value_out_of_range; a negative LIMIT or OFFSET
			return ValueOutOfRange
		case "22021", "22P05": // character_not_in_repertoire (0x00), untranslatable_character (\u0000 in jsonb)
			return TextInvalid
		}
		return nil
	}
	// pgx checks the range itself before sending: a plain error, "... is greater than maximum value for int4"
	msg := err.Error()
	if strings.Contains(msg, "unable to encode") &&
		(strings.Contains(msg, "is greater than maximum value for") || strings.Contains(msg, "is less than minimum value for")) {
		return ValueOutOfRange
	}
	return nil
}
