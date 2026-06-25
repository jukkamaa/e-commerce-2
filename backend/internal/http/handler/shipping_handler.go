package handler

import (
	"net/http"

	"ecommerce/internal/service"

	"github.com/gin-gonic/gin"
)

// ShippingHandler exposes HTTP endpoints for shipping methods.
type ShippingHandler struct {
	svc *service.ShippingService
}

// NewShippingHandler constructs a new ShippingHandler.
func NewShippingHandler(svc *service.ShippingService) *ShippingHandler {
	return &ShippingHandler{svc: svc}
}

// List handles GET /api/v1/shipping-methods
func (h *ShippingHandler) List(c *gin.Context) {
	methods, err := h.svc.ListActive(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list shipping methods"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": methods})
}
