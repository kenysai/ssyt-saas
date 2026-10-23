package recruit

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
)

// The public page of an exam is /public/exam/<token>; the API behind it is /api/exam-link/<token>/*.
const examLinkPath = "/public/exam/"

const examTokenBytes = 32 // 256 bits; 43 characters in unpadded base64url

var examTokenFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// newExamToken makes a link token: 32 random bytes as base64url, and the SHA-256 that is stored in its place. The
// token is the only authorisation of the answer page, so the database never holds it: a copy of the database cannot
// open an exam.
func newExamToken() (token string, hash []byte, err error) {
	b := make([]byte, examTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashExamToken(token), nil
}

// hashExamToken is what is stored for a token.
func hashExamToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// validExamToken says whether s has the shape of a token; anything else cannot be one and is refused without a
// database lookup.
func validExamToken(s string) bool { return examTokenFormat.MatchString(s) }
