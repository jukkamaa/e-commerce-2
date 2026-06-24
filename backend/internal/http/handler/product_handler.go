// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"errors" // Added for error checking
	"net/http"
	"strconv"

	"ecommerce/internal/domain"
	"ecommerce/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ProductHandler coordinates HTTP request/response handling for product-related features.
// It parses parameters, formats response envelopes, and delegates business operations to ProductService.
type ProductHandler struct {
	svc *service.ProductService // Injected service layer component for product operations.
}

// NewProductHandler acts as a constructor function to instantiate a ProductHandler with its service dependency.
func NewProductHandler(svc *service.ProductService) *ProductHandler {
	return &ProductHandler{svc: svc}
}

// List handles the HTTP GET request on `/api/v1/products`.
// It extracts and validates search and filter query parameters from the request URL:
// - `category_id`: Filter by product category UUID.
// - `q`: Search query matching product text columns (name/description).
// - `min_price` and `max_price`: Parse numeric price range filters.
// - `sort`: Select product ordering option (e.g. "price_asc", "price_desc", "newest").
// - `brand`: Filter products by brand name.
// - `min_rating`: Parse numeric minimum average customer rating filter.
// It passes the filter structure to the service layer and returns a list wrapped in a standardized JSON payload.
func (h *ProductHandler) List(c *gin.Context) {
	var filter domain.ProductFilter

	// Match the frontend query parameter names
	filter.CategoryID = c.Query("category_id")
	filter.Query = c.Query("q")

	if minPriceStr := c.Query("min_price"); minPriceStr != "" {
		if v, err := strconv.ParseFloat(minPriceStr, 64); err == nil {
			filter.MinPrice = v
		}
	}

	if maxPriceStr := c.Query("max_price"); maxPriceStr != "" {
		if v, err := strconv.ParseFloat(maxPriceStr, 64); err == nil {
			filter.MaxPrice = v
		}
	}

	// Capture sort parameter
	filter.Sort = c.Query("sort")

	// Capture brand and min_rating parameters
	filter.Brand = c.Query("brand")
	if minRatingStr := c.Query("min_rating"); minRatingStr != "" {
		if v, err := strconv.ParseFloat(minRatingStr, 64); err == nil {
			filter.MinRating = v
		}
	}

	items, err := h.svc.List(c.Request.Context(), filter)
	if err != nil {
		// Technical errors get 500
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list products"})
		return
	}

	// Returning a wrapped object allows for future metadata like "total_count"
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetByID handles the HTTP GET request on `/api/v1/products/:id`.
// It validates that the `:id` parameter matches a valid UUID format. If valid,
// it invokes the service layer to fetch the product. If the product is not found,
// it responds with a 404 Not Found error. Database or system errors return a 500 error.
func (h *ProductHandler) GetByID(c *gin.Context) {
	id := c.Param("id")

	if _, err := uuid.Parse(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id format"})
		return
	}

	p, err := h.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		// Elite level: Check specifically for domain.ErrNotFound
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
			return
		}

		// Real database or connection errors get 500
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, p)
}

// ListBrands handles the HTTP GET request on `/api/v1/products/brands`.
// It fetches a list of unique product brands currently available in the catalog database
// and returns them as a JSON list envelope.
func (h *ProductHandler) ListBrands(c *gin.Context) {
	brands, err := h.svc.ListBrands(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list brands"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": brands})
}

// GetSuggestions handles the HTTP GET request on `/api/v1/products/suggestions`.
// It extracts the `q` query parameter and queries the service layer to return auto-complete matching suggestions
// based on product names. If `q` is empty, it returns a blank items list immediately.
func (h *ProductHandler) GetSuggestions(c *gin.Context) {
	q := c.Query("q")
	if q == "" {
		c.JSON(http.StatusOK, gin.H{"items": []string{}})
		return
	}
	suggestions, err := h.svc.GetSuggestions(c.Request.Context(), q)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get suggestions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": suggestions})
}
