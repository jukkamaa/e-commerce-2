// Package main is the entry point for the e-commerce B2C API server.
// It handles initialization of configuration, database connections, OpenTelemetry tracing,
// router configuration, HTTP server startup, and graceful shutdown handling.
package main

import (
	"context"   // Provides context support for cancellations, deadlines, request-scoped values.
	"log"       // Simple logging to stdout/stderr.
	"net/http"  // Used for HTTP server types and errors.
	"os"        // OS primitives (signals, env, etc.).
	"os/signal" // Helps us listen to CTRL+C / termination signals.
	"syscall"   // Provides system call constants like SIGTERM.
	"time"      // Timeouts and durations.

	"ecommerce/internal/config"        // Our own package that loads environment config.
	"ecommerce/internal/db"            // Our own package that connects to Postgres.
	ihttp "ecommerce/internal/http"    // Alias import: avoid name collision with net/http; our http package is internal/http.
	"ecommerce/internal/observability" // Tracing setup.
)

// main is the application entry point.
// It initializes configuration, sets up PostgreSQL database connection pools,
// sets up OpenTelemetry tracing with Tempo, configures routes and middleware,
// and starts the HTTP server on the configured port. It blocks until a SIGINT
// or SIGTERM signal is received, triggering a graceful shutdown with a 5-second timeout.
func main() {

	cfg := config.Load() // Load configuration from environment variables into a strongly-typed struct.

	// Create a root context that will be cancelled when we receive OS interrupt signals.
	// Principle: this allows graceful shutdown (stop server, close DB) when user presses CTRL+C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop() // Ensure we stop signal listening and free resources when main exits.

	// Connect to Postgres and build a connection pool.
	// Principle: a pool reuses DB connections efficiently rather than opening a new one per request.
	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil { // If DB connection fails, we cannot run the API.
		log.Fatalf("db connect failed: %v", err) // Fatal logs and exits with non-zero status.
	}
	defer pool.Close() // Ensure connections are closed when program exits.

	// Initialize OpenTelemetry Tracer
	// Logs traces to Tempo (via OTLP HTTP)
	tp, err := observability.InitTracer(ctx, "ecommerce-api", "tempo:4318")
	if err != nil {
		log.Printf("failed to init tracer: %v", err)
	} else {
		// Ensure tracer flushes pending spans before exit
		defer func() {
			if err := tp.Shutdown(context.Background()); err != nil {
				log.Printf("failed to shutdown tracer: %v", err)
			}
		}()
	}

	// Create the HTTP router (Gin engine) with all routes and middleware.
	router := ihttp.NewRouter(cfg, pool)

	// Create the HTTP server wrapper with sensible timeouts.
	srv := ihttp.NewServer(cfg, router)

	// Start server in a goroutine so main can keep waiting for shutdown signals.
	go func() {

		log.Printf("api listening on :%s", cfg.APIPort) // Print which port we listen on.

		// ListenAndServe blocks until server stops; it returns an error when stopped.
		if err := srv.ListenAndServe(); err != nil {

			// http.ErrServerClosed is a normal error on graceful shutdown; other errors are unexpected.
			if err != http.ErrServerClosed {
				log.Printf("server stopped unexpectedly: %v", err) // Log unexpected shutdown reason.
			}

		}
	}()

	<-ctx.Done() // Block here until a shutdown signal arrives (context cancelled).

	// Create a new context with a 5 second deadline for shutdown.
	// Principle: we don't want shutdown to hang forever if something is stuck.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel() // Ensure the timeout context is cleaned up.

	_ = srv.Shutdown(shutdownCtx)        // Ask HTTP server to stop accepting connections and finish active requests.
	log.Println("api shutdown complete") // Confirm shutdown finished.
}
