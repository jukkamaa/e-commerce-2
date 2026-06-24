// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"context"
)

// TokenService is a wrapper around AuthService's token generation methods.
// It exposes token issuing capabilities to external federated services (such as OAuthService)
// without creating circular dependency graphs.
type TokenService struct {
	auth *AuthService // Injected AuthService implementation.
}

// NewTokenService acts as a constructor function to initialize a new TokenService.
func NewTokenService(auth *AuthService) *TokenService {
	return &TokenService{auth: auth}
}

// Issue requests AuthService to generate and store a new access/refresh token pair for a user.
func (s *TokenService) Issue(
	ctx context.Context,
	userID string,
	role string,
) (*AuthResult, error) {
	return s.auth.issueTokens(ctx, userID, role)
}