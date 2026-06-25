package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ecommerce/internal/service"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v72"
)

func TestCheckoutFlow_RegistrationAndAuth(t *testing.T) {
	// 1. Setup mock backend and get router/db pool
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusRequiresPaymentMethod,
	}
	ctx, pool, router, _, _, _ := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	// Clear captured emails
	service.SentEmailsMu.Lock()
	service.SentEmails = nil
	service.SentEmailsMu.Unlock()

	// Cleanup user table for test email
	testEmail := fmt.Sprintf("checkout_auth_%d@example.com", time.Now().UnixNano())
	_, _ = pool.Exec(ctx, "DELETE FROM users WHERE email = $1", testEmail)

	// 2. Register user (Verify registration + reCAPTCHA bypass with empty token)
	wReg := httptest.NewRecorder()
	regBody, _ := json.Marshal(map[string]string{
		"email":        testEmail,
		"password":     "SecurePassword123!",
		"captchaToken": "", // Empty token to verify bypass under RecaptchaSecret == ""
	})
	reqReg, _ := http.NewRequest("POST", "/api/v1/auth/register", bytes.NewBuffer(regBody))
	reqReg.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wReg, reqReg)

	if wReg.Code != http.StatusCreated {
		t.Fatalf("Registration failed, status: %d, body: %s", wReg.Code, wReg.Body.String())
	}

	// 3. Verify that email verification token was captured in mock mailer
	service.SentEmailsMu.Lock()
	var verifyToken string
	for _, email := range service.SentEmails {
		if email.ToEmail == testEmail && email.EmailType == "VERIFICATION" {
			verifyToken = email.Token
		}
	}
	service.SentEmails = nil // Reset for future calls
	service.SentEmailsMu.Unlock()

	if verifyToken == "" {
		t.Fatalf("Verification token was not captured in mock mailer")
	}

	// 4. Verify email using the token
	wVerify := httptest.NewRecorder()
	verifyBody, _ := json.Marshal(map[string]string{
		"token": verifyToken,
	})
	reqVerify, _ := http.NewRequest("POST", "/api/v1/auth/verify-email", bytes.NewBuffer(verifyBody))
	reqVerify.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wVerify, reqVerify)

	if wVerify.Code != http.StatusOK {
		t.Fatalf("Email verification failed, status: %d, body: %s", wVerify.Code, wVerify.Body.String())
	}

	// 5. Log in user
	wLogin := httptest.NewRecorder()
	loginBody, _ := json.Marshal(map[string]string{
		"email":    testEmail,
		"password": "SecurePassword123!",
	})
	reqLogin, _ := http.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	reqLogin.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wLogin, reqLogin)

	if wLogin.Code != http.StatusOK {
		t.Fatalf("Login failed, status: %d, body: %s", wLogin.Code, wLogin.Body.String())
	}

	// Extract access token and refresh token cookie
	var loginResp map[string]any
	_ = json.Unmarshal(wLogin.Body.Bytes(), &loginResp)
	accessToken, _ := loginResp["access_token"].(string)
	if accessToken == "" {
		t.Fatalf("Failed to retrieve access token from login response")
	}

	cookies := wLogin.Result().Cookies()
	var refreshTokenCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "refresh_token" {
			refreshTokenCookie = c
		}
	}
	if refreshTokenCookie == nil || refreshTokenCookie.Value == "" {
		t.Fatalf("Failed to retrieve refresh_token cookie from login response")
	}

	// 6. Verify persistent session via token refresh (POST `/auth/refresh`)
	wRefresh := httptest.NewRecorder()
	reqRefresh, _ := http.NewRequest("POST", "/api/v1/auth/refresh", nil)
	reqRefresh.AddCookie(refreshTokenCookie)
	router.ServeHTTP(wRefresh, reqRefresh)

	if wRefresh.Code != http.StatusOK {
		t.Fatalf("Token refresh failed, status: %d, body: %s", wRefresh.Code, wRefresh.Body.String())
	}

	var refreshResp map[string]any
	_ = json.Unmarshal(wRefresh.Body.Bytes(), &refreshResp)
	newAccessToken, _ := refreshResp["access_token"].(string)
	if newAccessToken == "" {
		t.Fatalf("Failed to retrieve new access token from refresh response")
	}

	refreshCookies := wRefresh.Result().Cookies()
	var newRefreshTokenCookie *http.Cookie
	for _, c := range refreshCookies {
		if c.Name == "refresh_token" {
			newRefreshTokenCookie = c
		}
	}
	if newRefreshTokenCookie == nil || newRefreshTokenCookie.Value == "" {
		t.Fatalf("Failed to retrieve rotated refresh_token cookie from refresh response")
	}

	if newRefreshTokenCookie.Value == refreshTokenCookie.Value {
		t.Errorf("Refresh token cookie was not rotated")
	}

	// 7. Verify the new access token can be used on protected endpoints
	wCart := httptest.NewRecorder()
	reqCart, _ := http.NewRequest("GET", "/api/v1/cart", nil)
	reqCart.Header.Set("Authorization", "Bearer "+newAccessToken)
	router.ServeHTTP(wCart, reqCart)

	if wCart.Code != http.StatusOK {
		t.Errorf("Failed to query /cart using rotated token, status: %d, body: %s", wCart.Code, wCart.Body.String())
	}
}

