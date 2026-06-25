package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	apphttp "ecommerce/internal/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestRouterAndDB(t *testing.T) (context.Context, *pgxpool.Pool, http.Handler, string, int, string) {
	ctx := context.Background()

	cfg := config.Config{
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBName:            getEnv("POSTGRES_DB", "app"),
		DBUser:            getEnv("POSTGRES_USER", "app"),
		DBPassword:        getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:            getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:         "disable",
		JWTAccessSecret:   "test-access-secret-key-12345",
		JWTRefreshSecret:  "test-refresh-secret-key-12345",
		WebOrigin:         "http://localhost:3000",
		GoogleRedirectURL: "http://localhost:8080/api/v1/auth/google/callback",
		DBEncryptionKey:   []byte("this-is-a-32-byte-encryption-key"),
		TaxRate:           0.24,
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping integration test: database connection failed: %v", err)
	}

	router := apphttp.NewRouter(cfg, pool)

	var productID string
	var initialStock int
	err = pool.QueryRow(ctx, "SELECT id, stock_qty FROM products WHERE stock_qty > 0 LIMIT 1").Scan(&productID, &initialStock)
	if err != nil {
		pool.Close()
		t.Fatalf("No products with stock found in database for test: %v", err)
	}

	var shippingMethodID string
	err = pool.QueryRow(ctx, "SELECT id FROM shipping_methods WHERE active = true LIMIT 1").Scan(&shippingMethodID)
	if err != nil {
		shippingMethodID = "00000000-0000-0000-0000-000000000001"
		_, err = pool.Exec(ctx, `
			INSERT INTO shipping_methods (id, name, price, estimated_days, active)
			VALUES ($1, 'Test Shipping', 10.00, 3, true)
			ON CONFLICT DO NOTHING
		`, shippingMethodID)
		if err != nil {
			pool.Close()
			t.Fatalf("Failed to seed test shipping method: %v", err)
		}
	}

	return ctx, pool, router, productID, initialStock, shippingMethodID
}

func TestOrderPayment_Success(t *testing.T) {
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDB(t)
	defer pool.Close()

	guestCartToken := "token-success-test"
	_, err := pool.Exec(ctx, "INSERT INTO carts (cart_token) VALUES ($1) ON CONFLICT DO NOTHING", guestCartToken)
	if err != nil {
		t.Fatalf("Failed to create guest cart: %v", err)
	}
	var cartID string
	err = pool.QueryRow(ctx, "SELECT id FROM carts WHERE cart_token = $1", guestCartToken).Scan(&cartID)
	if err != nil {
		t.Fatalf("Failed to fetch cart id: %v", err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM cart_items WHERE cart_id = $1", cartID)

	// Add item to cart
	wAdd := httptest.NewRecorder()
	addItemBody, _ := json.Marshal(map[string]any{"product_id": productID, "qty": 1})
	reqAdd, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(addItemBody))
	reqAdd.Header.Set("Content-Type", "application/json")
	reqAdd.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wAdd, reqAdd)

	// Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "success@example.com",
		"shipping_address": map[string]any{"full_name": "Test success", "line1": "Street 1", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Test success", "line1": "Street 1", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"shipping_method_id": shippingMethodID,
	}
	orderBody, _ := json.Marshal(orderPayload)
	reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
	reqOrder.Header.Set("Content-Type", "application/json")
	reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wOrder, reqOrder)

	var resp map[string]any
	_ = json.Unmarshal(wOrder.Body.Bytes(), &resp)
	orderID := resp["order_id"].(string)
	clientSecret := resp["client_secret"].(string)
	paymentIntentID := clientSecret[:strings.Index(clientSecret, "_secret_")]

	// Confirm Payment
	wConfirm := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": paymentIntentID,
		"status":            "success",
		"card_brand":        "Visa",
		"card_last4":        "4242",
		"card_exp_month":    12,
		"card_exp_year":     2030,
	})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	if wConfirm.Code != http.StatusOK {
		t.Fatalf("Confirm status: %d", wConfirm.Code)
	}

	// Verify order is PAID
	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PAID" {
		t.Errorf("Expected status PAID, got %q", status)
	}

	// Verify stock is decremented
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Expected stock to be %d, got %d", initialStock-1, currentStock)
	}

	// Verify cart cleared
	var count int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM cart_items WHERE cart_id = $1", cartID).Scan(&count)
	if count != 0 {
		t.Errorf("Expected cart to be cleared")
	}
}

