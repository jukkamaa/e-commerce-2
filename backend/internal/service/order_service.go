package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
)

// OrderService handles order operations.
type OrderService struct {
	orderRepo   *repo.OrderRepo
	paymentRepo *repo.PaymentRepo
	cartRepo    *repo.CartRepo
	productRepo *repo.ProductRepo
	shippingRepo *repo.ShippingRepo
	cfg         config.Config
}

// NewOrderService constructs a new OrderService.
func NewOrderService(
	orderRepo *repo.OrderRepo,
	paymentRepo *repo.PaymentRepo,
	cartRepo *repo.CartRepo,
	productRepo *repo.ProductRepo,
	shippingRepo *repo.ShippingRepo,
	cfg config.Config,
) *OrderService {
	return &OrderService{
		orderRepo:    orderRepo,
		paymentRepo:  paymentRepo,
		cartRepo:     cartRepo,
		productRepo:  productRepo,
		shippingRepo: shippingRepo,
		cfg:          cfg,
	}
}

// CreateOrder places a new order, validates stock, calculates totals, and creates the pending order and payment records.
func (s *OrderService) CreateOrder(
	ctx context.Context,
	userID *string,
	cartToken *string,
	email string,
	shippingAddr domain.Address,
	billingAddr domain.Address,
	shippingMethodID string,
) (*domain.Order, string, error) {
	// 1. Fetch active cart
	var cart *domain.Cart
	var err error
	if userID != nil && *userID != "" {
		cart, err = s.cartRepo.GetCartByUserID(ctx, *userID)
	} else if cartToken != nil && *cartToken != "" {
		cart, err = s.cartRepo.GetCartByToken(ctx, *cartToken)
	} else {
		return nil, "", errors.New("unauthorized: missing user_id or cart_token")
	}

	if err != nil {
		return nil, "", fmt.Errorf("failed to retrieve cart: %w", err)
	}
	if cart == nil || len(cart.Items) == 0 {
		return nil, "", errors.New("cannot place order: cart is empty")
	}

	// 2. Validate product stock
	for _, item := range cart.Items {
		prod, err := s.productRepo.GetByID(ctx, item.ProductID)
		if err != nil {
			return nil, "", fmt.Errorf("product not found: %w", err)
		}
		if prod.StockQty < item.Qty {
			return nil, "", fmt.Errorf("requested quantity for %s exceeds available stock", prod.Name)
		}
	}

	// 3. Fetch shipping rate
	sm, err := s.shippingRepo.GetByID(ctx, shippingMethodID)
	if err != nil {
		return nil, "", fmt.Errorf("invalid shipping method: %w", err)
	}

	// 4. Calculate totals
	var subtotal float64
	for _, item := range cart.Items {
		price, err := strconv.ParseFloat(item.UnitPrice, 64)
		if err != nil {
			return nil, "", fmt.Errorf("invalid unit price format: %w", err)
		}
		subtotal += price * float64(item.Qty)
	}

	shippingPrice, err := strconv.ParseFloat(sm.Price, 64)
	if err != nil {
		return nil, "", fmt.Errorf("invalid shipping method price: %w", err)
	}

	taxTotal := subtotal * s.cfg.TaxRate
	grandTotal := subtotal + shippingPrice + taxTotal

	// 5. Build order and order items
	order := &domain.Order{
		Status:        "PENDING_PAYMENT",
		Currency:      "EUR",
		Subtotal:      fmt.Sprintf("%.2f", subtotal),
		ShippingTotal: fmt.Sprintf("%.2f", shippingPrice),
		TaxTotal:      fmt.Sprintf("%.2f", taxTotal),
		GrandTotal:    fmt.Sprintf("%.2f", grandTotal),
	}
	if userID != nil && *userID != "" {
		order.UserID = userID
	} else {
		order.GuestEmail = &email
	}

	var orderItems []domain.OrderItem
	for _, item := range cart.Items {
		orderItems = append(orderItems, domain.OrderItem{
			ProductID: item.ProductID,
			Qty:       item.Qty,
			UnitPrice: item.UnitPrice,
		})
	}

	// Persist order & items in a tx
	err = s.orderRepo.Create(ctx, order, orderItems)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save order: %w", err)
	}

	// Persist encrypted shipping and billing addresses
	err = s.orderRepo.SaveOrderAddresses(ctx, order.ID, shippingAddr, billingAddr)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save order addresses: %w", err)
	}

	// 6. Generate Stripe PaymentIntent simulation references
	providerRef := fmt.Sprintf("pi_sim_%d", time.Now().UnixNano())
	clientSecret := fmt.Sprintf("%s_secret_%d", providerRef, time.Now().UnixNano())

	payment := &domain.Payment{
		OrderID:       order.ID,
		Provider:      "stripe",
		ProviderRef:   &providerRef,
		Status:        "PENDING",
		CustomerEmail: &email,
	}

	_, err = s.paymentRepo.Create(ctx, payment)
	if err != nil {
		return nil, "", fmt.Errorf("failed to initialize payment record: %w", err)
	}

	return order, clientSecret, nil
}

