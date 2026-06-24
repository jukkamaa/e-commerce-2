// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"context"                   // pass context to repo methods
	"ecommerce/internal/domain" // Domain types
)

// ProductRepository defines the data contract required by the ProductService layer.
// Principle: High-level modules depend on abstractions (interfaces) rather than concrete implementations (DIP).
type ProductRepository interface {
	List(ctx context.Context, filter domain.ProductFilter) ([]domain.Product, error) // List products.
	GetByID(ctx context.Context, id string) (*domain.Product, error)                 // Get one product.
	ListBrands(ctx context.Context) ([]string, error)                                // List all product brands.
	GetSuggestions(ctx context.Context, prefix string) ([]string, error)            // Get search autocomplete suggestions.
}

// ProductService implements the business logic use cases for products and catalog management.
type ProductService struct {
	repo ProductRepository // Injected interface dependency representing the data access layer.
}

// NewProductService acts as a constructor function to instantiate a new ProductService with its repository dependency.
func NewProductService(repo ProductRepository) *ProductService {
	return &ProductService{repo: repo} // Store repo in service.
}

// List returns a filtered catalog of products matching the parameters defined in domain.ProductFilter.
func (s *ProductService) List(ctx context.Context, filter domain.ProductFilter) ([]domain.Product, error) {
	return s.repo.List(ctx, filter) // Forward call to repo.
}

// GetByID looks up and returns a single product using its unique UUID.
func (s *ProductService) GetByID(ctx context.Context, id string) (*domain.Product, error) {
	return s.repo.GetByID(ctx, id) // Forward call to repo.
}

// ListBrands retrieves a distinct list of product manufacturer/brand names from the repository layer.
func (s *ProductService) ListBrands(ctx context.Context) ([]string, error) {
	return s.repo.ListBrands(ctx)
}

// GetSuggestions retrieves autocomplete suggestions matching the input query string.
func (s *ProductService) GetSuggestions(ctx context.Context, prefix string) ([]string, error) {
	return s.repo.GetSuggestions(ctx, prefix)
}
