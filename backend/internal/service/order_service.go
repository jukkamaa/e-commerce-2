package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
	"ecommerce/internal/queue"
	"ecommerce/internal/repo"

	"github.com/stripe/stripe-go/v72"
	"github.com/stripe/stripe-go/v72/paymentintent"
)

// OrderService handles order operations.
type OrderService struct {
	orderRepo    *repo.OrderRepo
	paymentRepo  *repo.PaymentRepo
	cartRepo     *repo.CartRepo
	productRepo  *repo.ProductRepo
	shippingRepo *repo.ShippingRepo
	cfg          config.Config
	eventBus     queue.EventBus
	mailSvc      MailService
}

// NewOrderService constructs a new OrderService.
func NewOrderService(
	orderRepo *repo.OrderRepo,
	paymentRepo *repo.PaymentRepo,
	cartRepo *repo.CartRepo,
	productRepo *repo.ProductRepo,
	shippingRepo *repo.ShippingRepo,
	cfg config.Config,
	eventBus queue.EventBus,
	mailSvc MailService,
) *OrderService {
	return &OrderService{
		orderRepo:    orderRepo,
		paymentRepo:  paymentRepo,
		cartRepo:     cartRepo,
		productRepo:  productRepo,
		shippingRepo: shippingRepo,
		cfg:          cfg,
		eventBus:     eventBus,
		mailSvc:      mailSvc,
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

	// 2. Retrieve order
	order, _, err := s.orderRepo.GetByID(ctx, orderID)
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
	var paymentStatus string
	var failReason *string

	if pi.Status == stripe.PaymentIntentStatusSucceeded {
		paymentStatus = "SUCCESS"
		p.Status = "SUCCESS"
		p.FailureReason = nil
	} else {
		paymentStatus = "FAILURE"
		reason := "payment failed"
		if pi.LastPaymentError != nil {
			reason = pi.LastPaymentError.Msg
		}
		failReason = &reason
		p.Status = "FAILURE"
		p.FailureReason = failReason
	}

	if err := s.paymentRepo.Update(ctx, p); err != nil {
		return fmt.Errorf("failed to update payment state: %w", err)
	}

	// 5. Publish to queue
	var customerEmail string
	if p.CustomerEmail != nil {
		customerEmail = *p.CustomerEmail
	} else if order.GuestEmail != nil {
		customerEmail = *order.GuestEmail
	}

	event := queue.PaymentStatusEvent{
		OrderID:       orderID,
		PaymentStatus: paymentStatus,
		CustomerEmail: customerEmail,
		CartToken:     cartToken,
	}

	if err := s.eventBus.Publish(ctx, "commerce.events", "payment.status", event); err != nil {
		return fmt.Errorf("failed to publish payment status event: %w", err)
	}

	return nil
}

// ProcessPaymentStatus updates order state, inventory, and cart asynchronously.
func (s *OrderService) ProcessPaymentStatus(ctx context.Context, body []byte) error {
	var event queue.PaymentStatusEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("failed to unmarshal PaymentStatusEvent: %w", err)
	}

	// Retrieve order and items
	order, items, err := s.orderRepo.GetByID(ctx, event.OrderID)
	if err != nil {
		return fmt.Errorf("order %s not found in consumer: %w", event.OrderID, err)
	}

	if event.PaymentStatus == "SUCCESS" {
		// Update Order Status to PAID
		if err := s.orderRepo.UpdateStatus(ctx, event.OrderID, "PAID"); err != nil {
			return fmt.Errorf("failed to update order status to PAID: %w", err)
		}

		// Atomically decrement stock
		for _, item := range items {
			if err := s.productRepo.DecrementStock(ctx, item.ProductID, item.Qty); err != nil {
				return fmt.Errorf("failed to adjust product inventory for %s: %w", item.ProductID, err)
			}
		}

		// Clear cart items
		var cartID string
		if order.UserID != nil && *order.UserID != "" {
			if c, err := s.cartRepo.GetCartByUserID(ctx, *order.UserID); err == nil && c != nil {
				cartID = c.ID
			}
		} else if event.CartToken != nil && *event.CartToken != "" {
			if c, err := s.cartRepo.GetCartByToken(ctx, *event.CartToken); err == nil && c != nil {
				cartID = c.ID
			}
		}
		if cartID != "" {
			if err := s.cartRepo.Clear(ctx, cartID); err != nil {
				return fmt.Errorf("failed to empty shopping cart: %w", err)
			}
		}

		// Publish email notification event
		emailEvent := queue.EmailNotificationEvent{
			EmailType:     "ORDER_CONFIRMATION",
			ToEmail:       event.CustomerEmail,
			OrderID:       event.OrderID,
			PaymentStatus: "SUCCESS",
		}
		if err := s.eventBus.Publish(ctx, "commerce.events", "email.notifications", emailEvent); err != nil {
			return fmt.Errorf("failed to publish order confirmation email event: %w", err)
		}

	} else {
		// Update Order Status to PAYMENT_FAILED
		if err := s.orderRepo.UpdateStatus(ctx, event.OrderID, "PAYMENT_FAILED"); err != nil {
			return fmt.Errorf("failed to update order status to PAYMENT_FAILED: %w", err)
		}

		// Publish email notification event
		emailEvent := queue.EmailNotificationEvent{
			EmailType:     "PAYMENT_FAILED",
			ToEmail:       event.CustomerEmail,
			OrderID:       event.OrderID,
			PaymentStatus: "FAILURE",
		}
		if err := s.eventBus.Publish(ctx, "commerce.events", "email.notifications", emailEvent); err != nil {
			return fmt.Errorf("failed to publish payment failure email event: %w", err)
		}
	}

	return nil
}

// ProcessEmailNotification consumes email notification events and sends corresponding emails.
func (s *OrderService) ProcessEmailNotification(ctx context.Context, body []byte) error {
	var event queue.EmailNotificationEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("failed to unmarshal EmailNotificationEvent: %w", err)
	}

	switch event.EmailType {
	case "ORDER_CONFIRMATION":
		if err := s.mailSvc.SendOrderConfirmationEmail(event.ToEmail, event.OrderID); err != nil {
			return fmt.Errorf("failed to send order confirmation email: %w", err)
		}
	case "PAYMENT_FAILED":
		if err := s.mailSvc.SendPaymentFailedEmail(event.ToEmail, event.OrderID); err != nil {
			return fmt.Errorf("failed to send payment failed email: %w", err)
		}
	default:
		return fmt.Errorf("unknown email type: %s", event.EmailType)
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
