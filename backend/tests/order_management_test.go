package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stripe/stripe-go/v72"
)

// TestOrderManagement_SelfServiceCancel_PendingPayment tests the self-service cancellation of an order
// that is in PENDING_PAYMENT status. Since the payment was never completed, no catalog stock should be rolled back.
func TestOrderManagement_SelfServiceCancel_PendingPayment(t *testing.T) {
	// Initialize mock Stripe backend to return requires payment method status
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusRequiresPaymentMethod,
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close() // Close database connections at test exit

	guestCartToken := "token-cancel-pending"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 1. Place a guest checkout order (creates order in PENDING_PAYMENT status)
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "cancel-pending@example.com",
		"shipping_address": map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	// Verify order status is initially PENDING_PAYMENT
	var initialStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&initialStatus)
	if initialStatus != "PENDING_PAYMENT" {
		t.Fatalf("Expected initial status PENDING_PAYMENT, got %s", initialStatus)
	}

	// 2. Perform self-service cancellation on the unpaid order
	wCancel := httptest.NewRecorder()
	reqCancel, _ := http.NewRequest("POST", fmt.Sprintf("/api/v1/orders/%s/cancel", orderID), nil)
	router.ServeHTTP(wCancel, reqCancel)

	if wCancel.Code != http.StatusOK {
		t.Fatalf("Cancel failed: %s", wCancel.Body.String())
	}

	// 3. Assert order status transitioned to CANCELLED in DB
	var finalStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&finalStatus)
	if finalStatus != "CANCELLED" {
		t.Errorf("Expected status CANCELLED, got %s", finalStatus)
	}

	// 4. Assert catalog stock was NOT incremented because payment never succeeded (stock was never decremented)
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock {
		t.Errorf("Expected stock %d to remain untouched, got %d", initialStock, currentStock)
	}
}

// TestOrderManagement_SelfServiceCancel_Paid_RollbackStock tests e-commerce stock rollback.
// If a user cancels an order that was PAID, the reserved catalog quantities must be released back to the store stock.
func TestOrderManagement_SelfServiceCancel_Paid_RollbackStock(t *testing.T) {
	// Initialize mock Stripe backend to succeed immediately
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-cancel-paid"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 1. Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "cancel-paid@example.com",
		"shipping_address": map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	// 2. Confirm Payment to transition to PAID (decrements stock)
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
		t.Fatalf("Confirm payment failed: %s", wConfirm.Body.String())
	}

	// Verify order status is PAID and stock decremented
	var paidStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&paidStatus)
	if paidStatus != "PAID" {
		t.Fatalf("Expected status PAID, got %s", paidStatus)
	}

	var stockAfterPaid int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&stockAfterPaid)
	if stockAfterPaid != initialStock-1 {
		t.Fatalf("Expected stock to be decremented to %d, got %d", initialStock-1, stockAfterPaid)
	}

	// 3. User cancels the PAID e-commerce order (Self-service cancellation pre-shipment)
	wCancel := httptest.NewRecorder()
	reqCancel, _ := http.NewRequest("POST", fmt.Sprintf("/api/v1/orders/%s/cancel", orderID), nil)
	router.ServeHTTP(wCancel, reqCancel)

	if wCancel.Code != http.StatusOK {
		t.Fatalf("Cancel failed: %s", wCancel.Body.String())
	}

	// Verify status updated to CANCELLED in database
	var finalStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&finalStatus)
	if finalStatus != "CANCELLED" {
		t.Errorf("Expected status CANCELLED, got %s", finalStatus)
	}

	// 4. Assert stock was rolled back/incremented back to original quantity
	var stockAfterCancel int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&stockAfterCancel)
	if stockAfterCancel != initialStock {
		t.Errorf("Expected stock to be restored to %d, got %d", initialStock, stockAfterCancel)
	}
}

