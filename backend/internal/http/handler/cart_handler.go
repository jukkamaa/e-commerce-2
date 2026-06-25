package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
	"ecommerce/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// CartHandler exposes HTTP endpoints for the shopping cart.
type CartHandler struct {
	cfg       config.Config
	svc       *service.CartService
	tokenRepo *repo.TokenRepo
}

// NewCartHandler constructs a new CartHandler.
func NewCartHandler(cfg config.Config, svc *service.CartService, tokenRepo *repo.TokenRepo) *CartHandler {
	return &CartHandler{
		cfg:       cfg,
		svc:       svc,
		tokenRepo: tokenRepo,
	}
}

type AddItemRequest struct {
	ProductID string `json:"product_id" binding:"required"`
	Qty       int    `json:"qty" binding:"required"`
}

type UpdateItemRequest struct {
	Qty int `json:"qty" binding:"required"`
}

// Get handles GET /api/v1/cart
func (h *CartHandler) Get(c *gin.Context) {
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	cartToken := h.getCartToken(c)

	cart, recommended, err := h.svc.GetCart(c.Request.Context(), userID, cartToken)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get cart"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":                   cart.ID,
		"user_id":              cart.UserID,
		"cart_token":           cart.CartToken,
		"items":                cart.Items,
		"total_price":          h.calculateTotalPrice(cart.Items),
		"recommended_products": recommended,
	})
}

// AddItem handles POST /api/v1/cart/items
func (h *CartHandler) AddItem(c *gin.Context) {
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req AddItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if _, err := uuid.Parse(req.ProductID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid product id format"})
		return
	}

	cartToken := h.getCartToken(c)

	cart, activeToken, recommended, err := h.svc.AddCartItem(c.Request.Context(), userID, cartToken, req.ProductID, req.Qty)
	if err != nil {
		if errors.Is(err, service.ErrStockExceeded) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Requested quantity exceeds available stock"})
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set cookie if cart token was generated/updated and we're a guest
	if userID == nil && activeToken != "" && (cartToken == nil || *cartToken != activeToken) {
		h.setCartTokenCookie(c, activeToken)
	}

	c.JSON(http.StatusOK, gin.H{
		"id":                   cart.ID,
		"user_id":              cart.UserID,
		"cart_token":           cart.CartToken,
		"items":                cart.Items,
		"total_price":          h.calculateTotalPrice(cart.Items),
		"recommended_products": recommended,
	})
}

// UpdateItem handles PATCH /api/v1/cart/items/:id
func (h *CartHandler) UpdateItem(c *gin.Context) {
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	itemID := c.Param("id")
	if _, err := uuid.Parse(itemID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id format"})
		return
	}

	var req UpdateItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	cartToken := h.getCartToken(c)

	cart, recommended, err := h.svc.UpdateCartItem(c.Request.Context(), userID, cartToken, itemID, req.Qty)
	if err != nil {
		if errors.Is(err, service.ErrStockExceeded) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Requested quantity exceeds available stock"})
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cart item not found"})
			return
		}
		if errors.Is(err, service.ErrUnauthorized) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":                   cart.ID,
		"user_id":              cart.UserID,
		"cart_token":           cart.CartToken,
		"items":                cart.Items,
		"total_price":          h.calculateTotalPrice(cart.Items),
		"recommended_products": recommended,
	})
}

// DeleteItem handles DELETE /api/v1/cart/items/:id
func (h *CartHandler) DeleteItem(c *gin.Context) {
	userID, err := h.getAuthUser(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	itemID := c.Param("id")
	if _, err := uuid.Parse(itemID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id format"})
		return
	}

	cartToken := h.getCartToken(c)

	cart, recommended, err := h.svc.DeleteCartItem(c.Request.Context(), userID, cartToken, itemID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cart item not found"})
			return
		}
		if errors.Is(err, service.ErrUnauthorized) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":                   cart.ID,
		"user_id":              cart.UserID,
		"cart_token":           cart.CartToken,
		"items":                cart.Items,
		"total_price":          h.calculateTotalPrice(cart.Items),
		"recommended_products": recommended,
	})
}

// Helper methods

func (h *CartHandler) getAuthUser(c *gin.Context) (*string, error) {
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

func (h *CartHandler) getCartToken(c *gin.Context) *string {
	token, err := c.Cookie("cart_token")
	if err != nil || token == "" {
		return nil
	}
	return &token
}

func (h *CartHandler) setCartTokenCookie(c *gin.Context, token string) {
	c.SetSameSite(parseSameSite(h.cfg.CookieSameSite))
	c.SetCookie(
		"cart_token",
		token,
		30*24*60*60, // 30 days in seconds
		"/",
		"",
		h.cfg.CookieSecure,
		true,
	)
}

func (h *CartHandler) calculateTotalPrice(items []domain.CartItem) string {
	var total float64
	for _, item := range items {
		// Use subtotals calculated in the repo/service layer
		var sub float64
		_, _ = fmt.Sscanf(item.Subtotal, "%f", &sub)
		total += sub
	}
	return fmt.Sprintf("%.2f", total)
}
