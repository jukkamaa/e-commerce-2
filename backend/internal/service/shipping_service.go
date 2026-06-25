package service

import (
	"context"
	"ecommerce/internal/domain"
)

// ShippingRepository abstracts data access operations for shipping methods.
type ShippingRepository interface {
	ListActive(ctx context.Context) ([]*domain.ShippingMethod, error)
}

// ShippingService manages shipping method logic.
type ShippingService struct {
	repo ShippingRepository
}

// NewShippingService constructs a new ShippingService.
func NewShippingService(repo ShippingRepository) *ShippingService {
	return &ShippingService{repo: repo}
}

// ListActive returns all active shipping rates.
func (s *ShippingService) ListActive(ctx context.Context) ([]*domain.ShippingMethod, error) {
	return s.repo.ListActive(ctx)
}
