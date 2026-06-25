package tests

import (
	"context"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	"ecommerce/internal/queue"
	"ecommerce/internal/repo"
	"ecommerce/internal/service"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v72"
)

func TestOrderCalc_Pricing(t *testing.T) {
	ctx := context.Background()

	// Register Stripe mock backend
	mockBackend := &StripeMockBackend{
		MockStatus: stripe.PaymentIntentStatusRequiresPaymentMethod,
	}
	stripe.SetBackend(stripe.APIBackend, mockBackend)

	cfg := config.Config{
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBName:            getEnv("POSTGRES_DB", "app"),
		DBUser:            getEnv("POSTGRES_USER", "app"),
		DBPassword:        getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:            getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:         "disable",
		JWTAccessSecret:   "test-access-secret-key-12345",
		JWTRefreshSecret:  "test-refresh-secret-key-12345",
		DBEncryptionKey:   []byte("this-is-a-32-byte-encryption-key"),
		TaxRate:           0.20, // 20% tax rate
		StripeSecretKey:   "sk_test_mock_key_value",
		RabbitMQURL:       "",
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping OrderCalc test: database connection failed: %v", err)
	}
	defer pool.Close()

	// Clean tables
	_, _ = pool.Exec(ctx, "DELETE FROM order_items")
	_, _ = pool.Exec(ctx, "DELETE FROM order_addresses")
	_, _ = pool.Exec(ctx, "DELETE FROM orders")
	_, _ = pool.Exec(ctx, "DELETE FROM cart_items")
	_, _ = pool.Exec(ctx, "DELETE FROM carts")

	// Insert test products and shipping method
	p1ID, err := createTestProduct(ctx, pool, "Order Calc Product 1", "15.00", 100)
	if err != nil {
		t.Fatalf("Failed to create test product 1: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM products WHERE id = $1", p1ID)
	}()

	p2ID, err := createTestProduct(ctx, pool, "Order Calc Product 2", "22.50", 50)
	if err != nil {
		t.Fatalf("Failed to create test product 2: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM products WHERE id = $1", p2ID)
	}()

	shipMethodID, err := createTestShippingMethod(ctx, pool, "Premium Shipping", "8.50")
	if err != nil {
		t.Fatalf("Failed to create test shipping method: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM shipping_methods WHERE id = $1", shipMethodID)
	}()

	// Initialize repos and services
	productRepo := repo.NewProductRepo(pool)
	cartRepo := repo.NewCartRepo(pool)
	orderRepo := repo.NewOrderRepo(pool, cfg.DBEncryptionKey)
	paymentRepo := repo.NewPaymentRepo(pool, cfg.DBEncryptionKey)
	shippingRepo := repo.NewShippingRepo(pool)
	eventBus := queue.NewSyncEventBus()
	mailSvc := service.NewMailService(cfg)

	cartSvc := service.NewCartService(cartRepo, productRepo)
	orderSvc := service.NewOrderService(
		orderRepo, paymentRepo, cartRepo, productRepo, shippingRepo, cfg, eventBus, mailSvc,
	)

	// Set up guest cart
	guestToken := "order-calc-test-token-" + uuid.New().String()
	_, activeToken, _, err := cartSvc.AddCartItem(ctx, nil, &guestToken, p1ID, 2) // 2 * 15.00 = 30.00
	if err != nil {
		t.Fatalf("Failed to add first item: %v", err)
	}
	_, _, _, err = cartSvc.AddCartItem(ctx, nil, &activeToken, p2ID, 1) // 1 * 22.50 = 22.50
	if err != nil {
		t.Fatalf("Failed to add second item: %v", err)
	}

	// Expected Totals:
	// Subtotal: 30.00 + 22.50 = 52.50
	// Shipping: 8.50
	// Tax: 52.50 * 0.20 = 10.50
	// Grand Total: 52.50 + 8.50 + 10.50 = 71.50

	shippingAddr := domain.Address{
		FullName:   "Jane Doe",
		Line1:      "456 Oak Rd",
		City:       "Tampere",
		PostalCode: "33100",
		Country:    "FI",
	}
	billingAddr := shippingAddr

	// Create order and calculate pricing
	order, _, err := orderSvc.CreateOrder(
		ctx,
		nil,
		&activeToken,
		"calc-test@example.com",
		shippingAddr,
		billingAddr,
		shipMethodID,
	)
	if err != nil {
		t.Fatalf("Failed to create order: %v", err)
	}

	// Assertions
	if order.Subtotal != "52.50" {
		t.Errorf("Expected Subtotal '52.50', got %q", order.Subtotal)
	}
	if order.ShippingTotal != "8.50" {
		t.Errorf("Expected ShippingTotal '8.50', got %q", order.ShippingTotal)
	}
	if order.TaxTotal != "10.50" {
		t.Errorf("Expected TaxTotal '10.50', got %q", order.TaxTotal)
	}
	if order.GrandTotal != "71.50" {
		t.Errorf("Expected GrandTotal '71.50', got %q", order.GrandTotal)
	}

	// Verify order status
	if order.Status != "PENDING_PAYMENT" {
		t.Errorf("Expected status 'PENDING_PAYMENT', got %q", order.Status)
	}
}

func createTestShippingMethod(ctx context.Context, pool *pgxpool.Pool, name string, price string) (string, error) {
	id := uuid.New().String()
	_, err := pool.Exec(ctx, `
		INSERT INTO shipping_methods (id, name, price, estimated_days, active)
		VALUES ($1, $2, $3, 3, true)
	`, id, name, price)
	if err != nil {
		return "", err
	}
	return id, nil
}
