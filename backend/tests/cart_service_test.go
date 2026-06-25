package tests

import (
	"context"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/repo"
	"ecommerce/internal/service"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCartService_DuplicatesAndSubtotals(t *testing.T) {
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

	// Cleanup tables
	_, _ = pool.Exec(ctx, "DELETE FROM cart_items")
	_, _ = pool.Exec(ctx, "DELETE FROM carts")

	// Create test products with known prices and stock
	p1ID, err := createTestProduct(ctx, pool, "Test Cart Product 1", "12.50", 100)
	if err != nil {
		t.Fatalf("Failed to create test product 1: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM products WHERE id = $1", p1ID)
	}()

	p2ID, err := createTestProduct(ctx, pool, "Test Cart Product 2", "18.75", 50)
	if err != nil {
		t.Fatalf("Failed to create test product 2: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM products WHERE id = $1", p2ID)
	}()

	productRepo := repo.NewProductRepo(pool)
	cartRepo := repo.NewCartRepo(pool)
	svc := service.NewCartService(cartRepo, productRepo)

	// Step 1: Add a product to the cart (quantity 2)
	guestToken := "cart-service-test-token-" + uuid.New().String()
	cart, activeToken, _, err := svc.AddCartItem(ctx, nil, &guestToken, p1ID, 2)
	if err != nil {
		t.Fatalf("Failed to add first item: %v", err)
	}
	if activeToken == "" {
		t.Errorf("Expected activeToken to be non-empty")
	}

	if len(cart.Items) != 1 {
		t.Fatalf("Expected 1 cart item, got %d", len(cart.Items))
	}
	if cart.Items[0].ProductID != p1ID {
		t.Errorf("Expected product ID %s, got %s", p1ID, cart.Items[0].ProductID)
	}
	if cart.Items[0].Qty != 2 {
		t.Errorf("Expected quantity 2, got %d", cart.Items[0].Qty)
	}
	if cart.Items[0].Subtotal != "25.00" {
		t.Errorf("Expected subtotal '25.00', got %q", cart.Items[0].Subtotal)
	}

	// Step 2: Add duplicate of the first product (quantity 3)
	cart, _, _, err = svc.AddCartItem(ctx, nil, &activeToken, p1ID, 3)
	if err != nil {
		t.Fatalf("Failed to add duplicate item: %v", err)
	}
	if len(cart.Items) != 1 {
		t.Fatalf("Expected 1 cart item after duplicate addition, got %d", len(cart.Items))
	}
	if cart.Items[0].Qty != 5 {
		t.Errorf("Expected quantity 5, got %d", cart.Items[0].Qty)
	}
	if cart.Items[0].Subtotal != "62.50" {
		t.Errorf("Expected subtotal '62.50', got %q", cart.Items[0].Subtotal)
	}

	// Step 3: Add second product (quantity 1)
	cart, _, _, err = svc.AddCartItem(ctx, nil, &activeToken, p2ID, 1)
	if err != nil {
		t.Fatalf("Failed to add second item: %v", err)
	}
	if len(cart.Items) != 2 {
		t.Fatalf("Expected 2 cart items, got %d", len(cart.Items))
	}

	// Verify subtotals of both items
	var p1Found, p2Found bool
	for _, item := range cart.Items {
		if item.ProductID == p1ID {
			p1Found = true
			if item.Qty != 5 {
				t.Errorf("Expected p1 qty 5, got %d", item.Qty)
			}
			if item.Subtotal != "62.50" {
				t.Errorf("Expected p1 subtotal '62.50', got %q", item.Subtotal)
			}
		} else if item.ProductID == p2ID {
			p2Found = true
			if item.Qty != 1 {
				t.Errorf("Expected p2 qty 1, got %d", item.Qty)
			}
			if item.Subtotal != "18.75" {
				t.Errorf("Expected p2 subtotal '18.75', got %q", item.Subtotal)
			}
		}
	}
	if !p1Found || !p2Found {
		t.Errorf("Expected both products in the cart, p1Found=%t, p2Found=%t", p1Found, p2Found)
	}

	// Step 4: Remove the first product
	var p1ItemID string
	for _, item := range cart.Items {
		if item.ProductID == p1ID {
			p1ItemID = item.ID
		}
	}
	if p1ItemID == "" {
		t.Fatalf("Could not find item ID for product 1")
	}

	cart, _, err = svc.DeleteCartItem(ctx, nil, &activeToken, p1ItemID)
	if err != nil {
		t.Fatalf("Failed to delete cart item: %v", err)
	}

	if len(cart.Items) != 1 {
		t.Fatalf("Expected 1 cart item remaining, got %d", len(cart.Items))
	}
	if cart.Items[0].ProductID != p2ID {
		t.Errorf("Expected remaining product to be p2 (%s), got %s", p2ID, cart.Items[0].ProductID)
	}
	if cart.Items[0].Subtotal != "18.75" {
		t.Errorf("Expected subtotal '18.75', got %q", cart.Items[0].Subtotal)
	}
}

func createTestProduct(ctx context.Context, pool *pgxpool.Pool, name string, price string, stock int) (string, error) {
	id := uuid.New().String()
	_, err := pool.Exec(ctx, `
		INSERT INTO products (id, name, description, price, stock_qty, attributes, created_at, updated_at)
		VALUES ($1, $2, 'Test description', $3, $4, '{}', NOW(), NOW())
	`, id, name, price, stock)
	if err != nil {
		return "", err
	}
	return id, nil
}
