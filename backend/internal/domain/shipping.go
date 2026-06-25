package domain

// ShippingMethod represents a shipping rate and carrier option.
type ShippingMethod struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Price         string `json:"price"` // Stored as a string to avoid IEEE-754 precision issues, matching product prices.
	EstimatedDays int    `json:"estimated_days"`
	Active        bool   `json:"active"`
}
