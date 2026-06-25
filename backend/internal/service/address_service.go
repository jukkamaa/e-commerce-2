package service

import (
	"context"
	"ecommerce/internal/domain"
)

// AddressRepository abstracts data access operations for user addresses.
type AddressRepository interface {
	Create(ctx context.Context, addr *domain.Address) (string, error)
	GetByID(ctx context.Context, id string) (*domain.Address, error)
	ListByUserID(ctx context.Context, userID string) ([]*domain.Address, error)
	Update(ctx context.Context, addr *domain.Address) error
	Delete(ctx context.Context, id string) error
}

// AddressService orchestrates address book business logic.
type AddressService struct {
	repo AddressRepository
}

// NewAddressService constructs a new AddressService.
func NewAddressService(repo AddressRepository) *AddressService {
	return &AddressService{repo: repo}
}

// Create stores a new address in the database.
func (s *AddressService) Create(ctx context.Context, addr *domain.Address) (string, error) {
	return s.repo.Create(ctx, addr)
}

// GetByID returns a single address by its UUID.
func (s *AddressService) GetByID(ctx context.Context, id string) (*domain.Address, error) {
	return s.repo.GetByID(ctx, id)
}

// ListByUserID returns all saved addresses for a given user.
func (s *AddressService) ListByUserID(ctx context.Context, userID string) ([]*domain.Address, error) {
	return s.repo.ListByUserID(ctx, userID)
}

// Update updates an existing address in the user's address book.
func (s *AddressService) Update(ctx context.Context, addr *domain.Address) error {
	return s.repo.Update(ctx, addr)
}

// Delete removes an address entry from the database.
func (s *AddressService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}
