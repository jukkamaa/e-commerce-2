// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"ecommerce/internal/service"
	"net/http"
	"github.com/gin-gonic/gin"
)

// CategoryHandler receives HTTP requests related to product categories and returns corresponding response envelopes.
// Principle: Handles presentation layer logic, delegating actual data processing to CategoryService.
type CategoryHandler struct {
	svc *service.CategoryService // Injected service layer component managing category queries.
}

// NewCategoryHandler acts as a constructor function to instantiate a CategoryHandler with its service dependency.
func NewCategoryHandler(svc *service.CategoryService) *CategoryHandler {
	return &CategoryHandler{svc: svc}
}

// List handles the HTTP GET request on `/api/v1/categories`.
// It calls the service layer to retrieve all product categories, returning a structured JSON array under the "items" key.
// In the event of a database query failure, it yields an HTTP 500 Internal Server Error back to the client.
func (h *CategoryHandler) List(c *gin.Context) {
	categories, err := h.svc.List(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list categories"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": categories})
}