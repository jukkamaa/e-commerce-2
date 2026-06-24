// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"crypto/rand" // Cryptographically secure randomness.
	"crypto/sha256" // Secure hashing for token storage.
	"encoding/base64" // Encode random bytes into string.
	"encoding/hex" // Encode hash into hex string.
)

// NewRefreshToken generates a secure, cryptographically random refresh token string.
// It fills a 32-byte slice with random entropy (256 bits) and returns it as a URL-safe Base64 encoded string.
// Principle: Refresh tokens must be completely unguessable to prevent authorization bypasses.
func NewRefreshToken() (string, error) {
	b := make([]byte, 32) // 32 bytes => 256 bits of entropy (strong enough).
	_, err := rand.Read(b) // Fill with secure random bytes.
	if err != nil { // If randomness fails, return error.
		return "", err
	}
	// Use URL-safe base64 (no + or /) so it fits cookies easily.
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken calculates the SHA-256 hash of a raw token string and returns it as a hexadecimal string.
// Principle: Database records store only hashes of tokens to protect client sessions if the database gets compromised.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token)) // Compute SHA256 hash bytes.
	return hex.EncodeToString(sum[:])    // Convert bytes to hex string.
}