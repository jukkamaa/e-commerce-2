// Package domain defines pure business models (domain objects) and domain errors,
// independent of databases, transport layers, or external integrations.
package domain

import (
	"errors" // For defining standard domain errors
	"time"   // Time fields for created/updated timestamps.
)

// Standard domain errors returned by services and repositories when operations fail.
var (
	// ErrNotFound indicates that the requested domain resource could not be found.
	ErrNotFound = errors.New("resource not found")
	// ErrInternal indicates an unexpected server-side error occurred.
	ErrInternal = errors.New("internal system error")
)

// ProductImage represents metadata and URLs for images associated with a Product.
type ProductImage struct {
	ID     string `json:"id"`      // Unique identifier of the product image (UUID).
	URL    string `json:"url"`     // The HTTP URL pointing to the hosted image asset.
	IsMain bool   `json:"is_main"` // Boolean indicating if this is the primary image for the product.
}

// Product is the domain model representing a physical or digital item sold on the platform.
// Principle: Domain models represent "what the system knows", decoupled from DB schemas or HTTP payloads.
type Product struct {
	ID          string         `json:"id"`                    // Unique identifier (UUID).
	Name        string         `json:"name"`                  // The name of the product.
	Description string         `json:"description"`           // Markdown or HTML description text.
	Price       string         `json:"price"`                 // Numeric price stored as a string to avoid IEEE-754 floating-point rounding issues.
	StockQty    int            `json:"stock_qty"`             // Available inventory quantity in warehouse.
	CategoryID  *string        `json:"category_id,omitempty"` // UUID referencing the product category. Nullable.
	Brand       *string        `json:"brand,omitempty"`       // Manufacturer or brand name. Nullable.
	Attributes  map[string]any `json:"attributes"`            // Key-value attributes (stored as jsonb in PostgreSQL).
	
	// Metric weights and dimensions.
	WeightMetric *float64 `json:"weight_metric,omitempty"` // Weight of the item in kilograms (kg).
	WidthMetric  *float64 `json:"width_metric,omitempty"`  // Width of the item in centimeters (cm).
	HeightMetric *float64 `json:"height_metric,omitempty"` // Height of the item in centimeters (cm).
	DepthMetric  *float64 `json:"depth_metric,omitempty"`  // Depth of the item in centimeters (cm).

	// Imperial weights and dimensions.
	WeightImperial *float64 `json:"weight_imperial,omitempty"` // Weight of the item in pounds (lbs).
	WidthImperial  *float64 `json:"width_imperial,omitempty"`  // Width of the item in inches (in).
	HeightImperial *float64 `json:"height_imperial,omitempty"` // Height of the item in inches (in).
	DepthImperial  *float64 `json:"depth_imperial,omitempty"`  // Depth of the item in inches (in).

	// Review metrics
	AvgRating float64 `json:"avg_rating"` // Computed average customer rating from 1.0 to 5.0.

	Images    []ProductImage `json:"images"`     // Collection of images displaying the product.
	CreatedAt time.Time      `json:"created_at"` // Timestamp when the product record was created.
	UpdatedAt time.Time      `json:"updated_at"` // Timestamp when the product record was last updated.
}

// ProductFilter encapsulates parameters used to query, search, and page through products.
// It is mapped from HTTP query parameters and processed in the repository layer to build dynamic SQL.
type ProductFilter struct {
	CategoryID string  // Filter products belonging to a specific category UUID.
	MinPrice   float64 // Minimum price threshold.
	MaxPrice   float64 // Maximum price threshold.
	Query      string  // Search term matched against product name and description (tsvector).
	Sort       string  // Ordering method: "price_asc", "price_desc", "newest".
	Brand      string  // Filter products matching a specific brand name.
	MinRating  float64 // Minimum average rating constraint (e.g., 4.0 and above).
}
