// Package http manages the transport layer of the application, initializing the HTTP server wrapper and routing requests.
package http

import (
	"net/http" // Provides http.Server and timeout fields.
	"time"     // Used to specify durations.

	"ecommerce/internal/config" // Read port from config.
)

// NewServer configures and returns an http.Server instance wrapping the HTTP handler (Gin Engine).
// It applies network timeout thresholds (ReadHeaderTimeout, ReadTimeout, WriteTimeout, IdleTimeout)
// to ensure resource conservation and prevent Denial of Service (DoS) attacks, such as Slowloris.
// Principle: Applying sensible connection timeouts at the application layer protects the system from stuck clients.
func NewServer(cfg config.Config, handler http.Handler) *http.Server {

	return &http.Server{
		Addr: ":" + cfg.APIPort, // Listen on configured port.
		Handler: handler,        // Use Gin router as the handler.

		ReadHeaderTimeout: 5 * time.Second, // Max time to read request headers.
		ReadTimeout:       15 * time.Second, // Max time to read entire request.
		WriteTimeout:      15 * time.Second, // Max time to write response.
		IdleTimeout:       60 * time.Second, // Keep-alive idle timeout.
	}
	
}
