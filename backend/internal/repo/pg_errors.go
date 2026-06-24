// Package repo implements the data access layer, executing raw SQL queries
// against PostgreSQL using the pgx connection pool.
package repo

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// IsUniqueViolation checks if the given error is a PostgreSQL unique constraint violation.
// It uses `errors.As` to inspect the underlying driver error and checks if the SQLSTATE matches "23505".
// This code is commonly used to detect duplicate emails or username key conflicts during registration.
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}