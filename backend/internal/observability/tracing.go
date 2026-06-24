// Package observability handles system telemetry, including initializing and configuring
// OpenTelemetry (OTel) tracer providers to export tracing data to collectors like Grafana Tempo.
package observability

import (
	"context"
	"log"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
)

// InitTracer configures and initializes the OpenTelemetry (OTel) TracerProvider.
// It sets up:
// 1. An OTLP HTTP trace exporter pointing to the collectorURL (e.g. Tempo collector) over an insecure connection.
// 2. An OTel Resource mapping metadata attributes, specifically setting the Service Name.
// 3. A TracerProvider using batch span processors to optimize network request scheduling.
// 4. Global runtime parameters (Tracer Provider and W3C TraceContext propagators) to allow automated telemetry tracing.
func InitTracer(ctx context.Context, serviceName string, collectorURL string) (*sdktrace.TracerProvider, error) {
	// 1. Create OTLP Exporter (HTTP)
	// Tempo is listening on port 4318 for HTTP.
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint(collectorURL),
		otlptracehttp.WithInsecure(), // Dev only: disable TLS
	)
	if err != nil {
		return nil, err
	}

	// 2. Create Resource (metadata about this service)
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String(serviceName),
		),
	)
	if err != nil {
		return nil, err
	}

	// 3. Create Tracer Provider
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter), // Send spans in batches for performance
		sdktrace.WithResource(res),
	)

	// 4. Set Global Provider and Propagator
	// This allows libraries (like otelgin) to find the tracer automatically.
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, // W3C Trace Context
		propagation.Baggage{},
	))

	log.Printf("Observability: Tracer initialized for %s -> %s", serviceName, collectorURL)
	return tp, nil
}
