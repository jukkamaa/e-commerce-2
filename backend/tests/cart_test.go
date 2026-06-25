package tests

import (
	"bytes"
	"context"
	"errors"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	apphttp "ecommerce/internal/http"
	"ecommerce/internal/repo"
	"ecommerce/internal/service"
)

type CartResponse struct {
	ID                  string            `json:"id"`
	UserID              *string           `json:"user_id"`
	CartToken           *string           `json:"cart_token"`
	Items               []domain.CartItem `json:"items"`
	TotalPrice          string            `json:"total_price"`
	RecommendedProducts []domain.Product  `json:"recommended_products"`
}

func TestCart_FullFlow(t *testing.T) {
	ctx := context.Background()

	cfg := config.Config{
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBName:            getEnv("POSTGRES_DB", "app"),
		DBUser:            getEnv("POSTGRES_USER", "app"),
		DBPassword:        getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:            getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:         "disable",
		JWTAccessSecret:   "test-access-secret-key-12345-very-long-key-to-avoid-entropy-errors",
		JWTRefreshSecret:  "test-refresh-secret-key-12345-very-long-key-to-avoid-entropy-errors",
		WebOrigin:         "http://localhost:3000",
		GoogleRedirectURL: "http://localhost:8080/api/v1/auth/google/callback",
		CookieSecure:      false,
		CookieSameSite:    "lax",
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping Cart integration test: database connection failed: %v", err)
	}
	defer pool.Close()

	// Cleanup tables
	_, _ = pool.Exec(ctx, "DELETE FROM cart_items")
	_, _ = pool.Exec(ctx, "DELETE FROM carts")
	_, _ = pool.Exec(ctx, "DELETE FROM users WHERE email LIKE 'cart_test_%'")

	// Setup repos to look up products
	productRepo := repo.NewProductRepo(pool)
	products, err := productRepo.List(ctx, domain.ProductFilter{})
	if err != nil || len(products) == 0 {
		t.Skip("Skipping Cart test: no products available in the catalog database to perform cart operations")
	}

	testProduct := products[0]
	t.Logf("Using seeded test product: ID=%s, Name=%s, Stock=%d", testProduct.ID, testProduct.Name, testProduct.StockQty)

	router := apphttp.NewRouter(cfg, pool)

	var guestCartToken string
	var addedItemID string

	// 1. Get empty cart (guest)
	t.Run("GET empty guest cart", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/api/v1/cart", nil)
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected 200 OK, got %d", w.Code)
		}

		var resp CartResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse cart response: %v", err)
		}

		if len(resp.Items) != 0 {
			t.Errorf("Expected 0 items, got %d", len(resp.Items))
		}
		if len(resp.RecommendedProducts) == 0 {
			t.Errorf("Expected recommended products even with empty cart")
		}
	})

	// 2. Add item to guest cart (creates cart, sets cookie)
	t.Run("Add item to guest cart", func(t *testing.T) {
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{
			"product_id": testProduct.ID,
			"qty":        2,
		})
		req, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected 200 OK, got %d", w.Code)
		}

		// Extract cart_token cookie
		cookies := w.Result().Cookies()
		for _, c := range cookies {
			if c.Name == "cart_token" {
				guestCartToken = c.Value
			}
		}

		if guestCartToken == "" {
			t.Errorf("Expected 'cart_token' cookie to be set for guest cart")
		}

		var resp CartResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse cart response: %v", err)
		}

		if len(resp.Items) != 1 {
			t.Fatalf("Expected 1 cart item, got %d", len(resp.Items))
		}

		addedItemID = resp.Items[0].ID
		if resp.Items[0].ProductID != testProduct.ID {
			t.Errorf("Expected product ID %s, got %s", testProduct.ID, resp.Items[0].ProductID)
		}
		if resp.Items[0].Qty != 2 {
			t.Errorf("Expected qty 2, got %d", resp.Items[0].Qty)
		}
	})

	// 3. Exceed catalog stock verification
	t.Run("Exceed stock verification", func(t *testing.T) {
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{
			"product_id": testProduct.ID,
			"qty":        testProduct.StockQty + 10,
		})
		req, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		if guestCartToken != "" {
			req.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
		}
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400 Bad Request, got %d", w.Code)
		}

		var resp map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["error"] != "Requested quantity exceeds available stock" {
			t.Errorf("Expected error 'Requested quantity exceeds available stock', got %q", resp["error"])
		}
	})

	// 4. Update cart item quantity
	t.Run("Update cart item quantity", func(t *testing.T) {
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{
			"qty": 3,
		})
		req, _ := http.NewRequest("PATCH", fmt.Sprintf("/api/v1/cart/items/%s", addedItemID), bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		if guestCartToken != "" {
			req.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
		}
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected 200 OK, got %d", w.Code)
		}

		var resp CartResponse
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if len(resp.Items) != 1 || resp.Items[0].Qty != 3 {
			t.Errorf("Expected qty 3, got %d", resp.Items[0].Qty)
		}
	})

	// 5. Merge Cart on Login
	t.Run("Merge Cart on traditional login", func(t *testing.T) {
		// 5.1 Register a new user
		testEmail := fmt.Sprintf("cart_test_%d@example.com", time.Now().UnixNano())
		regBody, _ := json.Marshal(map[string]string{
			"email":        testEmail,
			"password":     "SecurePassword123!",
			"captchaToken": "mock-captcha-token",
		})
		wReg := httptest.NewRecorder()
		reqReg, _ := http.NewRequest("POST", "/api/v1/auth/register", bytes.NewBuffer(regBody))
		reqReg.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(wReg, reqReg)

		if wReg.Code != http.StatusCreated {
			t.Fatalf("Failed to register test user, got status %d", wReg.Code)
		}

		// 5.2 Log in with guest cart cookie set
		loginBody, _ := json.Marshal(map[string]string{
			"email":    testEmail,
			"password": "SecurePassword123!",
		})
		wLogin := httptest.NewRecorder()
		reqLogin, _ := http.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(loginBody))
		reqLogin.Header.Set("Content-Type", "application/json")
		if guestCartToken != "" {
			reqLogin.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
		}
		router.ServeHTTP(wLogin, reqLogin)

		if wLogin.Code != http.StatusOK {
			t.Fatalf("Failed to login test user, got status %d", wLogin.Code)
		}

		// Check that the response token and user ID are present
		var loginResp map[string]any
		_ = json.Unmarshal(wLogin.Body.Bytes(), &loginResp)
		accessToken, _ := loginResp["access_token"].(string)
		userID, _ := loginResp["user_id"].(string)

		if accessToken == "" || userID == "" {
			t.Fatalf("Login response missing token or userID")
		}

		// Check that guest cart_token cookie is cleared
		cookies := wLogin.Result().Cookies()
		var tokenCleared bool
		for _, c := range cookies {
			if c.Name == "cart_token" && (c.MaxAge < 0 || c.Value == "") {
				tokenCleared = true
			}
		}
		if !tokenCleared {
			t.Log("Warning: cart_token cookie was not explicitly cleared or expired in the HTTP header response")
		}

		// 5.3 Fetch user cart to verify item has merged
		wCart := httptest.NewRecorder()
		reqCart, _ := http.NewRequest("GET", "/api/v1/cart", nil)
		reqCart.Header.Set("Authorization", "Bearer "+accessToken)
		router.ServeHTTP(wCart, reqCart)

		if wCart.Code != http.StatusOK {
			t.Fatalf("Failed to fetch user cart, got status %d", wCart.Code)
		}

		var cartResp CartResponse
		_ = json.Unmarshal(wCart.Body.Bytes(), &cartResp)
		if len(cartResp.Items) != 1 {
			t.Errorf("Expected merged items to be present in user cart. Got %d items", len(cartResp.Items))
		} else {
			if cartResp.Items[0].ProductID != testProduct.ID {
				t.Errorf("Expected product ID %s in merged user cart, got %s", testProduct.ID, cartResp.Items[0].ProductID)
			}
			if cartResp.Items[0].Qty != 3 {
				t.Errorf("Expected quantity 3 in merged user cart, got %d", cartResp.Items[0].Qty)
			}
		}
	})

	// 6. Delete Cart Item
	t.Run("Delete Cart Item", func(t *testing.T) {
		// Register a fresh guest cart item
		wAdd := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{
			"product_id": testProduct.ID,
			"qty":        1,
		})
		reqAdd, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(body))
		reqAdd.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(wAdd, reqAdd)

		var addResp CartResponse
		_ = json.Unmarshal(wAdd.Body.Bytes(), &addResp)
		if len(addResp.Items) == 0 {
			t.Fatalf("Failed to add test item for deletion")
		}
		delItemID := addResp.Items[0].ID

		var newGuestToken string
		cookies := wAdd.Result().Cookies()
		for _, c := range cookies {
			if c.Name == "cart_token" {
				newGuestToken = c.Value
			}
		}

		wDel := httptest.NewRecorder()
		reqDel, _ := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/cart/items/%s", delItemID), nil)
		if newGuestToken != "" {
			reqDel.AddCookie(&http.Cookie{Name: "cart_token", Value: newGuestToken})
		}
		router.ServeHTTP(wDel, reqDel)

		if wDel.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", wDel.Code)
		}

		var delResp CartResponse
		_ = json.Unmarshal(wDel.Body.Bytes(), &delResp)
		if len(delResp.Items) != 0 {
			t.Errorf("Expected items to be empty after deletion, got %d items", len(delResp.Items))
		}
	})
}

// Unit Tests for CartService Stock verification & bounds logic
func TestCartService_StockValidation(t *testing.T) {
	ctx := context.Background()

	cfg := config.Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBName:     getEnv("POSTGRES_DB", "app"),
		DBUser:     getEnv("POSTGRES_USER", "app"),
		DBPassword: getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:     getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:  "disable",
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping CartService unit test: database connection failed: %v", err)
	}
	defer pool.Close()

	productRepo := repo.NewProductRepo(pool)
	cartRepo := repo.NewCartRepo(pool)

	products, err := productRepo.List(ctx, domain.ProductFilter{})
	if err != nil || len(products) == 0 {
		t.Skip("Skipping CartService test: no products available")
	}
	testProduct := products[0]

	svc := service.NewCartService(cartRepo, productRepo)

	// Test validation check for negative quantity
	t.Run("Reject negative quantity", func(t *testing.T) {
		token := "some-token"
		_, _, _, err := svc.AddCartItem(ctx, nil, &token, testProduct.ID, -5)
		if !errors.Is(err, service.ErrValidation) {
			t.Errorf("Expected validation error, got %v", err)
		}
	})
}
