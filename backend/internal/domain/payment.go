package domain

import "time"

// CardNetworkMetadata contains details about the card used for payment.
type CardNetworkMetadata struct {
	Brand    string `json:"brand"`
	Last4    string `json:"last4"`
	ExpMonth int    `json:"exp_month"`
	ExpYear  int    `json:"exp_year"`
}

// Payment represents a transaction record for an order.
// Sensitive fields like ProviderRef, CustomerEmail, and CardNetworkMetadata
// will be encrypted at-rest using Application-Level encryption.
type Payment struct {
	ID                  string               `json:"id"`
	OrderID             string               `json:"order_id"`
	Provider            string               `json:"provider"`
	ProviderRef         *string              `json:"provider_ref,omitempty"`
	Status              string               `json:"status"`
	FailureReason       *string              `json:"failure_reason,omitempty"`
	CustomerEmail       *string              `json:"customer_email,omitempty"`
	CardNetworkMetadata *CardNetworkMetadata `json:"card_network_metadata,omitempty"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
}
