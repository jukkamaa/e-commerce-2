package queue

import "context"

// EventBus defines the message broker operations for publishing and subscribing to events.
type EventBus interface {
	Publish(ctx context.Context, exchange string, routingKey string, payload any) error
	Subscribe(queueName string, exchange string, routingKey string, handler func(ctx context.Context, body []byte) error) error
	Close() error
}

// PaymentStatusEvent is published when a payment's final status is determined by Stripe.
type PaymentStatusEvent struct {
	OrderID       string  `json:"order_id"`
	PaymentStatus string  `json:"payment_status"` // "SUCCESS" or "FAILURE"
	CustomerEmail string  `json:"customer_email"`
	CartToken     *string `json:"cart_token,omitempty"`
}

// EmailNotificationEvent is published when an email needs to be dispatched to a customer.
type EmailNotificationEvent struct {
	EmailType     string `json:"email_type"` // "ORDER_CONFIRMATION" or "PAYMENT_FAILED"
	ToEmail       string `json:"to_email"`
	OrderID       string `json:"order_id"`
	PaymentStatus string `json:"payment_status"`
}
