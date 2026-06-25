package tests

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestRabbitMQ_DLQ_Routing(t *testing.T) {
	rabbitmqURL := "amqp://app:app@localhost:5672/"

	// 1. Attempt to connect to local RabbitMQ. Skip if not running on host.
	conn, err := amqp.Dial(rabbitmqURL)
	if err != nil {
		t.Skipf("Skipping RabbitMQ DLQ integration test: broker connection failed: %v", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("Failed to open channel: %v", err)
	}
	defer ch.Close()

	// 2. Declare an isolated test topology to avoid interference with running app container
	testExchange := "test.commerce.events"
	testDLX := "test.commerce.dlx"
	testQueue := "test.payment.status"
	testDLQ := "test.commerce.dlq"

	// Declare test main exchange (topic)
	err = ch.ExchangeDeclare(testExchange, "topic", false, true, false, false, nil)
	if err != nil {
		t.Fatalf("Failed to declare test exchange: %v", err)
	}
	defer ch.ExchangeDelete(testExchange, false, false)

	// Declare test DLX (fanout)
	err = ch.ExchangeDeclare(testDLX, "fanout", false, true, false, false, nil)
	if err != nil {
		t.Fatalf("Failed to declare test DLX: %v", err)
	}
	defer ch.ExchangeDelete(testDLX, false, false)

	// Declare test active queue with DLX redirect arguments
	dlxArgs := amqp.Table{
		"x-dead-letter-exchange": testDLX,
	}
	_, err = ch.QueueDeclare(testQueue, false, true, false, false, dlxArgs)
	if err != nil {
		t.Fatalf("Failed to declare test queue: %v", err)
	}
	defer ch.QueueDelete(testQueue, false, false, false)

	// Declare test DLQ
	_, err = ch.QueueDeclare(testDLQ, false, true, false, false, nil)
	if err != nil {
		t.Fatalf("Failed to declare test DLQ: %v", err)
	}
	defer ch.QueueDelete(testDLQ, false, false, false)

	// Bind active queue to test exchange
	err = ch.QueueBind(testQueue, "payment.status", testExchange, false, nil)
	if err != nil {
		t.Fatalf("Failed to bind test queue: %v", err)
	}

	// Bind DLQ to DLX
	err = ch.QueueBind(testDLQ, "", testDLX, false, nil)
	if err != nil {
		t.Fatalf("Failed to bind test DLQ: %v", err)
	}

	// 3. Purge the DLQ queue first to ensure a clean state
	_, err = ch.QueuePurge(testDLQ, false)
	if err != nil {
		t.Fatalf("Failed to purge DLQ: %v", err)
	}

	// 4. Connect consumer to the isolated test queue using a helper/wrapper
	failingHandlerCalled := make(chan bool, 1)
	msgs, err := ch.Consume(testQueue, "", false, false, false, false, nil)
	if err != nil {
		t.Fatalf("Failed to consume test queue: %v", err)
	}

	go func() {
		for d := range msgs {
			failingHandlerCalled <- true
			// Reject with requeue=false to trigger DLX routing
			_ = d.Nack(false, false)
		}
	}()

	// 5. Publish a test payload
	testPayload := map[string]string{
		"message": "test-dlq-routing-payload-value",
	}
	body, _ := json.Marshal(testPayload)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = ch.PublishWithContext(
		ctx,
		testExchange,
		"payment.status",
		false,
		false,
		amqp.Publishing{
			ContentType: "application/json",
			Body:        body,
		},
	)
	if err != nil {
		t.Fatalf("Failed to publish: %v", err)
	}

	// 6. Wait for the handler to be called
	select {
	case <-failingHandlerCalled:
		// Handler was called and returned error, triggering Nack(false, false)
	case <-time.After(5 * time.Second):
		t.Fatalf("Timed out waiting for consumer to process message")
	}

	// 7. Verify the message is routed to the Dead Letter Queue
	var msg *amqp.Delivery
	for i := 0; i < 10; i++ {
		time.Sleep(300 * time.Millisecond)
		d, ok, err := ch.Get(testDLQ, false)
		if err != nil {
			t.Fatalf("Failed to inspect DLQ: %v", err)
		}
		if ok {
			msg = &d
			break
		}
	}

	if msg == nil {
		t.Fatalf("Expected failed message to be routed to commerce.dlq, but queue was empty")
	}

	// Acknowledge the message so it's cleaned from DLQ
	_ = msg.Ack(false)

	// 8. Verify message content matches
	var received map[string]string
	if err := json.Unmarshal(msg.Body, &received); err != nil {
		t.Fatalf("Failed to unmarshal received body: %v", err)
	}

	if received["message"] != "test-dlq-routing-payload-value" {
		t.Errorf("Unexpected body content in DLQ: got %v", received)
	}
}
