package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	apphttp "ecommerce/internal/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v72"
	"github.com/stripe/stripe-go/v72/form"
)

// StripeMockBackend intercepts all Stripe SDK HTTP calls to run test scenarios locally.
type StripeMockBackend struct {
	CreateError error
	GetError    error
	MockStatus  stripe.PaymentIntentStatus
	MockFailure *stripe.Error
}

func (m *StripeMockBackend) Call(method, path, key string, params stripe.ParamsContainer, v stripe.LastResponseSetter) error {
	if strings.Contains(path, "/v1/payment_intents") {
		if method == "POST" {
			if m.CreateError != nil {
				return m.CreateError
			}
			pi := v.(*stripe.PaymentIntent)
			pi.ID = "pi_mock_12345"
			pi.ClientSecret = "pi_mock_12345_secret_abcde"
			pi.Status = stripe.PaymentIntentStatusRequiresPaymentMethod
			return nil
		} else if method == "GET" {
			if m.GetError != nil {
				return m.GetError
			}
			pi := v.(*stripe.PaymentIntent)
			pi.ID = "pi_mock_12345"
			pi.ClientSecret = "pi_mock_12345_secret_abcde"
			pi.Status = m.MockStatus
			if m.MockFailure != nil {
				pi.LastPaymentError = m.MockFailure
			}
			pi.Charges = &stripe.ChargeList{
				Data: []*stripe.Charge{
					{
						PaymentMethodDetails: &stripe.ChargePaymentMethodDetails{
							Card: &stripe.ChargePaymentMethodDetailsCard{
								Brand:    stripe.PaymentMethodCardBrandVisa,
								Last4:    "4242",
								ExpMonth: 12,
								ExpYear:  2030,
							},
						},
					},
				},
			}
			return nil
		}
	}
	return nil
}

func (m *StripeMockBackend) CallRaw(method, path, key string, body *form.Values, params *stripe.Params, v stripe.LastResponseSetter) error {
	return nil
}

func (m *StripeMockBackend) CallMultipart(method, path, key, boundary string, body *bytes.Buffer, params *stripe.Params, v stripe.LastResponseSetter) error {
	return nil
}

func (m *StripeMockBackend) CallStreaming(method, path, key string, params stripe.ParamsContainer, v stripe.StreamingLastResponseSetter) error {
	return nil
}

func (m *StripeMockBackend) SetMaxNetworkRetries(maxNetworkRetries int64) {
}

var _ stripe.Backend = &StripeMockBackend{}

func setupTestRouterAndDBWithMockStripe(t *testing.T, mockBackend *StripeMockBackend) (context.Context, *pgxpool.Pool, http.Handler, string, int, string) {
	ctx := context.Background()

	// Register our mock backend in Stripe SDK
	stripe.SetBackend(stripe.APIBackend, mockBackend)

	cfg := config.Config{
		AppEnv:            "test",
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
		StripeSecretKey:   "sk_test_mock_key_value",
		RabbitMQURL:       "",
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

func prepareCart(t *testing.T, ctx context.Context, pool *pgxpool.Pool, router http.Handler, guestCartToken string, productID string) string {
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

	wAdd := httptest.NewRecorder()
	addItemBody, _ := json.Marshal(map[string]any{"product_id": productID, "qty": 1})
	reqAdd, _ := http.NewRequest("POST", "/api/v1/cart/items", bytes.NewBuffer(addItemBody))
	reqAdd.Header.Set("Content-Type", "application/json")
	reqAdd.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wAdd, reqAdd)
	if wAdd.Code != http.StatusOK {
		t.Fatalf("Failed to add item to cart, status: %d", wAdd.Code)
	}
	return cartID
}

func TestOrderPayment_RealSuccess(t *testing.T) {
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-real-success"
	cartID := prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 1. Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "real-success@example.com",
		"shipping_address": map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"shipping_method_id": shippingMethodID,
	}
	orderBody, _ := json.Marshal(orderPayload)
	reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
	reqOrder.Header.Set("Content-Type", "application/json")
	reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wOrder, reqOrder)

	if wOrder.Code != http.StatusCreated {
		t.Fatalf("Create order failed, status %d: %s", wOrder.Code, wOrder.Body.String())
	}

	var resp map[string]any
	_ = json.Unmarshal(wOrder.Body.Bytes(), &resp)
	orderID := resp["order_id"].(string)

	// 2. Confirm Payment (triggers Mock Get success status check)
	wConfirm := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": "pi_mock_12345",
	})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	if wConfirm.Code != http.StatusOK {
		t.Fatalf("Confirm failed: %s", wConfirm.Body.String())
	}

	// 3. Verify order status PAID
	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PAID" {
		t.Errorf("Expected status PAID, got %q", status)
	}

	// 4. Verify stock decremented
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Expected stock %d, got %d", initialStock-1, currentStock)
	}

	// 5. Verify cart cleared
	var count int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM cart_items WHERE cart_id = $1", cartID).Scan(&count)
	if count != 0 {
		t.Errorf("Expected cart to be cleared, got count %d", count)
	}
}

