// Package observability handles system telemetry, including initializing and configuring
// OpenTelemetry (OTel) tracer providers and declaring Prometheus metrics.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// CheckoutStartedTotal tracks the total number of checkout flows initiated by users/guests.
	// This counter is incremented when the order creation endpoint (POST /api/v1/orders) is hit.
	CheckoutStartedTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ecommerce_checkout_started_total",
		Help: "Total number of checkout flows started by customers.",
	})

	// PaymentProcessedTotal tracks the total number of processed payment attempts.
	// It is labeled by:
	// - "status": either "success" or "failed" to denote outcome.
	// - "provider": "stripe" (or other payment providers in the future).
	PaymentProcessedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ecommerce_payment_processed_total",
		Help: "Total number of payment transactions processed, partitioned by status and payment provider.",
	}, []string{"status", "provider"})

	// OrderProcessingLatency tracks the duration of asynchronous queue processing.
	// It measures the time elapsed from when the payment status consumer picks up the event
	// to when order statuses are updated, stock is decremented, and carts are cleared.
	OrderProcessingLatency = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "ecommerce_order_processing_latency_seconds",
		Help:    "Asynchronous order fulfillment/processing latency in seconds.",
		Buckets: prometheus.DefBuckets, // Uses standard default buckets: .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10
	})
)
