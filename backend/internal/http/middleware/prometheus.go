// Package middleware defines custom HTTP server middlewares to intercepts and decorate HTTP requests
// with tracing, logging, metrics, CORS, and authentication details.
package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// httpDuration tracks latency of all HTTP requests processed by Gin router.
	// It is registered as a Prometheus histogram vector that segments requests by the URL route path,
	// HTTP method, and response status code. Uses standard default buckets.
	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Duration of HTTP requests in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"path", "method", "status"})
)

// Prometheus returns a Gin HandlerFunc middleware that observes execution duration metrics for HTTP requests.
// It records request latency in seconds using the high-precision `time.Now()` timer before and after the handler chain runs.
// It skips recording health checks (/healthz) and metric endpoints (/metrics) to prevent monitoring noise from skewing data.
// Metric data is recorded in the `httpDuration` Prometheus histogram vector.
func Prometheus() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		path := c.FullPath()
		if path == "" {
			path = "unknown"
		}

		// Ignore monitoring health check and metric scrapes to keep dashboards clean
		if path == "/healthz" || path == "/metrics" {
			return
		}

		method := c.Request.Method
		status := strconv.Itoa(c.Writer.Status())

		// Record observation in histogram vector
		httpDuration.WithLabelValues(path, method, status).Observe(time.Since(start).Seconds())
	}
}
