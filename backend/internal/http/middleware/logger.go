// Package middleware defines custom HTTP server middlewares to intercepts and decorate HTTP requests
// with tracing, logging, metrics, CORS, and authentication details.
package middleware

import (
	"log/slog" // Structured logging
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/trace" // For TraceID extraction
)

// GinLogger returns a Gin HandlerFunc middleware that logs every completed HTTP request to standard output in structured JSON format.
// It initializes an slog.Logger writing JSON logs, measures request execution latency, retrieves the request correlation ID
// (rid), and extracts the current OpenTelemetry Trace ID from the request context span (facilitating logs-to-traces linking in Loki/Tempo).
// Principle: Structured machine-readable logs enable efficient search indexing and log analytics in distributed microservice architectures.
func GinLogger() gin.HandlerFunc {
	// Initialize slog with JSON handler (writes to stdout)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		// Process request
		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		rid, _ := c.Get("request_id")

		// Extract TraceID from OTel span
		spanCtx := trace.SpanFromContext(c.Request.Context()).SpanContext()
		traceID := ""
		if spanCtx.HasTraceID() {
			traceID = spanCtx.TraceID().String()
		}

		// Log structured JSON
		logger.Info("request completed",
			"rid", rid,
			"method", method,
			"path", path,
			"status", status,
			"latency", latency.String(),
			"trace_id", traceID, // Link logs to traces!
		)
	}
}