func TestOrderPayment_ExpiredCard(t *testing.T) {
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDB(t)
	defer pool.Close()

	guestCartToken := "token-expired-test"
	_, err := pool.Exec(ctx, "INSERT INTO carts (cart_token) VALUES ($1) ON CONFLICT DO NOTHING", guestCartToken)
	if err != nil {
		t.Fatalf("Failed to create guest cart: %v", err)
	}
	var cartID string
	err = pool.QueryRow(ctx, "SELECT id FROM carts WHERE cart_token = $1", guestCartToken).Scan(&cartID)
	if err != nil {
		t.Fatalf("Failed to fetch cart id: %v", err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM cart_items WHERE cart_id = $1", cartID)

	// Add item to cart
	wAdd := httptest.NewRecorder()
	addItemBody, _ := json.Marshal(map[string]any{"product_id": productID, "qty": 1})
	reqAdd, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(addItemBody))
	reqAdd.Header.Set("Content-Type", "application/json")
	reqAdd.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wAdd, reqAdd)

	// Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "expired@example.com",
		"shipping_address": map[string]any{"full_name": "Test expired", "line1": "Street 1", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Test expired", "line1": "Street 1", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"shipping_method_id": shippingMethodID,
	}
	orderBody, _ := json.Marshal(orderPayload)
	reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
	reqOrder.Header.Set("Content-Type", "application/json")
	reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wOrder, reqOrder)

	var resp map[string]any
	_ = json.Unmarshal(wOrder.Body.Bytes(), &resp)
	orderID := resp["order_id"].(string)
	clientSecret := resp["client_secret"].(string)
	paymentIntentID := clientSecret[:strings.Index(clientSecret, "_secret_")]

	// Confirm Payment failure
	wConfirm := httptest.NewRecorder()
	failReason := "Expired Card"
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": paymentIntentID,
		"status":            "failed",
		"failure_reason":    &failReason,
		"card_brand":        "Visa",
		"card_last4":        "3024",
		"card_exp_month":    12,
		"card_exp_year":     2025,
	})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	if wConfirm.Code != http.StatusOK {
		t.Fatalf("Confirm status: %d", wConfirm.Code)
	}

	// Verify order status is PAYMENT_FAILED
	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PAYMENT_FAILED" {
		t.Errorf("Expected status PAYMENT_FAILED, got %q", status)
	}

	// Verify stock is unchanged
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock {
		t.Errorf("Expected stock to be %d, got %d", initialStock, currentStock)
	}

	// Verify cart NOT cleared
	var count int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM cart_items WHERE cart_id = $1", cartID).Scan(&count)
	if count != 1 {
		t.Errorf("Expected cart to preserve items, found %d", count)
	}
}

func TestOrderPayment_GatewayTimeout(t *testing.T) {
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDB(t)
	defer pool.Close()

	guestCartToken := "token-timeout-test"
	_, err := pool.Exec(ctx, "INSERT INTO carts (cart_token) VALUES ($1) ON CONFLICT DO NOTHING", guestCartToken)
	if err != nil {
		t.Fatalf("Failed to create guest cart: %v", err)
	}
	var cartID string
	err = pool.QueryRow(ctx, "SELECT id FROM carts WHERE cart_token = $1", guestCartToken).Scan(&cartID)
	if err != nil {
		t.Fatalf("Failed to fetch cart id: %v", err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM cart_items WHERE cart_id = $1", cartID)

	// Add item to cart
	wAdd := httptest.NewRecorder()
	addItemBody, _ := json.Marshal(map[string]any{"product_id": productID, "qty": 1})
	reqAdd, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(addItemBody))
	reqAdd.Header.Set("Content-Type", "application/json")
	reqAdd.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wAdd, reqAdd)

	// Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "timeout@example.com",
		"shipping_address": map[string]any{"full_name": "Test timeout", "line1": "Street 1", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Test timeout", "line1": "Street 1", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"shipping_method_id": shippingMethodID,
	}
	orderBody, _ := json.Marshal(orderPayload)
	reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
	reqOrder.Header.Set("Content-Type", "application/json")
	reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wOrder, reqOrder)

	var resp map[string]any
	_ = json.Unmarshal(wOrder.Body.Bytes(), &resp)
	orderID := resp["order_id"].(string)
	clientSecret := resp["client_secret"].(string)
	paymentIntentID := clientSecret[:strings.Index(clientSecret, "_secret_")]

	// Confirm Payment timeout
	wConfirm := httptest.NewRecorder()
	failReason := "Payment Gateway Timeout"
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": paymentIntentID,
		"status":            "timeout",
		"failure_reason":    &failReason,
		"card_brand":        "Visa",
		"card_last4":        "0115",
		"card_exp_month":    12,
		"card_exp_year":     2030,
	})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	if wConfirm.Code != http.StatusOK {
		t.Fatalf("Confirm status: %d", wConfirm.Code)
	}

	// Verify order status is still PENDING_PAYMENT immediately
	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PENDING_PAYMENT" {
		t.Errorf("Expected status to still be PENDING_PAYMENT immediately after timeout request, got %q", status)
	}

	// Wait 5.5 seconds for background resolution to process
	time.Sleep(5500 * time.Millisecond)

	// Verify order status is now PAID
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PAID" {
		t.Errorf("Expected status to be updated to PAID by background worker, got %q", status)
	}

	// Verify stock is decremented
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Expected stock to be %d, got %d", initialStock-1, currentStock)
	}

	// Verify cart is cleared
	var count int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM cart_items WHERE cart_id = $1", cartID).Scan(&count)
	if count != 0 {
		t.Errorf("Expected cart to be cleared by background worker")
	}
}
