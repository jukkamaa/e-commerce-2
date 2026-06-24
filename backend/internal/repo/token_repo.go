// Package repo implements the data access layer, executing raw SQL queries
// against PostgreSQL using the pgx connection pool.
package repo

import (
	"context" // Context for DB operations.
	"errors"  // Sentinel error checks.
	"time"    // Expiration timestamps.

	"ecommerce/internal/domain" // Domain types

	"github.com/jackc/pgx/v5"         // ErrNoRows
	"github.com/jackc/pgx/v5/pgxpool" // Pool
)

// TokenRepo manages database persistence for OAuth/session tokens (refresh tokens and blacklisted access tokens).
// It stores SHA-256 hashes of refresh tokens rather than raw strings to protect against database leak exposure.
// Principle: Hashing sensitive session/refresh token strings in the database prevents offline impersonation in case of a DB dump.
type TokenRepo struct {
	pool *pgxpool.Pool // Shared PostgreSQL connection pool.
}

// NewTokenRepo acts as a constructor function to initialize a new TokenRepo with database pool.
func NewTokenRepo(pool *pgxpool.Pool) *TokenRepo {
	return &TokenRepo{pool: pool}
}

// Create inserts a new refresh token hash record inside the database, indicating the owning user, expiry date,
// and optionally the ID of the token that replaced it (used in token rotation logic).
// Returns the database-generated UUID of the new refresh token row.
func (r *TokenRepo) Create(ctx context.Context, userID string, tokenHash string, expiresAt time.Time, replacedBy *string) (string, error) {
	var id string

	err := r.pool.QueryRow(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at, replaced_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, userID, tokenHash, expiresAt, replacedBy).Scan(&id)

	if err != nil {
		return "", err
	}
	return id, nil
}

// FindActiveByHash searches for an active (non-revoked and non-expired) refresh token record by its SHA-256 hash.
// Returns the row ID, user UUID, and expiry timestamp, or domain.ErrNotFound if not found, revoked, or expired.
func (r *TokenRepo) FindActiveByHash(ctx context.Context, tokenHash string) (string, string, time.Time, error) {
	var id string
	var userID string
	var expiresAt time.Time

	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, expires_at
		FROM refresh_tokens
		WHERE token_hash = $1
		  AND revoked_at IS NULL
		  AND expires_at > now()
	`, tokenHash).Scan(&id, &userID, &expiresAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", time.Time{}, domain.ErrNotFound
		}
		return "", "", time.Time{}, err
	}

	return id, userID, expiresAt, nil
}

// TokenRecord represents a raw refresh token database record mapping local fields.
type TokenRecord struct {
	ID        string     // Unique row ID (UUID).
	UserID    string     // Owner user UUID.
	ExpiresAt time.Time  // Expiry timestamp.
	RevokedAt *time.Time // Nullable timestamp when the token was explicitly revoked.
}

// FindByHash queries a refresh token record by its hash, returning its details even if it has already been revoked.
func (r *TokenRepo) FindByHash(ctx context.Context, tokenHash string) (*TokenRecord, error) {
	var t TokenRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, expires_at, revoked_at
		FROM refresh_tokens
		WHERE token_hash = $1
	`, tokenHash).Scan(&t.ID, &t.UserID, &t.ExpiresAt, &t.RevokedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	return &t, nil
}

// RevokeAllForUser marks all refresh tokens belonging to the specified user as revoked immediately.
// Principle: Frequently triggered as a security countermeasure during password updates or security breaches.
func (r *TokenRepo) RevokeAllForUser(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL
	`, userID)
	return err
}

// Revoke sets the revocation timestamp (`revoked_at`) for a specific refresh token record.
func (r *TokenRepo) Revoke(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE id = $1
	`, id)
	return err
}

// RevokeAndRotate revokes an old refresh token and stores the replacing token ID in a single write operation.
// Principle: Part of token rotation flow to prevent token theft and detect token reuse attacks.
func (r *TokenRepo) RevokeAndRotate(ctx context.Context, oldID string, newID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = now(),
		    replaced_by = $2
		WHERE id = $1
	`, oldID, newID)
	return err
}

// BlacklistAccessToken stores the JWT ID (jti) claim of a revoked access token along with its expiry.
// This is used to block revoked but technically valid access tokens before they expire.
func (r *TokenRepo) BlacklistAccessToken(ctx context.Context, jti string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO revoked_tokens (jti, expires_at)
		VALUES ($1, $2)
		ON CONFLICT (jti) DO NOTHING
	`, jti, expiresAt)
	return err
}

// IsAccessTokenBlacklisted checks if the given JWT token identifier (jti) exists in the `revoked_tokens` table.
func (r *TokenRepo) IsAccessTokenBlacklisted(ctx context.Context, jti string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM revoked_tokens
			WHERE jti = $1
		)
	`, jti).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}