func TestOrderPayment_RealExpiredCard(t *testing.T) {
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusRequiresPaymentMethod,
		MockFailure: &stripe.Error{
			Code: stripe.ErrorCodeCardDeclined,
			Msg:  "The card has expired.",
		},
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-real-expired"
	cartID := prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 1. Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "real-expired@example.com",
		"shipping_address": map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	// 2. Confirm Payment failed
	wConfirm := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": "pi_mock_12345",
	})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	// 3. Verify order status is PAYMENT_FAILED
	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PAYMENT_FAILED" {
		t.Errorf("Expected status PAYMENT_FAILED, got %q", status)
	}

	// 4. Verify stock is decremented (reserved)
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Expected stock %d, got %d", initialStock-1, currentStock)
	}

	// 5. Verify cart is NOT cleared
	var count int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM cart_items WHERE cart_id = $1", cartID).Scan(&count)
	if count != 1 {
		t.Errorf("Expected cart items to be preserved, got %d", count)
	}
}

func TestOrderPayment_Idempotence(t *testing.T) {
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-idempotence"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "idempotent@example.com",
		"shipping_address": map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	// Call confirm payment the 1st time (Success)
	wConfirm1 := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": "pi_mock_12345",
	})
	reqConfirm1, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm1.Header.Set("Content-Type", "application/json")
	reqConfirm1.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm1, reqConfirm1)

	if wConfirm1.Code != http.StatusOK {
		t.Fatalf("Confirm 1 failed")
	}

	// Verify stock decremented by 1
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Expected stock %d, got %d", initialStock-1, currentStock)
	}

	// Call confirm payment the 2nd time (Duplicate Confirmation check)
	wConfirm2 := httptest.NewRecorder()
	reqConfirm2, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm2.Header.Set("Content-Type", "application/json")
	reqConfirm2.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm2, reqConfirm2)

	if wConfirm2.Code != http.StatusOK {
		t.Errorf("Expected duplicate confirm to return 200 immediately, got %d", wConfirm2.Code)
	}

	// Verify stock is still decremented by exactly 1 (no double deduction)
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Stock was double-deducted! Expected %d, got %d", initialStock-1, currentStock)
	}
}

func TestOrderPayment_StripeAPIDown_Rollback(t *testing.T) {
	// Simulate Stripe API completely down / network failure
	mockBackend := &StripeMockBackend{
		CreateError: errors.New("Stripe API network timeout (Service Unavailable)"),
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-api-down"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// Create order (should fail during Stripe intent creation)
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "apidown@example.com",
		"shipping_address": map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"shipping_method_id": shippingMethodID,
	}
	orderBody, _ := json.Marshal(orderPayload)
	reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
	reqOrder.Header.Set("Content-Type", "application/json")
	reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wOrder, reqOrder)

	// API must return 500 error code
	if wOrder.Code != http.StatusInternalServerError {
		t.Errorf("Expected status 500 on Stripe API failure, got %d", wOrder.Code)
	}

	// Verify database transaction rolled back: no orders were saved
	var ordersCount int
	err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM orders WHERE guest_email = 'apidown@example.com'").Scan(&ordersCount)
	if err != nil {
		t.Fatalf("Failed to query DB: %v", err)
	}
	if ordersCount != 0 {
		t.Errorf("Database transaction was not rolled back! Found %d orders created.", ordersCount)
	}

	// Verify stock is untouched
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock {
		t.Errorf("Stock was modified: expected %d, got %d", initialStock, currentStock)
	}
}

