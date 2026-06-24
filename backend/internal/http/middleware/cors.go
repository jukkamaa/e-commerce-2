// Package middleware defines custom HTTP server middlewares to intercepts and decorate HTTP requests
// with tracing, logging, metrics, CORS, and authentication details.
package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// CORS (Cross-Origin Resource Sharing) returns a middleware that allows web browsers to make requests
// from the configured frontend origin. It validates the request's `Origin` header against the expected
// allowedOrigin. If matched, it sets the necessary access control headers:
// - `Access-Control-Allow-Origin`: Explicitly allows the origin (never wildcard '*' when Credentials are true).
// - `Access-Control-Allow-Credentials`: Set to "true" to permit secure HttpOnly cookies (like refresh tokens).
// - `Access-Control-Allow-Headers`: Permits headers like Content-Type, Authorization, and X-Request-Id.
// - `Access-Control-Allow-Methods`: Lists allowed HTTP request methods (GET, POST, PATCH, DELETE, OPTIONS).
// It intercepts HTTP OPTIONS requests (preflight checks), returning a 204 No Content status and aborting the handler chain.
// Principle: Browsers restrict cross-origin network operations unless the backend explicitly consents via CORS headers.
func CORS(allowedOrigin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == allowedOrigin {
			c.Writer.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			c.Writer.Header().Set("Vary", "Origin")
			c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
			c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-Id")
			c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		}

		if c.Request.Method == http.MethodOptions {
			c.Status(http.StatusNoContent)
			c.Abort()
			return
		}

		c.Next()
	}
}