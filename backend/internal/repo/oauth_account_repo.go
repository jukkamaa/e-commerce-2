// Package repo implements the data access layer, executing raw SQL queries
// against PostgreSQL using the pgx connection pool.
package repo

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OAuthAccount represents an association between a local user and an external identity provider (like Google).
type OAuthAccount struct {
	ID             string // Unique identifier for the association record (UUID).
	UserID         string // Local user ID UUID referencing the `users` table.
	Provider       string // Identity provider name (e.g., "google").
	ProviderUserID string // The stable subject identifier (sub) returned by the provider.
}

// OAuthAccountRepo manages SQL operations for OAuth account linkings inside the `oauth_accounts` database table.
type OAuthAccountRepo struct {
	pool *pgxpool.Pool // Shared PostgreSQL connection pool.
}

// NewOAuthAccountRepo acts as a constructor function to initialize OAuthAccountRepo with its pool dependency.
func NewOAuthAccountRepo(pool *pgxpool.Pool) *OAuthAccountRepo {
	return &OAuthAccountRepo{pool: pool}
}

// FindUserIDByProvider queries the database for a local user ID mapped to the given OAuth provider and providerUserID.
// Returns the local userID UUID string if linked, otherwise returns a scan error (e.g. pgx.ErrNoRows).
func (r *OAuthAccountRepo) FindUserIDByProvider(
	ctx context.Context,
	provider string,
	providerUserID string,
) (string, error) {

	var userID string
	err := r.pool.QueryRow(ctx, `
		SELECT user_id
		FROM oauth_accounts
		WHERE provider = $1 AND provider_user_id = $2
	`, provider, providerUserID).Scan(&userID)

	return userID, err
}

// Create inserts a new oauth link record, linking a local user ID to an external provider and providerUserID.
func (r *OAuthAccountRepo) Create(
	ctx context.Context,
	userID string,
	provider string,
	providerUserID string,
) error {

	_, err := r.pool.Exec(ctx, `
		INSERT INTO oauth_accounts (user_id, provider, provider_user_id)
		VALUES ($1, $2, $3)
	`, userID, provider, providerUserID)

	return err
}