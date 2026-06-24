package tests

import (
	"encoding/json"
	"testing"
	"time"

	"ecommerce/internal/domain"
)

func TestProductModel_Properties(t *testing.T) {
	// Create pointers to float values
	wMetric := 1.5
	wiMetric := 30.0
	hMetric := 20.0
	dMetric := 10.0

	wImperial := 3.3
	wiImperial := 11.8
	hImperial := 7.87
	dImperial := 3.93

	catID := "cat-uuid"
	brand := "ExampleBrand"

	prod := domain.Product{
		ID:             "product-uuid",
		Name:           "Premium Running Shoes",
		Description:    "Comfortable running shoes",
		Price:          "120.50",
		StockQty:       50,
		CategoryID:     &catID,
		Brand:          &brand,
		Attributes:     map[string]any{"color": "blue", "size": 42},
		WeightMetric:   &wMetric,
		WidthMetric:    &wiMetric,
		HeightMetric:   &hMetric,
		DepthMetric:    &dMetric,
		WeightImperial: &wImperial,
		WidthImperial:  &wiImperial,
		HeightImperial: &hImperial,
		DepthImperial:  &dImperial,
		AvgRating:      4.75,
		Images: []domain.ProductImage{
			{ID: "image-1", URL: "http://example.com/main.jpg", IsMain: true},
			{ID: "image-2", URL: "http://example.com/side.jpg", IsMain: false},
		},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 1. Verify basic data structures
	if prod.ID != "product-uuid" {
		t.Errorf("Expected ID product-uuid, got %s", prod.ID)
	}
	if prod.Price != "120.50" {
		t.Errorf("Expected Price 120.50, got %s", prod.Price)
	}
	if prod.StockQty != 50 {
		t.Errorf("Expected StockQty 50, got %d", prod.StockQty)
	}
	if *prod.CategoryID != "cat-uuid" {
		t.Errorf("Expected CategoryID cat-uuid, got %s", *prod.CategoryID)
	}
	if *prod.Brand != "ExampleBrand" {
		t.Errorf("Expected Brand ExampleBrand, got %s", *prod.Brand)
	}
	if prod.AvgRating != 4.75 {
		t.Errorf("Expected AvgRating 4.75, got %f", prod.AvgRating)
	}

	// 2. Verify metric / imperial weight & dimensions
	if *prod.WeightMetric != 1.5 {
		t.Errorf("Expected WeightMetric 1.5, got %v", *prod.WeightMetric)
	}
	if *prod.WeightImperial != 3.3 {
		t.Errorf("Expected WeightImperial 3.3, got %v", *prod.WeightImperial)
	}
	if *prod.WidthMetric != 30.0 || *prod.WidthImperial != 11.8 {
		t.Errorf("Expected Width Metric/Imperial 30.0/11.8, got %v/%v", *prod.WidthMetric, *prod.WidthImperial)
	}

	// 3. Verify JSON serialization
	data, err := json.Marshal(prod)
	if err != nil {
		t.Fatalf("Failed to marshal Product: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal Product: %v", err)
	}

	if parsed["id"] != "product-uuid" {
		t.Errorf("Expected json id to be product-uuid, got %v", parsed["id"])
	}
	if parsed["price"] != "120.50" {
		t.Errorf("Expected json price to be 120.50, got %v", parsed["price"])
	}
}
