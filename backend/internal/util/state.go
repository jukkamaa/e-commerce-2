// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"crypto/rand"
	"encoding/base64"
)

// GenerateState creates a secure, cryptographically random 32-byte Base64-encoded string.
// This is used as the `state` parameter in OAuth2 flows to defend against Cross-Site Request Forgery (CSRF).
func GenerateState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}