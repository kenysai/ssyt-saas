package auth

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

const (
	// Default cost for bcrypt (10 is a good balance between security and performance)
	DefaultBcryptCost = 10
)

// HashPassword generates a bcrypt hash of the password
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("password cannot be empty")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), DefaultBcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword compares a password with its hash
// Returns true if the password matches the hash
func CheckPassword(password, hash string) bool {
	if password == "" || hash == "" {
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// ValidatePasswordStrength checks if password meets minimum requirements:
// at least 8 characters with an uppercase letter, a lowercase letter, and a digit.
// Returns error if password is too weak
func ValidatePasswordStrength(password string) error {
	hasUpper, hasLower, hasDigit := false, false, false
	for _, r := range password {
		switch {
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	if len(password) < 8 || !hasUpper || !hasLower || !hasDigit {
		return ErrWeakPassword
	}
	return nil
}
