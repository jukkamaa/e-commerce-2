// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"context" // For timeout context.
	"net/http" // For status codes.
	"time" // For timeout durations.

	"github.com/gin-gonic/gin" // Gin handler types.
	"github.com/jackc/pgx/v5/pgxpool" // DB pool type for ping.
)

// Healthz returns a Gin HTTP handler function that performs a service health check.
// It verifies active connection viability to the PostgreSQL database by running a Ping operation
// with a 1-second timeout. If the Ping succeeds, it returns HTTP 200 OK. If it fails, it returns
// HTTP 503 Service Unavailable, which triggers load balancers or container orchestrators (like Kubernetes)
// to flag the replica as unhealthy.
// Principle: /healthz should be fast, simple, and verify critical dependencies (like the database).
func Healthz(pool *pgxpool.Pool) gin.HandlerFunc {

	return func(c *gin.Context) { // This runs per request
	
		// Create a short timeout context to avoid hanging if DB is stuck.
		ctx, cancel := context.WithTimeout(c.Request.Context(), 1*time.Second)
		defer cancel() // Always cancel to free timer resources.

		// Ping database to confirm connection is alive
		if err := pool.Ping(ctx); err != nil {

			// If DB is down, return 503 to signal unhealthy service.
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "db": "down"})
			return // Stop handler execution.
		}

		// IF DB is OK, return success response.
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}