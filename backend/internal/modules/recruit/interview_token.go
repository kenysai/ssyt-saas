package recruit

import (
	"crypto/rand"
	"encoding/base64"
	"regexp"
	"time"
)

const (
	feedbackTokenBytes = 32 // 256 bits
	feedbackTokenLen   = 43 // base64url of 32 bytes, unpadded
	feedbackTokenTTL   = 7 * 24 * time.Hour
)

// feedbackTokenFormat is the only shape a feedback token can have; anything else is answered as "no such link"
// without touching the database.
var feedbackTokenFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// newFeedbackToken returns a fresh random token: 256 bits from crypto/rand, 43 base64url characters. The token
// is the only authorisation of the public feedback page, so it must not be guessable.
func newFeedbackToken() (string, error) {
	b := make([]byte, feedbackTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
