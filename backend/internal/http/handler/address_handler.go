package handler

import (
	"errors"
	"net/http"

	"ecommerce/internal/domain"
	"ecommerce/internal/service"
	"ecommerce/internal/util"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// AddressHandler handles HTTP endpoints for managing user address book.
type AddressHandler struct {
	svc *service.AddressService
}

// NewAddressHandler constructs a new AddressHandler.
func NewAddressHandler(svc *service.AddressService) *AddressHandler {
	return &AddressHandler{svc: svc}
}

// SaveAddressRequest defines the schema for creating or updating an address.
type SaveAddressRequest struct {
	FullName   string  `json:"full_name" binding:"required"`
	Line1      string  `json:"line1" binding:"required"`
	Line2      *string `json:"line2,omitempty"`
	City       string  `json:"city" binding:"required"`
	Region     *string `json:"region,omitempty"`
	PostalCode string  `json:"postal_code" binding:"required"`
	Country    string  `json:"country" binding:"required"`
	Phone      *string `json:"phone,omitempty"`
}

// List handles GET /api/v1/addresses
func (h *AddressHandler) List(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	addresses, err := h.svc.ListByUserID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list addresses"})
		return
	}

	c.JSON(http.StatusOK, addresses)
}

// Create handles POST /api/v1/addresses
func (h *AddressHandler) Create(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req SaveAddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Validation checks
	if err := h.validateAddressFields(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	addr := &domain.Address{
		UserID:     userID,
		FullName:   req.FullName,
		Line1:      req.Line1,
		Line2:      req.Line2,
		City:       req.City,
		Region:     req.Region,
		PostalCode: req.PostalCode,
		Country:    req.Country,
		Phone:      req.Phone,
	}

	id, err := h.svc.Create(c.Request.Context(), addr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save address"})
		return
	}

	addr.ID = id
	c.JSON(http.StatusCreated, addr)
}

// Update handles PUT /api/v1/addresses/:id
func (h *AddressHandler) Update(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	addressID := c.Param("id")
	if _, err := uuid.Parse(addressID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address id format"})
		return
	}

	var req SaveAddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Validation checks
	if err := h.validateAddressFields(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify that address exists and belongs to the user
	existing, err := h.svc.GetByID(c.Request.Context(), addressID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "address not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify address"})
		return
	}

	if existing.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	addr := &domain.Address{
		ID:         addressID,
		UserID:     userID,
		FullName:   req.FullName,
		Line1:      req.Line1,
		Line2:      req.Line2,
		City:       req.City,
		Region:     req.Region,
		PostalCode: req.PostalCode,
		Country:    req.Country,
		Phone:      req.Phone,
	}

	err = h.svc.Update(c.Request.Context(), addr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update address"})
		return
	}

	c.JSON(http.StatusOK, addr)
}

// Delete handles DELETE /api/v1/addresses/:id
func (h *AddressHandler) Delete(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	addressID := c.Param("id")
	if _, err := uuid.Parse(addressID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address id format"})
		return
	}

	// Verify that address exists and belongs to the user
	existing, err := h.svc.GetByID(c.Request.Context(), addressID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "address not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify address"})
		return
	}

	if existing.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	err = h.svc.Delete(c.Request.Context(), addressID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete address"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "address deleted successfully"})
}

func (h *AddressHandler) validateAddressFields(req SaveAddressRequest) error {
	if !util.IsValidCountryCode(req.Country) {
		return errors.New("Invalid ISO 2-letter country code (e.g., US, FI, DE)")
	}
	if !util.IsValidPostalCode(req.PostalCode, req.Country) {
		return errors.New("Invalid postal code format for the selected country")
	}
	if req.Phone != nil && *req.Phone != "" {
		if !util.IsValidPhone(*req.Phone) {
			return errors.New("Invalid phone number format or length")
		}
	}
	return nil
}
