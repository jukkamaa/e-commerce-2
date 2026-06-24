package tests

import (
	"context"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
)

// TestProductRepo_SortByRating verifies that products are correctly sorted by their average review rating.
func TestProductRepo_SortByRating(t *testing.T) {
	// Create context for DB operations
	ctx := context.Background()

	// Configuration using the mapped Postgres port
	cfg := config.Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBName:     getEnv("POSTGRES_DB", "app"),
		DBUser:     getEnv("POSTGRES_USER", "app"),
		DBPassword: getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:     getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:  "disable",
	}

	// Connect to Postgres
	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	// Initialize product repository
	r := repo.NewProductRepo(pool)

	// Clean up and seed test reviews dynamically to handle DB truncation
	_, _ = pool.Exec(ctx, "DELETE FROM reviews WHERE user_id IS NULL")
	_, err = pool.Exec(ctx, `
		INSERT INTO reviews (product_id, rating, title, body)
		VALUES 
			((SELECT id FROM products WHERE name = 'Smartphone X Pro' LIMIT 1), 5, 'Loistava', 'Erittäin hyvä puhelin, loistava kamera!'),
			((SELECT id FROM products WHERE name = 'Smartphone X Pro' LIMIT 1), 4, 'Hyvä ostos', 'Toimii suorituskykyisesti ja akku kestää.'),
			((SELECT id FROM products WHERE name = 'Laptop UltraBook' LIMIT 1), 3, 'Keskinkertainen', 'Hieman hidas raskaassa käytössä, mutta kevyt kuljettaa.')
	`)
	if err != nil {
		t.Fatalf("Failed to seed reviews for sorting test: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM reviews WHERE user_id IS NULL")

	// Filter with rating sort
	filter := domain.ProductFilter{
		Sort: "rating",
	}

	// Fetch sorted products list
	products, err := r.List(ctx, filter)
	if err != nil {
		t.Fatalf("Unexpected error listing products: %v", err)
	}

	// Ensure we have at least 2 products to compare order
	if len(products) < 2 {
		t.Skip("Not enough seeded products to test rating sort")
	}

	// Find Smartphone X Pro and Laptop UltraBook indexes
	var smartphoneIdx, laptopIdx int
	var foundSmartphone, foundLaptop bool
	for idx, p := range products {
		if p.Name == "Smartphone X Pro" {
			smartphoneIdx = idx
			foundSmartphone = true
		} else if p.Name == "Laptop UltraBook" {
			laptopIdx = idx
			foundLaptop = true
		}
	}

	if !foundSmartphone || !foundLaptop {
		t.Skip("Seeded products for rating test not found, skipping assertions")
	}

	// Smartphone X Pro (avg rating 4.5) must appear before Laptop UltraBook (avg rating 3.0)
	if smartphoneIdx > laptopIdx {
		t.Errorf("Expected Smartphone X Pro (avg rating 4.5) to be sorted before Laptop UltraBook (avg rating 3.0)")
	}

	// Ensure AvgRating values are correctly populated in scanned structs
	if products[smartphoneIdx].AvgRating != 4.5 {
		t.Errorf("Expected Smartphone X Pro avg_rating to be 4.5, got %f", products[smartphoneIdx].AvgRating)
	}
	if products[laptopIdx].AvgRating != 3.0 {
		t.Errorf("Expected Laptop UltraBook avg_rating to be 3.0, got %f", products[laptopIdx].AvgRating)
	}
}

// TestProductRepo_SortByRelevance verifies that search results are ordered by text search relevance.
func TestProductRepo_SortByRelevance(t *testing.T) {
	// Create context for DB operations
	ctx := context.Background()

	// Configuration using the mapped Postgres port
	cfg := config.Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBName:     getEnv("POSTGRES_DB", "app"),
		DBUser:     getEnv("POSTGRES_USER", "app"),
		DBPassword: getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:     getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:  "disable",
	}

	// Connect to Postgres
	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	// Initialize product repository
	r := repo.NewProductRepo(pool)

	// Filter by query "headphones" and sort by FTS relevance
	filter := domain.ProductFilter{
		Query: "headphones",
		Sort:  "relevance",
	}

	// Fetch sorted products list
	products, err := r.List(ctx, filter)
	if err != nil {
		t.Fatalf("Unexpected error listing products: %v", err)
	}

	// The first match must be the exact headphones product (higher relevance than general descriptions)
	if len(products) == 0 {
		t.Skip("No products found matching 'headphones'")
	}

	if products[0].Name != "Wireless Noise Cancelling Headphones" {
		t.Errorf("Expected first relevance-sorted search result to be 'Wireless Noise Cancelling Headphones', got '%s'", products[0].Name)
	}
}
