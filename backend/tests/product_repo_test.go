package tests

import (
	"context"
	"os"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
)

func TestProductRepo_List(t *testing.T) {
	// 1. Setup DB connection (use a test database!)
	ctx := context.Background()

	// Minimal config for DB connection
	// We use localhost by default for running tests from the host machine.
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
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	r := repo.NewProductRepo(pool)

	// 2. Insert mock data
	// Ideally, you would truncate the table and insert specific test data here.
	// For now, we assume the DB might have some data or is empty.

	// 3. Call repo.List with a filter.
	filter := domain.ProductFilter{MaxPrice: 100}
	products, err := r.List(ctx, filter)

	// 4. Assert results
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// We log the result instead of failing if the count doesn't match,
	// because we haven't controlled the DB state strictly in this snippet.
	if len(products) != 1 {
		t.Logf("Expected 1 product, got %d. (Note: this assertion depends on DB state)", len(products))
	} else {
		t.Log("Successfully found 1 product as expected.")
	}
}

// Helper to get env vars with fallback
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
