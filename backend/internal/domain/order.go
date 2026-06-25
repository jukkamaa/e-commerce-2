package domain

import "time"

// Order represents an order placed by a guest or registered user.
type Order struct {
	ID            string    `json:"id"`
	UserID        *string   `json:"user_id,omitempty"`
	GuestEmail    *string   `json:"guest_email,omitempty"`
	Status        string    `json:"status"`
	Currency      string    `json:"currency"`
	Subtotal      string    `json:"subtotal"`
	ShippingTotal string    `json:"shipping_total"`
	TaxTotal      string    `json:"tax_total"`
	GrandTotal    string    `json:"grand_total"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// OrderItem represents a single product line item inside an order.
type OrderItem struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"order_id"`
	ProductID string    `json:"product_id"`
	Qty       int       `json:"qty"`
	UnitPrice string    `json:"unit_price"`
	CreatedAt time.Time `json:"created_at"`
}
