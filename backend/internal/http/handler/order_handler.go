package handler

import (
	"errors"
	"net/http"
	"strings"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
	"ecommerce/internal/observability"
	"ecommerce/internal/repo"
	"ecommerce/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// OrderHandler exposes HTTP endpoints for placing orders and processing payments.
type OrderHandler struct {
	cfg       config.Config
	svc       *service.OrderService
	tokenRepo *repo.TokenRepo
}

// NewOrderHandler constructs a new OrderHandler.
func NewOrderHandler(cfg config.Config, svc *service.OrderService, tokenRepo *repo.TokenRepo) *OrderHandler {
	return &OrderHandler{
		cfg:       cfg,
		svc:       svc,
		tokenRepo: tokenRepo,
	}
}

type CreateOrderRequest struct {
	Email            string         `json:"email"`
	ShippingAddress  domain.Address `json:"shipping_address" binding:"required"`
	BillingAddress   domain.Address `json:"billing_address" binding:"required"`
	ShippingMethodID string         `json:"shipping_method_id" binding:"required"`
}

type ConfirmPaymentRequest struct {
	OrderID         string  `json:"order_id" binding:"required"`
	PaymentIntentID string  `json:"payment_intent_id" binding:"required"`
	Status          string  `json:"status"` // Deprecated: determined server-side from Stripe API
	FailureReason   *string `json:"failure_reason,omitempty"`
	CardBrand       string  `json:"card_brand"`
	CardLast4       string  `json:"card_last4"`
	CardExpMonth    int     `json:"card_exp_month"`
	CardExpYear     int     `json:"card_exp_year"`
}

// Create handles POST /api/v1/orders
func (h *OrderHandler) Create(c *gin.Context) {
	// Increment the custom Prometheus counter tracking initiated checkout flows.
	observability.CheckoutStartedTotal.Inc()

	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if userID == nil && req.Email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email is required for guest checkout"})
		return
	}

	cartToken := h.getCartToken(c)

	order, clientSecret, err := h.svc.CreateOrder(c.Request.Context(), userID, cartToken, req.Email, req.ShippingAddress, req.BillingAddress, req.ShippingMethodID)
	if err != nil {
		if strings.Contains(err.Error(), "exceeds available stock") || strings.Contains(err.Error(), "cart is empty") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"order_id":       order.ID,
		"client_secret":  clientSecret,
		"subtotal":       order.Subtotal,
		"shipping_total": order.ShippingTotal,
		"tax_total":      order.TaxTotal,
		"grand_total":    order.GrandTotal,
	})
}

// Confirm handles POST /api/v1/payments/confirm
func (h *OrderHandler) Confirm(c *gin.Context) {
	var req ConfirmPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	cartToken := h.getCartToken(c)

	err := h.svc.ConfirmPayment(
		c.Request.Context(),
		req.OrderID,
		req.PaymentIntentID,
		req.Status,
		req.FailureReason,
		req.CardBrand,
		req.CardLast4,
		req.CardExpMonth,
		req.CardExpYear,
		cartToken,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "processed"})
}

// GetByID handles GET /api/v1/orders/:id
// It retrieves specific order details including items, addresses, and optionally a Stripe client_secret for payment retries.
func (h *OrderHandler) GetByID(c *gin.Context) {
	// Parse e-commerce order ID from path parameter
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing order id"})
		return
	}

	// Verify authentication details if present (guest orders do not require user_id)
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	// Delegate retrieval operation to order service layer
	order, items, shipping, billing, clientSecret, err := h.svc.GetByID(c.Request.Context(), orderID, userID)
	if err != nil {
		// Map errors to correct HTTP status codes
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			return
		}
		if strings.Contains(err.Error(), "unauthorized") {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Respond with order details and optional Stripe client secret for payment
	c.JSON(http.StatusOK, gin.H{
		"order":            order,
		"items":            items,
		"shipping_address": shipping,
		"billing_address":  billing,
		"client_secret":    clientSecret,
	})
}

// List handles GET /api/v1/orders
// It lists all order history records for the currently authenticated user.
func (h *OrderHandler) List(c *gin.Context) {
	// Extract current user ID from e-commerce authentication session
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	// Restrict listing orders to authenticated users only
	if userID == nil || *userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized: authentication required to view orders"})
		return
	}

	// Fetch all orders belonging to this user
	orders, err := h.svc.ListOrders(c.Request.Context(), *userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, orders)
}

