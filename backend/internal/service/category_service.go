// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"context"
	"ecommerce/internal/domain"
)

// CategoryRepository defines the interface for category data access.
// It abstracts the underlying storage mechanism (e.g., database),
// allowing the service to be decoupled from the specific implementation.
type CategoryRepository interface {
	List(ctx context.Context) ([]domain.Category, error)
}

// CategoryService handles business logic related to categories.
// It acts as an intermediary between the HTTP handlers and the data repository.
type CategoryService struct {
	repo CategoryRepository
}

// NewCategoryService creates a new instance of CategoryService.
// It takes a CategoryRepository as a dependency, enabling dependency injection.
func NewCategoryService(repo CategoryRepository) *CategoryService {
	return &CategoryService{repo: repo}
}

// List retrieves all categories from the repository.
// Currently, it delegates the call directly to the repository. Future business logic
// (e.g., filtering or caching) would be added here.
func (s *CategoryService) List(ctx context.Context) ([]domain.Category, error) {
	return s.repo.List(ctx)
}
