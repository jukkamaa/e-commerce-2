// Package domain defines pure business models (domain objects) and domain errors,
// independent of databases, transport layers, or external integrations.
package domain

import (
	"time" // For timestamps.
)

// Cart is the domain model representing a guest or user shopping cart.
type Cart struct {
	ID        string     `json:"id"`                  // Unique identifier (UUID).
	UserID    *string    `json:"user_id,omitempty"`   // User ID if authenticated. Nullable.
	CartToken *string    `json:"cart_token,omitempty"` // Guest token if unauthenticated. Nullable.
	CreatedAt time.Time  `json:"created_at"`          // Timestamp when the cart record was created.
	UpdatedAt time.Time  `json:"updated_at"`          // Timestamp when the cart record was last updated.
	Items     []CartItem `json:"items"`               // Collection of items in the cart.
}

// CartItem represents a single product type in a Cart.
type CartItem struct {
	ID              string  `json:"id"`                         // Unique identifier of the cart item (UUID).
	CartID          string  `json:"cart_id"`                    // Cart ID referencing the parent cart.
	ProductID       string  `json:"product_id"`                 // Product ID referencing the item sold.
	Qty             int     `json:"qty"`                        // Quantity of the product.
	UnitPrice       string  `json:"unit_price"`                 // Saved price per unit of the item (string representation for decimal precision).
	ProductName     string  `json:"product_name,omitempty"`     // Joined product name.
	ProductPrice    string  `json:"product_price,omitempty"`    // Joined product price (current catalog price).
	ProductImageURL *string `json:"thumbnail_url,omitempty"`    // Joined product primary image URL.
	Subtotal        string  `json:"subtotal,omitempty"`        // Calculated subtotal (qty * unitPrice).
}