func TestCheckoutFlow_CheckoutAndPayment(t *testing.T) {
	// 1. Setup Stripe mock backend with status Succeeded
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusSucceeded,
	}
	ctx, pool, router, productID, initialStock, shippingMethodID := setupTestRouterAndDBWithMockStripe(t, mockBackend)
	defer pool.Close()

	// Clear captured emails
	service.SentEmailsMu.Lock()
	service.SentEmails = nil
	service.SentEmailsMu.Unlock()

	guestCartToken := "checkout-success-token-" + uuid.New().String()
	cartID := prepareCart(t, ctx, pool, router, guestCartToken, productID)

	// 2. Execute checkout / create order
	wOrder := httptest.NewRecorder()
	orderPayload := map[string]any{
		"email": "checkout-success@example.com",
		"shipping_address": map[string]any{
			"full_name":   "Alice Checkout",
			"line1":       "123 Success Ln",
			"city":        "Espoo",
			"postal_code": "02100",
			"country":     "FI",
		},
		"billing_address": map[string]any{
			"full_name":   "Alice Checkout",
			"line1":       "123 Success Ln",
			"city":        "Espoo",
			"postal_code": "02100",
			"country":     "FI",
		},
		"shipping_method_id": shippingMethodID,
	}
	orderBody, _ := json.Marshal(orderPayload)
	reqOrder, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(orderBody))
	reqOrder.Header.Set("Content-Type", "application/json")
	reqOrder.AddCookie(&http.Cookie{Name: "cart_token", Value: guestCartToken})
	router.ServeHTTP(wOrder, reqOrder)

	if wOrder.Code != http.StatusCreated {
		t.Fatalf("Create order failed, status: %d, body: %s", wOrder.Code, wOrder.Body.String())
	}

	var resp map[string]any
	_ = json.Unmarshal(wOrder.Body.Bytes(), &resp)
	orderID, _ := resp["order_id"].(string)
	if orderID == "" {
		t.Fatalf("Response missing order_id")
	}

	// Verify order status is PENDING_PAYMENT initially
	var initialStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&initialStatus)
	if initialStatus != "PENDING_PAYMENT" {
		t.Errorf("Expected initial status PENDING_PAYMENT, got %q", initialStatus)
	}

	// 3. Confirm Payment (triggers Stripe get success status and transitions state)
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
		t.Fatalf("Payment confirmation failed, status: %d, body: %s", wConfirm.Code, wConfirm.Body.String())
	}

	// 4. Assert order status transitions to PAID
	var finalStatus string
	_ = pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", orderID).Scan(&finalStatus)
	if finalStatus != "PAID" {
		t.Errorf("Expected final status PAID, got %q", finalStatus)
	}

	// 5. Assert stock decreased by 1
	var currentStock int
	_ = pool.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", productID).Scan(&currentStock)
	if currentStock != initialStock-1 {
		t.Errorf("Expected stock %d, got %d", initialStock-1, currentStock)
	}

	// 6. Assert cart cleared
	var cartItemsCount int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM cart_items WHERE cart_id = $1", cartID).Scan(&cartItemsCount)
	if cartItemsCount != 0 {
		t.Errorf("Expected cart to be cleared, got count %d", cartItemsCount)
	}

	// 7. Assert success email gets captured in the mock mailer
	service.SentEmailsMu.Lock()
	var confirmationEmailFound bool
	for _, email := range service.SentEmails {
		if email.ToEmail == "checkout-success@example.com" && email.EmailType == "ORDER_CONFIRMATION" {
			confirmationEmailFound = true
			if email.OrderID != orderID {
				t.Errorf("Captured email order ID %s does not match expected order ID %s", email.OrderID, orderID)
			}
		}
	}
	service.SentEmailsMu.Unlock()

	if !confirmationEmailFound {
		t.Errorf("Expected order confirmation email to be captured in mock mailer")
	}
}
