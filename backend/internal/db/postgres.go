// Package db manages database connectivity, including initializing connection pools
// to PostgreSQL with optimized configuration settings.
package db

import (
	"context" // For cancellation/timeouts.
	"fmt"     // For formatting DSN strings.
	"time"    // For connection pool lifetime settings.

	"ecommerce/internal/config" // Our config struct.
	"github.com/jackc/pgx/v5/pgxpool" // pgxpool provides a Postgres connection pool.
)

// NewPostgresPool creates, configures, and returns a new pgxpool.Pool instance.
// It builds a PostgreSQL DSN connection string using parameters from the Config,
// parses it, applies performance tuning settings (Min/Max connections, connection lifetimes),
// and performs an initial ping check to ensure Postgres is up and reachable.
// Principle: A single connection pool is shared throughout the application context
// to execute concurrent queries efficiently and prevent resource leakage.
func NewPostgresPool(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	
	// Build a DSN (Data Source Name) to connect to Postgres.
	// Format: postgres://user:pass@host:port/dbname?sslmode=disable
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s", // DSN template string.
		cfg.DBUser,     // Insert DB user.
		cfg.DBPassword, // Insert DB password.
		cfg.DBHost,     // Insert host.
		cfg.DBPort,     // Insert port.
		cfg.DBName,     // Insert database name.
		cfg.DBSSLMode,  // Insert sslmode.
	)

	// Parse DSN into pool configuration.
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil { // If DSN is invalid, return error.
		return nil, err
	}

	// Connection pool tuning (safe defaults for dev).
	poolCfg.MaxConns = 10                 // Maximum number of connections in the pool.
	poolCfg.MinConns = 2                  // Minimum idle connections kept open.
	poolCfg.MaxConnLifetime = 30 * time.Minute // Recycle connections after this time.

	// Create the actual pool.
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil { // If creation fails, return error.
		return nil, err
	}

	// Ping DB quickly to ensure connectivity at startup.
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second) // Create a short timeout context for ping.
	defer cancel() // Ensure resources are freed.

	if err := pool.Ping(pingCtx); err != nil { // If ping fails, DB is unreachable.
		pool.Close()  // Close pool to avoid leaking connections.
		return nil, err // Return the ping error.
	}

	return pool, nil // Return the ready pool.
}
