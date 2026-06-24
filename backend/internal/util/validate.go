// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"regexp"
	"unicode"
)

// Regular expression matching standard email address formats (e.g. user@domain.com).
var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// IsValidEmail validates that the given email address string matches a basic RFC-compliant pattern.
func IsValidEmail(email string) bool {
	return emailRe.MatchString(email)
}

// IsValidPassword checks if a plain-text password satisfies the security complexity rules:
// - At least 1 uppercase letter.
// - At least 1 lowercase letter.
// - At least 1 numerical digit.
// - At least 1 special symbol or punctuation character.
// - Length between 8 and 128 characters (inclusive).
// Principle: Enforcing high password complexity limits brute-force susceptibility.
func IsValidPassword(pw string) bool {
	hasUpper := false
	hasLower := false
	hasNumber := false
	hasSymbol := false
	hasLength := false

	// Check all conditions in a single loop for efficiency
	for _, char := range pw {
		if unicode.IsUpper(char) { // has uppercase letter
			hasUpper = true
		} else if unicode.IsLower(char) { // has lowercase letter
			hasLower = true
		} else if unicode.IsNumber(char) { // Has numbers
			hasNumber = true
		} else if unicode.IsPunct(char) || unicode.IsSymbol(char) { // Has symbols and punctuations
			hasSymbol = true
		}
	}

	// Is long enough and not too long
	if len(pw) >= 8 && len(pw) <= 128 {
		hasLength = true
	} else {
		hasLength = false
	}

	return hasLength && hasUpper && hasLower && hasNumber && hasSymbol
}