func TestOrderPayment_MismatchedIntent(t *testing.T) {
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, _, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-mismatched"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "mismatched@example.com",
		"shipping_address": map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "John Doe", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	// Confirm with a mismatched intent ID (e.g. "pi_hack_attempt" instead of "pi_mock_12345")
	wConfirm := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{
		"order_id":          orderID,
		"payment_intent_id": "pi_hack_attempt",
	})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	// Verify confirm returns an error code
	if wConfirm.Code != http.StatusInternalServerError {
		t.Errorf("Expected status 500 on intent mismatch, got %d", wConfirm.Code)
	}

	// Verify order status is still PENDING_PAYMENT
	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PENDING_PAYMENT" {
		t.Errorf("Order status was modified on mismatch, got %q", status)
	}
}

func TestOrderPayment_ConcurrentCheckout_LastItem(t *testing.T) {
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, _, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	// Update product stock to exactly 1
	_, err := pool.Exec(ctx, "UPDATE products SET stock_qty = 1 WHERE id = $1", productID)
	if err != nil {
		t.Fatalf("Failed to update product stock: %v", err)
	}

	// Prepare two distinct carts
	guestCartTokenA := "token-concurrency-a"
	guestCartTokenB := "token-concurrency-b"
	_ = prepareCart(t, ctx, pool, router, guestCartTokenA, productID)
	_ = prepareCart(t, ctx, pool, router, guestCartTokenB, productID)

	// We will launch two concurrent checkout requests
	type checkoutResult struct {
		status int
		body   string
	}
	resultsChan := make(chan checkoutResult, 2)

	checkoutFunc := func(token string, email string) {
		wOrder := httptest.NewRecorder()
		orderPayload := map[string]any{
			"email": email,
			"shipping_address": map[string]any{"full_name": "User", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
			"billing_address":  map[string]any{"full_name": "User", "line1": "1st Ave", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
			"shipping_method_id": shippingMethodID,
		}
		orderBody, _ := json.Marshal(orderPayload)
		reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
		reqOrder.Header.Set("Content-Type", "application/json")
		reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: token})
		router.ServeHTTP(wOrder, reqOrder)
		resultsChan <- checkoutResult{status: wOrder.Code, body: wOrder.Body.String()}
	}

	// Fire checkout requests concurrently
	go checkoutFunc(guestCartTokenA, "userA@example.com")
	go checkoutFunc(guestCartTokenB, "userB@example.com")

	res1 := <-resultsChan
	res2 := <-resultsChan

	// Verify that exactly one request succeeded with 201 Created and the other failed with 400 Bad Request
	var successCount, failureCount int
	var failureBody string

	for _, res := range []checkoutResult{res1, res2} {
		if res.status == http.StatusCreated {
			successCount++
		} else if res.status == http.StatusBadRequest {
			failureCount++
			failureBody = res.body
		} else {
			t.Errorf("Unexpected status code returned: %d, body: %s", res.status, res.body)
		}
	}

	if successCount != 1 {
		t.Errorf("Expected exactly 1 successful checkout, got %d", successCount)
	}
	if failureCount != 1 {
		t.Errorf("Expected exactly 1 failed checkout, got %d", failureCount)
	}
	if !strings.Contains(failureBody, "exceeds available stock") {
		t.Errorf("Expected failure body to contain 'exceeds available stock', got: %s", failureBody)
	}

	// Verify stock is exactly 0
	var finalStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&finalStock)
	if finalStock != 0 {
		t.Errorf("Expected final stock to be 0, got %d", finalStock)
	}
}
