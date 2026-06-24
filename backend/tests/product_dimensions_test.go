package tests

import (
	"context"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
)

// TestProductRepo_DimensionsAndWeights verifies that we can fetch metric and imperial dimensions and weights successfully.
func TestProductRepo_DimensionsAndWeights(t *testing.T) {
	// Create context for database queries
	ctx := context.Background()

	// Configuration with mapped Postgres port
	cfg := config.Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBName:     getEnv("POSTGRES_DB", "app"),
		DBUser:     getEnv("POSTGRES_USER", "app"),
		DBPassword: getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:     getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:  "disable",
	}

	// Initialize the Postgres connection pool
	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	// Initialize product repository
	r := repo.NewProductRepo(pool)

	// Filter specifically for Laptop UltraBook
	filter := domain.ProductFilter{
		Query: "Laptop UltraBook",
	}

	// Fetch products from the database
	products, err := r.List(ctx, filter)
	if err != nil {
		t.Fatalf("Unexpected error listing products: %v", err)
	}

	// Skip if seeded data is missing
	if len(products) == 0 {
		t.Skip("Seeded 'Laptop UltraBook' not found, skipping validation")
	}

	// Assert metric and imperial weight/dimension values match the seeded values
	laptop := products[0]

	// 1. Verify metric weight (1.30 kg)
	if laptop.WeightMetric == nil || *laptop.WeightMetric != 1.3000 {
		t.Errorf("Expected weight_metric to be 1.3000, got %v", laptop.WeightMetric)
	}

	// 2. Verify imperial weight (2.87 lbs)
	if laptop.WeightImperial == nil || *laptop.WeightImperial != 2.8700 {
		t.Errorf("Expected weight_imperial to be 2.8700, got %v", laptop.WeightImperial)
	}

	// 3. Verify metric dimensions (31.0 x 22.0 x 1.5 cm)
	if laptop.WidthMetric == nil || *laptop.WidthMetric != 31.0000 {
		t.Errorf("Expected width_metric to be 31.0000, got %v", laptop.WidthMetric)
	}
	if laptop.HeightMetric == nil || *laptop.HeightMetric != 22.0000 {
		t.Errorf("Expected height_metric to be 22.0000, got %v", laptop.HeightMetric)
	}
	if laptop.DepthMetric == nil || *laptop.DepthMetric != 1.5000 {
		t.Errorf("Expected depth_metric to be 1.5000, got %v", laptop.DepthMetric)
	}

	// 4. Verify imperial dimensions (12.20 x 8.66 x 0.59 in)
	if laptop.WidthImperial == nil || *laptop.WidthImperial != 12.2000 {
		t.Errorf("Expected width_imperial to be 12.2000, got %v", laptop.WidthImperial)
	}
	if laptop.HeightImperial == nil || *laptop.HeightImperial != 8.6600 {
		t.Errorf("Expected height_imperial to be 8.6600, got %v", laptop.HeightImperial)
	}
	if laptop.DepthImperial == nil || *laptop.DepthImperial != 0.5900 {
		t.Errorf("Expected depth_imperial to be 0.5900, got %v", laptop.DepthImperial)
	}
}
