// Package middleware defines custom HTTP server middlewares to intercepts and decorate HTTP requests
// with tracing, logging, metrics, CORS, and authentication details.
package middleware

import (
	"github.com/gin-gonic/gin" // Gin context and middleware type.
	"github.com/google/uuid"   // Generates UUIDs for request IDs.
)

// RequestID returns a Gin HandlerFunc that ensures every incoming HTTP request is assigned a unique correlation ID.
// It checks the request headers for an existing `X-Request-Id` (propagated from proxy/gateway). If absent,
// it generates a new cryptographically random UUID v4. The request ID is then written to the response headers
// (`X-Request-Id`) and stored inside the Gin request context (`request_id`) so logging and tracing tools can use it.
// Principle: Emitting unique request IDs allows tracing single logical actions across multi-tiered application services.
func RequestID() gin.HandlerFunc {

	return func(c *gin.Context) { // Gin calls this function for each request.

		rid := c.GetHeader("X-Request-Id") // Try to read existing request id header.
		if rid == "" {                    // If client didn't send it...
			rid = uuid.NewString()        // ...generate a new UUID string.
		}
		
		c.Writer.Header().Set("X-Request-Id", rid) // Put request id back into response headers.
		c.Set("request_id", rid)                   // Store request id into Gin context for other middleware/handlers.
		c.Next()                                   // Continue to the next middleware/handler in the chain.
	}
}
