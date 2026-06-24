// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"golang.org/x/crypto/bcrypt" // Bcrypt hashing algorithm.
)

// HashPassword hashes a plain-text password using the bcrypt algorithm with a default work factor cost (10).
// Principle: Never store raw user credentials; hashing secures passwords against database exposure.
func HashPassword(plain string) (string, error) {
	// bcrypt.DefaultCost is a reasonable baseline cost for dev/prod (can be tuned).
	hashBytes, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost) // Make hash.
	if err != nil { // If hashing fails, return error.
		return "", err
	}
	return string(hashBytes), nil // Convert hash bytes to string.
}

// CheckPassword verifies a plain-text password against a hashed bcrypt password string.
// It returns nil if the passwords match, or a bcrypt mismatch error.
func CheckPassword(hash string, plain string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) // Returns nil if match, error if mismatch.
}