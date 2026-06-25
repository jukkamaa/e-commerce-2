package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"

	"github.com/stripe/stripe-go/v72"
	"github.com/stripe/stripe-go/v72/paymentintent"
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

// CreateOrder places a new order, validates stock, creates a Stripe PaymentIntent, and saves order details to DB.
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

	// 5. Create PaymentIntent on Stripe first to avoid database locking during external API call
	stripe.Key = s.cfg.StripeSecretKey
	amountCents := int64(grandTotal * 100)

	params := &stripe.PaymentIntentParams{
		Amount:   stripe.Int64(amountCents),
		Currency: stripe.String(string(stripe.CurrencyEUR)),
	}
	params.AddMetadata("email", email)
	if userID != nil && *userID != "" {
		params.AddMetadata("user_id", *userID)
	}

	pi, err := paymentintent.New(params)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create Stripe payment intent: %w", err)
	}

	providerRef := pi.ID
	clientSecret := pi.ClientSecret

	// 6. Build order and order items to persist locally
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

	// Persist payment record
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

// ConfirmPayment retrieves transaction details from Stripe and performs order transitions.
func (s *OrderService) ConfirmPayment(
	ctx context.Context,
	orderID string,
	paymentIntentID string,
	status string, // Deprecated: we fetch status directly from Stripe
	failureReason *string, // Deprecated: we fetch failure reason directly from Stripe
	cardBrand string, // Deprecated: we extract from Stripe intent
	cardLast4 string, // Deprecated: we extract from Stripe intent
	cardExpMonth int, // Deprecated: we extract from Stripe intent
	cardExpYear int, // Deprecated: we extract from Stripe intent
	cartToken *string,
) error {
	// 1. Retrieve local payment record
	p, err := s.paymentRepo.GetByOrderID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("payment transaction record not found: %w", err)
	}

	if p.ProviderRef == nil || *p.ProviderRef != paymentIntentID {
		return errors.New("payment intent identifier mismatch")
	}

	// 2. Retrieve order and items
	order, items, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("order not found: %w", err)
	}

	// Idempotency: if order is already paid, do nothing and return nil
	if order.Status == "PAID" {
		return nil
	}

	// 3. Retrieve actual PaymentIntent from Stripe
	stripe.Key = s.cfg.StripeSecretKey
	pi, err := paymentintent.Get(paymentIntentID, nil)
	if err != nil {
		return fmt.Errorf("failed to retrieve payment intent from Stripe: %w", err)
	}

	// Extract card metadata from Stripe charges list if present
	cardMeta := &domain.CardNetworkMetadata{
		Brand:    "Unknown",
		Last4:    "0000",
		ExpMonth: 1,
		ExpYear:  2030,
	}
	if len(pi.Charges.Data) > 0 {
		charge := pi.Charges.Data[0]
		if charge.PaymentMethodDetails != nil && charge.PaymentMethodDetails.Card != nil {
			card := charge.PaymentMethodDetails.Card
			cardMeta.Brand = string(card.Brand)
			cardMeta.Last4 = card.Last4
			cardMeta.ExpMonth = int(card.ExpMonth)
			cardMeta.ExpYear = int(card.ExpYear)
		}
	}
	p.CardNetworkMetadata = cardMeta

	// 4. Act depending on actual Stripe transaction status
	if pi.Status == stripe.PaymentIntentStatusSucceeded {
		// 1. Update Payment Status to SUCCESS
		p.Status = "SUCCESS"
		p.FailureReason = nil
		if err := s.paymentRepo.Update(ctx, p); err != nil {
			return fmt.Errorf("failed to update payment state: %w", err)
		}

		// 2. Update Order Status to PAID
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

	} else {
		// Failed or requiring actions
		reason := "payment failed"
		if pi.LastPaymentError != nil {
			reason = pi.LastPaymentError.Msg
		}

		p.Status = "FAILURE"
		p.FailureReason = &reason
		if err := s.paymentRepo.Update(ctx, p); err != nil {
			return fmt.Errorf("failed to save payment failure status: %w", err)
		}

		if err := s.orderRepo.UpdateStatus(ctx, orderID, "PAYMENT_FAILED"); err != nil {
			return fmt.Errorf("failed to save order status: %w", err)
		}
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
