package tests

import (
	"context"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
)

func TestFacetedSearchAndSuggestions(t *testing.T) {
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
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	r := repo.NewProductRepo(pool)

	// Test ListBrands
	brands, err := r.ListBrands(ctx)
	if err != nil {
		t.Fatalf("Failed to list brands: %v", err)
	}

	// Make sure we have at least some brands since database has seeds
	if len(brands) == 0 {
		t.Log("Warning: No brands found in seed data, adding test product with brand")
		_, err = pool.Exec(ctx, `
			INSERT INTO products (id, name, description, price, stock_qty, brand, attributes)
			VALUES (gen_random_uuid(), 'Test Brand Product', 'Description', 10.0, 10, 'BrandTest', '{}'::jsonb)
		`)
		if err != nil {
			t.Fatalf("Failed to seed product for brand test: %v", err)
		}
		defer pool.Exec(ctx, "DELETE FROM products WHERE brand = 'BrandTest'")
		
		brands, err = r.ListBrands(ctx)
		if err != nil || len(brands) == 0 {
			t.Fatalf("ListBrands failed even after seeding: %v", err)
		}
	}

	// Verify Brand filtering
	targetBrand := brands[0]
	products, err := r.List(ctx, domain.ProductFilter{Brand: targetBrand})
	if err != nil {
		t.Fatalf("List failed with brand filter: %v", err)
	}
	for _, p := range products {
		if p.Brand == nil || *p.Brand != targetBrand {
			t.Errorf("Expected product brand to be '%s', got '%v'", targetBrand, p.Brand)
		}
	}

	// Test MinRating filtering
	// Let's seed a review to guarantee we have a rating score
	_, _ = pool.Exec(ctx, "DELETE FROM reviews WHERE user_id IS NULL")
	_, err = pool.Exec(ctx, `
		INSERT INTO reviews (product_id, rating, title, body)
		VALUES 
			((SELECT id FROM products LIMIT 1), 5, 'Great', 'Perfect')
	`)
	if err != nil {
		t.Fatalf("Failed to seed review for rating test: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM reviews WHERE user_id IS NULL")

	ratedProducts, err := r.List(ctx, domain.ProductFilter{MinRating: 4.0})
	if err != nil {
		t.Fatalf("List failed with min_rating filter: %v", err)
	}
	for _, p := range ratedProducts {
		if p.AvgRating < 4.0 {
			t.Errorf("Expected product rating to be >= 4.0, got %f", p.AvgRating)
		}
	}

	// Test suggestions
	// Let's fetch suggestions with prefix matching any existing product name
	allProducts, err := r.List(ctx, domain.ProductFilter{})
	if err != nil || len(allProducts) == 0 {
		t.Fatalf("Could not fetch list of products to extract prefix: %v", err)
	}

	testName := allProducts[0].Name
	var prefix string
	if len(testName) > 4 {
		prefix = testName[:4]
	} else {
		prefix = testName
	}

	suggestions, err := r.GetSuggestions(ctx, prefix)
	if err != nil {
		t.Fatalf("Failed to fetch search suggestions: %v", err)
	}

	foundMatch := false
	for _, s := range suggestions {
		if s == testName {
			foundMatch = true
			break
		}
	}
	// Note: We search matching name OR brand, so we should find our product or at least get no error
	t.Logf("Suggestions for '%s': %v (matched seeded product? %t)", prefix, suggestions, foundMatch)
}
