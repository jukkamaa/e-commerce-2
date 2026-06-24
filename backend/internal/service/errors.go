// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import "errors"

// Sentinel errors representing expected failure scenarios within the service layer.
// Principle: Decouples service layer logic from HTTP transport protocols; handlers map these to appropriate HTTP statuses.
var (
	// ErrInvalidCredentials indicates login verification failed due to bad passwords, empty hashes, or missing profiles.
	ErrInvalidCredentials 	= errors.New("invalid credentials")
	// ErrEmailAlreadyExists indicates a registration request failed because the email address is already taken.
	ErrEmailAlreadyExists 	= errors.New("email already exists")
	// ErrValidation indicates request parameters failed validation rules (e.g. malformed emails or insecure passwords).
	ErrValidation			= errors.New("validation error")
	// ErrUnauthorized indicates access token checks failed due to invalid, expired, or blacklisted credentials.
	ErrUnauthorized			= errors.New("unauthorized")
)