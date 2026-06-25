package handler

import (
	"errors"
	"net/http"
	"strings"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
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
	Status          string  `json:"status" binding:"required"` // "success" | "failed" | "timeout"
	FailureReason   *string `json:"failure_reason,omitempty"`
	CardBrand       string  `json:"card_brand"`
	CardLast4       string  `json:"card_last4"`
	CardExpMonth    int     `json:"card_exp_month"`
	CardExpYear     int     `json:"card_exp_year"`
}

// Create handles POST /api/v1/orders
func (h *OrderHandler) Create(c *gin.Context) {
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
func (h *OrderHandler) GetByID(c *gin.Context) {
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing order id"})
		return
	}

	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	order, items, shipping, billing, err := h.svc.GetByID(c.Request.Context(), orderID, userID)
	if err != nil {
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

	c.JSON(http.StatusOK, gin.H{
		"order":            order,
		"items":            items,
		"shipping_address": shipping,
		"billing_address":  billing,
	})
}

// Helper methods for JWT authentication token and cart tokens

func (h *OrderHandler) getAuthUser(c *gin.Context) (*string, error) {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		return nil, nil
	}

	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return nil, service.ErrUnauthorized
	}

	rawToken := parts[1]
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

func (h *OrderHandler) getCartToken(c *gin.Context) *string {
	token, err := c.Cookie("cart_token")
	if err != nil || token == "" {
		return nil
	}
	return &token
}
