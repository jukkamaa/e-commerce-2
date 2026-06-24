package domain

import "time"

// Address represents a physical mailing or billing address.
// Sensitive fields like FullName, Line1, Line2, City, Region, PostalCode, Country, and Phone
// will be encrypted at-rest using Application-Level encryption before persistence in the database.
type Address struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	FullName   string     `json:"full_name"`
	Line1      string     `json:"line1"`
	Line2      *string    `json:"line2,omitempty"`
	City       string     `json:"city"`
	Region     *string    `json:"region,omitempty"`
	PostalCode string     `json:"postal_code"`
	Country    string     `json:"country"`
	Phone      *string    `json:"phone,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}