// TestOrderManagement_AdminTransitions_BlockCancelOnShipped tests administrative order progression.
// Once an order status is updated by the administrative panel or carrier to SHIPPED,
// self-service user cancellation must be completely blocked (return 400 Bad Request).
func TestOrderManagement_AdminTransitions_BlockCancelOnShipped(t *testing.T) {
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, _, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-cancel-shipped"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 1. Create and confirm order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "cancel-shipped@example.com",
		"shipping_address": map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	wConfirm := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{"order_id": orderID, "payment_intent_id": "pi_mock_12345"})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	// 2. Perform administrative status transition to SHIPPED using status PATCH endpoint
	wStatus := httptest.NewRecorder()
	statusBody, _ := json.Marshal(map[string]string{"status": "SHIPPED"})
	reqStatus, _ := http.NewRequest("PATCH", fmt.Sprintf("/api/v1/orders/%s/status", orderID), bytes.NewBuffer(statusBody))
	reqStatus.Header.Set("Content-Type", "application/json")
	// Simulate admin role (we bypass JWT check in the handler helper if no bearer is present,
	// but wait! getAuthUserAndRole requires role="admin". To set the role, we should construct a token or pass it.
	// Oh! Let's check how we handle admin authorization.
	// In UpdateStatus, we parse token. Let's create an admin token to pass in the headers!)
	// Wait, we have the cfg and jwt keys in setupTestRouterAndDBWithMockStripe, we can generate a valid admin token!
	tokenString, _ := generateTestToken(t, "admin-user-id", "admin")
	reqStatus.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokenString))
	router.ServeHTTP(wStatus, reqStatus)

	if wStatus.Code != http.StatusOK {
		t.Fatalf("Admin status change to SHIPPED failed: %s", wStatus.Body.String())
	}

	// Verify status is SHIPPED in DB
	var currentStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&currentStatus)
	if currentStatus != "SHIPPED" {
		t.Fatalf("Expected status SHIPPED, got %s", currentStatus)
	}

	// 3. User attempts self-service cancellation on the SHIPPED order
	wCancel := httptest.NewRecorder()
	reqCancel, _ := http.NewRequest("POST", fmt.Sprintf("/api/v1/orders/%s/cancel", orderID), nil)
	router.ServeHTTP(wCancel, reqCancel)

	// Assert cancellation is blocked with 400 Bad Request
	if wCancel.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 Bad Request on cancelling SHIPPED order, got %d: %s", wCancel.Code, wCancel.Body.String())
	}
}

// TestOrderManagement_PaymentRetryFlow tests the transition PAYMENT_FAILED -> PENDING_PAYMENT
// when a user retries payment. It also verifies that client_secret is successfully returned.
func TestOrderManagement_PaymentRetryFlow(t *testing.T) {
	// Initialize mock Stripe to simulate card declined failure
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusRequiresPaymentMethod,
		MockFailure: &stripe.Error{
			Code: stripe.ErrorCodeCardDeclined,
			Msg:  "Your card was declined.",
		},
	}
	ctx, pool, router, productID, _, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	guestCartToken := "token-retry-flow"
	_ = prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 1. Create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "retry@example.com",
		"shipping_address": map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
		"billing_address":  map[string]any{"full_name": "Jane Doe", "line1": "123 Main St", "city": "Helsinki", "postal_code": "00100", "country": "FI"},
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

	// 2. Confirm Payment failed, setting status to PAYMENT_FAILED
	wConfirm := httptest.NewRecorder()
	confirmBody, _ := json.Marshal(map[string]any{"order_id": orderID, "payment_intent_id": "pi_mock_12345"})
	reqConfirm, _ := http.NewRequest("POST", "/api/v1/payments/confirm", bytes.NewBuffer(confirmBody))
	reqConfirm.Header.Set("Content-Type", "application/json")
	reqConfirm.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wConfirm, reqConfirm)

	var status string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PAYMENT_FAILED" {
		t.Fatalf("Expected status PAYMENT_FAILED, got %s", status)
	}

	// 3. User triggers payment retry: update status back to PENDING_PAYMENT
	wStatus := httptest.NewRecorder()
	statusBody, _ := json.Marshal(map[string]string{"status": "PENDING_PAYMENT"})
	reqStatus, _ := http.NewRequest("PATCH", fmt.Sprintf("/api/v1/orders/%s/status", orderID), bytes.NewBuffer(statusBody))
	reqStatus.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wStatus, reqStatus)

	if wStatus.Code != http.StatusOK {
		t.Fatalf("Retry status update failed: %s", wStatus.Body.String())
	}

	// Assert status is now PENDING_PAYMENT in DB
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&status)
	if status != "PENDING_PAYMENT" {
		t.Errorf("Expected status PENDING_PAYMENT on retry, got %s", status)
	}

	// 4. Retrieve order details and verify client_secret is returned for retry payment intent confirmation
	wGet := httptest.NewRecorder()
	reqGet, _ := http.NewRequest("GET", fmt.Sprintf("/api/v1/orders/%s", orderID), nil)
	router.ServeHTTP(wGet, reqGet)

	if wGet.Code != http.StatusOK {
		t.Fatalf("Get order details failed: %s", wGet.Body.String())
	}

	var getResp map[string]any
	_ = json.Unmarshal(wGet.Body.Bytes(), &getResp)
	clientSecret := getResp["client_secret"].(string)
	if clientSecret == "" {
		t.Error("Expected Stripe client_secret to be returned for unpaid order, got empty string")
	}
}

// generateTestToken is a test helper that constructs a signed JWT for the e-commerce test router authentication.
func generateTestToken(t *testing.T, userID string, role string) (string, error) {
	// Import jwt package
	const jwtSecret = "test-access-secret-key-12345"
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  userID,
		"role": role,
		"jti":  "test-jti-12345",
	})
	return token.SignedString([]byte(jwtSecret))
}