// Cancel handles POST /api/v1/orders/:id/cancel
// It performs a user-initiated self-service cancellation on an eligible e-commerce order.
func (h *OrderHandler) Cancel(c *gin.Context) {
	// Parse e-commerce order ID from path parameter
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing order id"})
		return
	}

	// Fetch currently authenticated user ID from context
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	// Request cancellation inside business logic layer
	err = h.svc.CancelOrder(c.Request.Context(), orderID, userID)
	if err != nil {
		// Map domain error constraints to correct HTTP responses
		if strings.Contains(err.Error(), "unauthorized") {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "blocked") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "cancelled"})
}

// UpdateStatusRequest defines the request payload for updating order status.
type UpdateStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// UpdateStatus handles PATCH /api/v1/orders/:id/status
// It transitions the status of an order (e.g. to processing, shipped, delivered, or pending_payment).
func (h *OrderHandler) UpdateStatus(c *gin.Context) {
	// Parse e-commerce order ID from path parameter
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing order id"})
		return
	}

	// Bind request JSON body to status transition struct
	var req UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Retrieve authenticated user and role details from request credentials
	userID, role, err := h.getAuthUserAndRole(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	// Forward state transition command to service layer
	err = h.svc.UpdateOrderStatus(c.Request.Context(), orderID, req.Status, userID, role)
	if err != nil {
		// Respond with appropriate status codes based on the transition check results
		if strings.Contains(err.Error(), "unauthorized") {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "blocked") || strings.Contains(err.Error(), "invalid transition") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": req.Status})
}

// Helper methods for JWT authentication token and cart tokens

// getAuthUser extracts user identity ("sub") from Bearer authorization token if present.
func (h *OrderHandler) getAuthUser(c *gin.Context) (*string, error) {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		return nil, nil // Not authenticated but valid for guest requests
	}

	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return nil, service.ErrUnauthorized
	}

	rawToken := parts[1]
	// Parse token signature using e-commerce Access Token secret
	token, err := jwt.Parse(rawToken, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return []byte(h.cfg.JWTAccessSecret), nil
	})

	if err != nil || token == nil || !token.Valid {
		return nil, service.ErrUnauthorized
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, service.ErrUnauthorized
	}

	// Check if token identity identifier has been blacklisted (revoked)
	jti, _ := claims["jti"].(string)
	if jti != "" {
		blacklisted, err := h.tokenRepo.IsAccessTokenBlacklisted(c.Request.Context(), jti)
		if err != nil || blacklisted {
			return nil, service.ErrUnauthorized
		}
	}

	sub, _ := claims["sub"].(string)
	if sub == "" {
		return nil, service.ErrUnauthorized
	}

	return &sub, nil
}

// getAuthUserAndRole parses Bearer token and returns both sub (user ID) and role claims.
func (h *OrderHandler) getAuthUserAndRole(c *gin.Context) (*string, *string, error) {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		return nil, nil, nil // No token provided
	}

	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return nil, nil, service.ErrUnauthorized
	}

	rawToken := parts[1]
	// Parse and check validation logic for JWT Access token
	token, err := jwt.Parse(rawToken, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return []byte(h.cfg.JWTAccessSecret), nil
	})

	if err != nil || token == nil || !token.Valid {
		return nil, nil, service.ErrUnauthorized
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, nil, service.ErrUnauthorized
	}

	// Check for revoked tokens
	jti, _ := claims["jti"].(string)
	if jti != "" {
		blacklisted, err := h.tokenRepo.IsAccessTokenBlacklisted(c.Request.Context(), jti)
		if err != nil || blacklisted {
			return nil, nil, service.ErrUnauthorized
		}
	}

	sub, _ := claims["sub"].(string)
	role, _ := claims["role"].(string)
	if sub == "" {
		return nil, nil, service.ErrUnauthorized
	}

	return &sub, &role, nil
}

// getCartToken reads secure cookie tracking guest cart token identifier.
func (h *OrderHandler) getCartToken(c *gin.Context) *string {
	token, err := c.Cookie("cart_token")
	if err != nil || token == "" {
		return nil
	}
	return &token
}
