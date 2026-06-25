package service

import (
	"context"
	"errors"
	"fmt"

	"ecommerce/internal/domain"
	"ecommerce/internal/repo"

	"github.com/google/uuid"
)

// ErrStockExceeded is returned when the requested quantity exceeds catalog inventory.
var ErrStockExceeded = errors.New("Requested quantity exceeds available stock")

// CartService coordinates cart operations and business rules.
type CartService struct {
	cartRepo    *repo.CartRepo
	productRepo *repo.ProductRepo
}

// NewCartService constructs and returns a new CartService instance.
func NewCartService(cartRepo *repo.CartRepo, productRepo *repo.ProductRepo) *CartService {
	return &CartService{
		cartRepo:    cartRepo,
		productRepo: productRepo,
	}
}

// GetCart retrieves a user's or guest's cart along with recommended products.
func (s *CartService) GetCart(ctx context.Context, userID *string, cartToken *string) (*domain.Cart, []domain.Product, error) {
	var cart *domain.Cart
	var err error

	if userID != nil && *userID != "" {
		cart, err = s.cartRepo.GetCartByUserID(ctx, *userID)
	} else if cartToken != nil && *cartToken != "" {
		cart, err = s.cartRepo.GetCartByToken(ctx, *cartToken)
	}

	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Cart not found, return empty cart
			return s.emptyCartResponse(ctx)
		}
		return nil, nil, fmt.Errorf("failed to retrieve cart: %w", err)
	}

	if cart == nil {
		return s.emptyCartResponse(ctx)
	}

	// Dynamic Recommendations:
	// 1. Gather all category IDs in the cart
	// 2. Gather product IDs to exclude from recommendations
	categoryIDsMap := make(map[string]bool)
	var categoryIDs []string
	var excludeProductIDs []string

	for _, item := range cart.Items {
		excludeProductIDs = append(excludeProductIDs, item.ProductID)
		// Fetch product to find its category ID
		p, err := s.productRepo.GetByID(ctx, item.ProductID)
		if err == nil && p.CategoryID != nil && *p.CategoryID != "" {
			if !categoryIDsMap[*p.CategoryID] {
				categoryIDsMap[*p.CategoryID] = true
				categoryIDs = append(categoryIDs, *p.CategoryID)
			}
		}
	}

	recommended, err := s.cartRepo.GetRecommendedProducts(ctx, categoryIDs, excludeProductIDs)
	if err != nil {
		recommended = []domain.Product{}
	}

	return cart, recommended, nil
}

// AddCartItem adds a product to a guest or user cart. If no cart exists, a new one is created.
// Returns the updated cart, the active/new cart token (if guest), and an error.
func (s *CartService) AddCartItem(ctx context.Context, userID *string, cartToken *string, productID string, qty int) (*domain.Cart, string, []domain.Product, error) {
	if qty <= 0 {
		return nil, "", nil, ErrValidation
	}

	// 1. Verify catalog product and check stock
	product, err := s.productRepo.GetByID(ctx, productID)
	if err != nil {
		return nil, "", nil, err
	}

	// 2. Locate or create cart
	var cart *domain.Cart
	var activeToken string

	if userID != nil && *userID != "" {
		cart, err = s.cartRepo.GetCartByUserID(ctx, *userID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				cart = &domain.Cart{
					UserID: userID,
				}
				err = s.cartRepo.CreateCart(ctx, cart)
				if err != nil {
					return nil, "", nil, err
				}
			} else {
				return nil, "", nil, err
			}
		}
	} else {
		// Guest user
		if cartToken != nil && *cartToken != "" {
			cart, err = s.cartRepo.GetCartByToken(ctx, *cartToken)
			if err == nil {
				activeToken = *cartToken
			}
		}

		if cart == nil {
			newToken := uuid.New().String()
			cart = &domain.Cart{
				CartToken: &newToken,
			}
			err = s.cartRepo.CreateCart(ctx, cart)
			if err != nil {
				return nil, "", nil, err
			}
			activeToken = newToken
		}
	}

	// 3. Add or update cart item
	existingItem, err := s.cartRepo.GetCartItemByProduct(ctx, cart.ID, productID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, "", nil, err
	}

	if existingItem != nil {
		newQty := existingItem.Qty + qty
		if newQty > product.StockQty {
			return nil, "", nil, ErrStockExceeded
		}
		err = s.cartRepo.UpdateCartItemQty(ctx, existingItem.ID, newQty)
	} else {
		if qty > product.StockQty {
			return nil, "", nil, ErrStockExceeded
		}
		err = s.cartRepo.AddCartItem(ctx, cart.ID, productID, qty, product.Price)
	}

	if err != nil {
		return nil, "", nil, err
	}

	// 4. Fetch updated cart and recommendations
	updatedCart, recommended, err := s.GetCart(ctx, userID, &activeToken)
	return updatedCart, activeToken, recommended, err
}

// UpdateCartItem updates the quantity of an existing item in the cart.
func (s *CartService) UpdateCartItem(ctx context.Context, userID *string, cartToken *string, itemID string, qty int) (*domain.Cart, []domain.Product, error) {
	if qty <= 0 {
		return nil, nil, ErrValidation
	}

	// 1. Fetch cart item
	item, err := s.cartRepo.GetCartItem(ctx, itemID)
	if err != nil {
		return nil, nil, err
	}

	// 2. Fetch parent cart to verify ownership
	cart, _, err := s.GetCart(ctx, userID, cartToken)
	if err != nil {
		return nil, nil, err
	}
	if cart.ID != item.CartID {
		return nil, nil, ErrUnauthorized
	}

	// 3. Verify stock
	product, err := s.productRepo.GetByID(ctx, item.ProductID)
	if err != nil {
		return nil, nil, err
	}
	if qty > product.StockQty {
		return nil, nil, ErrStockExceeded
	}

	// 4. Update quantity
	err = s.cartRepo.UpdateCartItemQty(ctx, itemID, qty)
	if err != nil {
		return nil, nil, err
	}

	// 5. Return updated cart
	return s.GetCart(ctx, userID, cartToken)
}

// DeleteCartItem removes an item from the cart.
func (s *CartService) DeleteCartItem(ctx context.Context, userID *string, cartToken *string, itemID string) (*domain.Cart, []domain.Product, error) {
	// 1. Fetch cart item
	item, err := s.cartRepo.GetCartItem(ctx, itemID)
	if err != nil {
		return nil, nil, err
	}

	// 2. Fetch parent cart to verify ownership
	cart, _, err := s.GetCart(ctx, userID, cartToken)
	if err != nil {
		return nil, nil, err
	}
	if cart.ID != item.CartID {
		return nil, nil, ErrUnauthorized
	}

	// 3. Delete item
	err = s.cartRepo.DeleteCartItem(ctx, itemID)
	if err != nil {
		return nil, nil, err
	}

	// 4. Return updated cart
	return s.GetCart(ctx, userID, cartToken)
}

// MergeCart merges the guest cart into the user's permanent cart.
func (s *CartService) MergeCart(ctx context.Context, cartToken string, userID string) error {
	if cartToken == "" || userID == "" {
		return nil
	}
	return s.cartRepo.MergeCarts(ctx, cartToken, userID)
}

// emptyCartResponse returns an empty cart object and default recommended products.
func (s *CartService) emptyCartResponse(ctx context.Context) (*domain.Cart, []domain.Product, error) {
	recommended, err := s.cartRepo.GetRecommendedProducts(ctx, nil, nil)
	if err != nil {
		recommended = []domain.Product{}
	}

	return &domain.Cart{
		Items: []domain.CartItem{},
	}, recommended, nil
}
