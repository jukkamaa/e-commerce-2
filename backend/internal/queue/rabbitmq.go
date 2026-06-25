package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// AMQPHeaderCarrier wraps amqp.Table to implement OpenTelemetry's propagation.TextMapCarrier interface.
// This allows tracing context (such as traceparent) to be injected/extracted to/from RabbitMQ headers.
type AMQPHeaderCarrier map[string]any

// Get retrieves the value associated with the given key.
func (a AMQPHeaderCarrier) Get(key string) string {
	if val, ok := a[key]; ok {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return ""
}

// Set stores the key-value pair in the carrier map.
func (a AMQPHeaderCarrier) Set(key string, value string) {
	a[key] = value
}

// Keys returns a slice of all keys in the carrier map.
func (a AMQPHeaderCarrier) Keys() []string {
	keys := make([]string, 0, len(a))
	for k := range a {
		keys = append(keys, k)
	}
	return keys
}

// RealRabbitMQBus is a concrete implementation of EventBus using RabbitMQ.
type RealRabbitMQBus struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	url     string
}

// NewRabbitMQBus establishes connection, creates a channel, and sets up topology with reconnection retries.
func NewRabbitMQBus(url string) (*RealRabbitMQBus, error) {
	var conn *amqp.Connection
	var err error

	// Retry connection up to 10 times with a 3-second sleep to handle slow starts under Docker Compose
	for i := 1; i <= 10; i++ {
		conn, err = amqp.Dial(url)
		if err == nil {
			log.Printf("Successfully connected to RabbitMQ on attempt %d", i)
			break
		}
		log.Printf("Failed to connect to RabbitMQ (attempt %d/10): %v. Retrying in 3 seconds...", i, err)
		time.Sleep(3 * time.Second)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to connect to rabbitmq after 10 attempts: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to open a channel: %w", err)
	}

	bus := &RealRabbitMQBus{
		conn:    conn,
		channel: ch,
		url:     url,
	}

	if err := bus.declareTopology(); err != nil {
		bus.Close()
		return nil, fmt.Errorf("failed to declare rabbitmq topology: %w", err)
	}

	return bus, nil
}

// declareTopology sets up the exchanges, dead-letter routes, queues and bindings.
func (b *RealRabbitMQBus) declareTopology() error {
	// 1. Declare Main Exchange (commerce.events - Topic)
	err := b.channel.ExchangeDeclare(
		"commerce.events", // name
		"topic",           // type
		true,              // durable
		false,             // auto-deleted
		false,             // internal
		false,             // no-wait
		nil,               // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare main exchange: %w", err)
	}

	// 2. Declare Dead Letter Exchange (commerce.dlx - Fanout)
	err = b.channel.ExchangeDeclare(
		"commerce.dlx", // name
		"fanout",       // type
		true,           // durable
		false,          // auto-deleted
		false,          // internal
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare dead-letter exchange: %w", err)
	}

	// Arguments to redirect failed messages to Dead Letter Exchange
	dlxArgs := amqp.Table{
		"x-dead-letter-exchange": "commerce.dlx",
	}

	// 3. Declare active payment.status queue with DLX config
	_, err = b.channel.QueueDeclare(
		"payment.status", // name
		true,             // durable
		false,            // delete when unused
		false,            // exclusive
		false,            // no-wait
		dlxArgs,          // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare payment.status queue: %w", err)
	}

	// 4. Declare active email.notifications queue with DLX config
	_, err = b.channel.QueueDeclare(
		"email.notifications", // name
		true,                  // durable
		false,                 // delete when unused
		false,                 // exclusive
		false,                 // no-wait
		dlxArgs,               // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare email.notifications queue: %w", err)
	}

	// 5. Declare Dead Letter Queue (commerce.dlq)
	_, err = b.channel.QueueDeclare(
		"commerce.dlq", // name
		true,           // durable
		false,          // delete when unused
		false,          // exclusive
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare commerce.dlq queue: %w", err)
	}

	// 6. Bind payment.status queue to commerce.events
	err = b.channel.QueueBind(
		"payment.status",  // queue name
		"payment.status",  // routing key
		"commerce.events", // exchange
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind payment.status queue: %w", err)
	}

	// 7. Bind email.notifications queue to commerce.events
	err = b.channel.QueueBind(
		"email.notifications",  // queue name
		"email.notifications",  // routing key
		"commerce.events",      // exchange
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind email.notifications queue: %w", err)
	}

	// 8. Bind commerce.dlq to commerce.dlx
	err = b.channel.QueueBind(
		"commerce.dlq", // queue name
		"",             // routing key (fanout exchange ignores key, but we bind with empty)
		"commerce.dlx", // exchange
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind commerce.dlq queue: %w", err)
	}

	return nil
}

// Publish serializes the payload to JSON and publishes it to the specified exchange and routing key.
// It automatically injects the OpenTelemetry tracing context into the RabbitMQ message headers.
func (b *RealRabbitMQBus) Publish(ctx context.Context, exchange string, routingKey string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal publish payload: %w", err)
	}

	// Create headers table and inject tracing context from Go's context.Context
	headers := make(amqp.Table)
	otel.GetTextMapPropagator().Inject(ctx, AMQPHeaderCarrier(headers))

	err = b.channel.PublishWithContext(
		ctx,
		exchange,
		routingKey,
		false, // mandatory
		false, // immediate
		amqp.Publishing{
			Headers:      headers,
			ContentType:  "application/json",
			Body:         body,
			DeliveryMode: amqp.Persistent, // Persistent delivery mode
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// Subscribe launches a background goroutine consuming messages from a queue and passing them to a handler.
// It extracts incoming OpenTelemetry tracing context from the AMQP headers and wraps execution in a consumer span.
func (b *RealRabbitMQBus) Subscribe(queueName string, exchange string, routingKey string, handler func(ctx context.Context, body []byte) error) error {
	msgs, err := b.channel.Consume(
		queueName, // queue
		"",        // consumer tag (auto-generated)
		false,     // auto-ack (we manually ack/nack)
		false,     // exclusive
		false,     // no-local
		false,     // no-wait
		nil,       // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer for %s: %w", queueName, err)
	}

	go func() {
		for d := range msgs {
			// Extract trace context from d.Headers
			ctx := context.Background()
			if d.Headers != nil {
				ctx = otel.GetTextMapPropagator().Extract(ctx, AMQPHeaderCarrier(d.Headers))
			}

			// Start a consumer span to trace queue consumption
			tr := otel.Tracer("rabbitmq-consumer")
			var span trace.Span
			ctx, span = tr.Start(ctx, fmt.Sprintf("rabbitmq.consume %s", queueName))

			err := handler(ctx, d.Body)
			if err != nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
				log.Printf("Queue consumer error processing message on queue %s: %v. Rejecting message to DLX.", queueName, err)
				// Nack message with multiple=false, requeue=false.
				// This causes RabbitMQ to route the failed message to DLX.
				if nackErr := d.Nack(false, false); nackErr != nil {
					log.Printf("Failed to Nack message: %v", nackErr)
				}
			} else {
				span.SetStatus(codes.Ok, "success")
				if ackErr := d.Ack(false); ackErr != nil {
					log.Printf("Failed to Ack message: %v", ackErr)
				}
			}
			span.End()
		}
	}()

	return nil
}

// Close cleans up connections and channels.
func (b *RealRabbitMQBus) Close() error {
	if b.channel != nil {
		b.channel.Close()
	}
	if b.conn != nil {
		return b.conn.Close()
	}
	return nil
}
