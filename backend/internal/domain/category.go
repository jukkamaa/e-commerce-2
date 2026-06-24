// Package domain defines pure business models (domain objects) and domain errors.
package domain

import "time"

// Category represents a product category, allowing hierarchical structuring of products.
// Principle: Categories help organize products for easier navigation, supporting parent-child relations.
type Category struct {
	ID        string    `json:"id"`                  // Unique identifier of the category (UUID).
	Name      string    `json:"name"`                // Human-readable name of the category.
	ParentID  *string   `json:"parent_id,omitempty"` // Parent category ID UUID. Null for root-level categories.
	CreatedAt time.Time `json:"created_at"`          // Timestamp when the category was created.
	UpdatedAt time.Time `json:"updated_at"`          // Timestamp when the category was last updated.
}
