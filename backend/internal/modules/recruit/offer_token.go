package recruit

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"regexp"
)

// The public page of an offer is /public/offer/<token>; the API behind it is /api/offer-link/<token>/*.
const offerLinkPath = "/public/offer/"

const (
	offerTokenBytes = 32
	// 32 bytes in unpadded base64url
	offerTokenLen = 43
)

var offerTokenFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// newOfferToken makes a link token: 32 random bytes as base64url, and the SHA-256 that is stored in its place.
// The token is as good as a password for whoever knows the candidate's phone digits, so the database never holds
// it: a copy of the database cannot open a link.
func newOfferToken() (token string, hash []byte, err error) {
	b := make([]byte, offerTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashOfferToken(token), nil
}

// hashOfferToken is what is stored for a token.
func hashOfferToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// validOfferToken says whether s has the shape of a token; anything else cannot be one and is refused without
// a database lookup.
func validOfferToken(s string) bool { return offerTokenFormat.MatchString(s) }

// ---------------------------------------------------------------- the phone digits

// isElevenDigits reports whether phone is a plain 11-digit number, the only kind the link verifies against (the resume intake has its own, stricter isMobile that also checks the number range).
func isElevenDigits(phone string) bool {
	if len(phone) != 11 {
		return false
	}
	for i := 0; i < len(phone); i++ {
		if phone[i] < '0' || phone[i] > '9' {
			return false
		}
	}
	return true
}

// maskPhone shows the first 3 and the last 4 digits: 138****5678. "" when phone is not an 11-digit number.
func maskPhone(phone string) string {
	if !isElevenDigits(phone) {
		return ""
	}
	return phone[:3] + "****" + phone[7:]
}

// middle4 is digits 4 to 7 of an 11-digit number, the ones the candidate has to type.
func middle4(phone string) string {
	if !isElevenDigits(phone) {
		return ""
	}
	return phone[3:7]
}

// validPhone4 reports whether s is exactly four digits.
func validPhone4(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// phoneMatches compares what was typed with the candidate's phone in constant time.
func phoneMatches(phone, typed string) bool {
	m := middle4(phone)
	return m != "" && subtle.ConstantTimeCompare([]byte(m), []byte(typed)) == 1
}
