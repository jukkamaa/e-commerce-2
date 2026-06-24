// Package domain defines pure business models (domain objects) and domain errors.
package domain

import "time"

// User represents a user account within the system.
// Principle: Domain models represent "what exists" in our business world, detached from transport/ORM.
type User struct {
	ID              string     `json:"id"`                // Unique identifier of the user (UUID).
	Email           string     `json:"email"`             // Unique email address of the user, used for credentials and notifications.
	PasswordHash    *string    `json:"-"`                 // BCrypt hash of the user's password. Nullable for OAuth-only users. Omitted from JSON serialization for security.
	Role            string     `json:"role"`              // System authorization role (e.g., "user", "admin").
	IsEmailVerified bool       `json:"is_email_verified"` // Status flag indicating if the email has been verified via code.
	TOTPEnabled     bool       `json:"totp_enabled"`      // Status flag indicating if TOTP-based Two-Factor Authentication (2FA) is active.
	CreatedAt       time.Time  `json:"created_at"`        // Timestamp when the user account was registered.
	UpdatedAt       time.Time  `json:"updated_at"`        // Timestamp when the user account was last modified.
}