// ConfirmPayment processes payment transaction results.
func (s *OrderService) ConfirmPayment(
	ctx context.Context,
	orderID string,
	paymentIntentID string,
	status string,
	failureReason *string,
	cardBrand string,
	cardLast4 string,
	cardExpMonth int,
	cardExpYear int,
	cartToken *string,
) error {
	// Retrieve payment record
	p, err := s.paymentRepo.GetByOrderID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("payment transaction record not found: %w", err)
	}

	if p.ProviderRef == nil || *p.ProviderRef != paymentIntentID {
		return errors.New("payment intent identifier mismatch")
	}

	// Retrieve order and items
	order, items, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("order not found: %w", err)
	}

	if order.Status == "PAID" {
		return nil // Already processed
	}

	cardMeta := &domain.CardNetworkMetadata{
		Brand:    cardBrand,
		Last4:    cardLast4,
		ExpMonth: cardExpMonth,
		ExpYear:  cardExpYear,
	}

	if status == "success" {
		// 1. Update Payment Status
		p.Status = "SUCCESS"
		p.FailureReason = nil
		p.CardNetworkMetadata = cardMeta
		if err := s.paymentRepo.Update(ctx, p); err != nil {
			return fmt.Errorf("failed to update payment state: %w", err)
		}

		// 2. Update Order Status
		if err := s.orderRepo.UpdateStatus(ctx, orderID, "PAID"); err != nil {
			return fmt.Errorf("failed to update order state: %w", err)
		}

		// 3. Atomically decrement stock
		for _, item := range items {
			if err := s.productRepo.DecrementStock(ctx, item.ProductID, item.Qty); err != nil {
				return fmt.Errorf("failed to adjust product inventory for %s: %w", item.ProductID, err)
			}
		}

		// 4. Clear cart items
		var cartID string
		if order.UserID != nil && *order.UserID != "" {
			if c, err := s.cartRepo.GetCartByUserID(ctx, *order.UserID); err == nil && c != nil {
				cartID = c.ID
			}
		} else if cartToken != nil && *cartToken != "" {
			if c, err := s.cartRepo.GetCartByToken(ctx, *cartToken); err == nil && c != nil {
				cartID = c.ID
			}
		}
		if cartID != "" {
			if err := s.cartRepo.Clear(ctx, cartID); err != nil {
				return fmt.Errorf("failed to empty shopping cart: %w", err)
			}
		}

	} else if status == "failed" {
		p.Status = "FAILURE"
		p.FailureReason = failureReason
		p.CardNetworkMetadata = cardMeta
		if err := s.paymentRepo.Update(ctx, p); err != nil {
			return fmt.Errorf("failed to save payment failure status: %w", err)
		}

		if err := s.orderRepo.UpdateStatus(ctx, orderID, "PAYMENT_FAILED"); err != nil {
			return fmt.Errorf("failed to save order status: %w", err)
		}

	} else if status == "timeout" {
		// Log network timeout and start background webhook simulator
		p.Status = "PENDING"
		p.FailureReason = failureReason
		p.CardNetworkMetadata = cardMeta
		if err := s.paymentRepo.Update(ctx, p); err != nil {
			return fmt.Errorf("failed to save payment timeout pending state: %w", err)
		}

		// Spawn background webhook execution
		go func(oID string, paymentRecord *domain.Payment, tokenVal *string) {
			bgCtx := context.Background()
			time.Sleep(5 * time.Second)

			// Webhook resolves status to SUCCESS
			paymentRecord.Status = "SUCCESS"
			paymentRecord.FailureReason = nil
			_ = s.paymentRepo.Update(bgCtx, paymentRecord)
			_ = s.orderRepo.UpdateStatus(bgCtx, oID, "PAID")

			// Decrement stock
			for _, item := range items {
				_ = s.productRepo.DecrementStock(bgCtx, item.ProductID, item.Qty)
			}

			// Clear cart
			var cID string
			if order.UserID != nil && *order.UserID != "" {
				if c, err := s.cartRepo.GetCartByUserID(bgCtx, *order.UserID); err == nil && c != nil {
					cID = c.ID
				}
			} else if tokenVal != nil && *tokenVal != "" {
				if c, err := s.cartRepo.GetCartByToken(bgCtx, *tokenVal); err == nil && c != nil {
					cID = c.ID
				}
			}
			if cID != "" {
				_ = s.cartRepo.Clear(bgCtx, cID)
			}
		}(orderID, p, cartToken)
	}

	return nil
}

// GetByID retrieves order details. Ensures a logged-in user can only read their own orders.
func (s *OrderService) GetByID(ctx context.Context, orderID string, currentUserID *string) (*domain.Order, []domain.OrderItem, *domain.Address, *domain.Address, error) {
	order, items, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	// Privacy check
	if order.UserID != nil && *order.UserID != "" {
		if currentUserID == nil || *currentUserID != *order.UserID {
			return nil, nil, nil, nil, errors.New("unauthorized: order access restricted")
		}
	}

	shipping, billing, err := s.orderRepo.GetOrderAddresses(ctx, orderID)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("failed to fetch order addresses: %w", err)
	}

	return order, items, shipping, billing, nil
}
