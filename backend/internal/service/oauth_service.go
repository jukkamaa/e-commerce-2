// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"context"

	"ecommerce/internal/repo"
)

// OAuthService coordinates business logic operations related to federated authentication.
// It maps external identity payloads (e.g. Google Sub identity) to local user accounts.
type OAuthService struct {
	users   *repo.UserRepo        // Injected repository for user accounts.
	oauth   *repo.OAuthAccountRepo // Injected repository for external identity mapping profiles.
	tokens  *TokenService         // Injected TokenService helper to generate JWT sessions.
}

// NewOAuthService constructs and returns a new OAuthService instance with injected dependencies.
func NewOAuthService(
	users *repo.UserRepo,
	oauth *repo.OAuthAccountRepo,
	tokens *TokenService,
) *OAuthService {
	return &OAuthService{users: users, oauth: oauth, tokens: tokens}
}

// LoginWithGoogle implements the "login or register" federated authorization flow.
// 1. It checks if the Google ID is already linked to an existing account. If so, it issues a session token immediately.
// 2. If the Google ID is not linked, it checks if a local user exists with the same email.
//    If found, it links the Google ID to the existing local user and issues a session.
// 3. If no matching email is found, it creates a new user record with a null password,
//    links the Google ID to this new account, and issues the session tokens.
func (s *OAuthService) LoginWithGoogle(
	ctx context.Context,
	googleID string,
	email string,
	name string,
) (*AuthResult, error) {

	// 1) Already linked?
	userID, err := s.oauth.FindUserIDByProvider(ctx, "google", googleID)
	if err == nil {
		user, err := s.users.GetByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		return s.tokens.Issue(ctx, user.ID, user.Role)
	}

	// 2) Email exists? -> link google to existing user
	user, err := s.users.GetByEmail(ctx, email)
	if err == nil {
		if err := s.oauth.Create(ctx, user.ID, "google", googleID); err != nil {
			return nil, err
		}
		return s.tokens.Issue(ctx, user.ID, user.Role)
	}

	// 3) New user registration via Google OAuth
	userID, err = s.users.Create(ctx, email, nil, "user")
	if err != nil {
		return nil, err
	}

	if err := s.oauth.Create(ctx, userID, "google", googleID); err != nil {
		return nil, err
	}

	return s.tokens.Issue(ctx, userID, "user")

}