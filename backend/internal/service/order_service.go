package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/domain"
	"ecommerce/internal/observability"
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

	// 5. Build order and order items to persist locally (and reserve stock)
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

	// Persist order & items in a tx (this atomically reserves the product stock)
	err = s.orderRepo.Create(ctx, order, orderItems)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save order: %w", err)
	}

	// Persist encrypted shipping and billing addresses
	err = s.orderRepo.SaveOrderAddresses(ctx, order.ID, shippingAddr, billingAddr)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save order addresses: %w", err)
	}

	// 6. Create PaymentIntent on Stripe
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
		// Roll back the stock reservation by deleting the order
		deleteErr := s.orderRepo.DeleteOrderWithStockRollback(ctx, order.ID, orderItems)
		if deleteErr != nil {
			return nil, "", fmt.Errorf("failed to create Stripe payment intent: %v (additionally failed to delete/rollback order: %v)", err, deleteErr)
		}
		return nil, "", fmt.Errorf("failed to create Stripe payment intent: %w", err)
	}

	providerRef := pi.ID
	clientSecret := pi.ClientSecret

	// 7. Persist payment record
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
		// Increment custom Prometheus counter for successful Stripe payment processing.
		observability.PaymentProcessedTotal.WithLabelValues("success", "stripe").Inc()
	} else {
		paymentStatus = "FAILURE"
		reason := "payment failed"
		if pi.LastPaymentError != nil {
			reason = pi.LastPaymentError.Msg
		}
		failReason = &reason
		p.Status = "FAILURE"
		p.FailureReason = failReason
		// Increment custom Prometheus counter for failed Stripe payment processing.
		observability.PaymentProcessedTotal.WithLabelValues("failed", "stripe").Inc()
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
// It also records the total processing time using the custom order processing latency histogram.
func (s *OrderService) ProcessPaymentStatus(ctx context.Context, body []byte) error {
	startTime := time.Now()
	defer func() {
		observability.OrderProcessingLatency.Observe(time.Since(startTime).Seconds())
	}()

	var event queue.PaymentStatusEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("failed to unmarshal PaymentStatusEvent: %w", err)
	}

	// Retrieve order and items
	order, _, err := s.orderRepo.GetByID(ctx, event.OrderID)
	if err != nil {
		return fmt.Errorf("order %s not found in consumer: %w", event.OrderID, err)
	}

	if event.PaymentStatus == "SUCCESS" {
		// Update Order Status to PAID
		if err := s.orderRepo.UpdateStatus(ctx, event.OrderID, "PAID"); err != nil {
			return fmt.Errorf("failed to update order status to PAID: %w", err)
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

// GetByID retrieves e-commerce order details. Ensures a logged-in user can only read their own orders.
// For guest checkout orders (where UserID is nil), it permits access via the secure order ID UUID.
// If the order status is PENDING_PAYMENT or PAYMENT_FAILED, it dynamically retrieves the
// associated Stripe PaymentIntent from Stripe and returns its ClientSecret. This allows clients
// to retry card payments directly in the portal without recreating the order.
func (s *OrderService) GetByID(ctx context.Context, orderID string, currentUserID *string) (*domain.Order, []domain.OrderItem, *domain.Address, *domain.Address, string, error) {
	// Query repository for e-commerce order metadata and items
	order, items, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, nil, nil, nil, "", err
	}

	// Privacy check: If order has a registered user ID assigned, verify that it matches currentUserID.
	if order.UserID != nil && *order.UserID != "" {
		if currentUserID == nil || *currentUserID != *order.UserID {
			return nil, nil, nil, nil, "", errors.New("unauthorized: order access restricted")
		}
	}

	// Fetch encrypted shipping and billing addresses from order record
	shipping, billing, err := s.orderRepo.GetOrderAddresses(ctx, orderID)
	if err != nil {
		return nil, nil, nil, nil, "", fmt.Errorf("failed to fetch order addresses: %w", err)
	}

	// Retrieve client secret from Stripe PaymentIntent if order is not paid to allow payment retries
	var clientSecret string
	if order.Status == "PENDING_PAYMENT" || order.Status == "PAYMENT_FAILED" {
		// Get local payment record associated with e-commerce order
		p, err := s.paymentRepo.GetByOrderID(ctx, orderID)
		if err == nil && p.ProviderRef != nil {
			stripe.Key = s.cfg.StripeSecretKey
			// Retrieve the raw PaymentIntent object directly from Stripe API
			pi, err := paymentintent.Get(*p.ProviderRef, nil)
			if err == nil {
				clientSecret = pi.ClientSecret // Extract ClientSecret for client payment verification
			}
		}
	}

	return order, items, shipping, billing, clientSecret, nil
}

// ListOrders retrieves the e-commerce order history for a specific registered user.
// It directly delegates query operations to the repository.
func (s *OrderService) ListOrders(ctx context.Context, userID string) ([]domain.Order, error) {
	return s.orderRepo.GetOrdersByUserID(ctx, userID)
}

// CancelOrder performs a self-service cancellation on an order.
// Users can only cancel orders in PENDING_PAYMENT, PAID, or PROCESSING status.
// If the order has already been PAID or is in PROCESSING status, canceling the order
// triggers an automatic inventory rollback to return the items back to the catalog stock.
func (s *OrderService) CancelOrder(ctx context.Context, orderID string, currentUserID *string) error {
	// Retrieve e-commerce order details and items
	order, items, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	// Ownership check: Ensure that a user can only cancel their own order (for guest orders,
	// checking against correct secure UUID is sufficient).
	if order.UserID != nil && *order.UserID != "" {
		if currentUserID == nil || *currentUserID != *order.UserID {
			return errors.New("unauthorized: order access restricted")
		}
	}

	// Cancellation Eligibility: Users can only cancel if state is PENDING_PAYMENT, PAID, or PROCESSING
	if order.Status != "PENDING_PAYMENT" && order.Status != "PAID" && order.Status != "PROCESSING" {
		return fmt.Errorf("cancellation blocked: order is in status %s and cannot be cancelled", order.Status)
	}

	// Stock Rollback Rule: If order status is PENDING_PAYMENT, PAID, or PROCESSING, e-commerce stock was already reserved.
	// We must release reserved quantities back to catalog stock:
	// UPDATE products SET stock_qty = stock_qty + $1 WHERE id = $2;
	rollbackStock := (order.Status == "PENDING_PAYMENT" || order.Status == "PAID" || order.Status == "PROCESSING")

	// Update order status to CANCELLED and optionally execute stock rollback inside transaction
	err = s.orderRepo.UpdateStatusWithStockRollback(ctx, orderID, "CANCELLED", rollbackStock, items)
	if err != nil {
		return fmt.Errorf("failed to cancel order: %w", err)
	}

	return nil
}

// UpdateOrderStatus transitions an order to a new status.
// Admins (role "admin") can transition an order to any valid status.
// Non-admin users are restricted to:
// 1. Self-service cancellation (transition to CANCELLED if order is PENDING_PAYMENT, PAID, or PROCESSING).
// 2. Retry payment (transition to PENDING_PAYMENT if order is PAYMENT_FAILED).
// It also coordinates atomic database transaction rollback if the status transitions
// from a stock-allocated state (PAID/PROCESSING) to a canceled/refunded state (CANCELLED/REFUNDED).
func (s *OrderService) UpdateOrderStatus(ctx context.Context, orderID string, newStatus string, currentUserID *string, role *string) error {
	// Retrieve e-commerce order details and items
	order, items, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	// Check if the current context possesses administrative rights
	isAdmin := (role != nil && *role == "admin")

	// Ownership validation: Non-admin users can only update orders they created/own
	if !isAdmin {
		if order.UserID != nil && *order.UserID != "" {
			if currentUserID == nil || *currentUserID != *order.UserID {
				return errors.New("unauthorized: order access restricted")
			}
		}
	}

	// Transition checks for non-admin accounts
	if !isAdmin {
		// Non-admin can only transition to CANCELLED (self-service cancel) or PENDING_PAYMENT (retry payment)
		if newStatus == "CANCELLED" {
			if order.Status != "PENDING_PAYMENT" && order.Status != "PAID" && order.Status != "PROCESSING" {
				return fmt.Errorf("cancellation blocked: order is in status %s and cannot be cancelled", order.Status)
			}
		} else if newStatus == "PENDING_PAYMENT" {
			// Retry payment transition: only permitted from PAYMENT_FAILED
			if order.Status != "PAYMENT_FAILED" {
				return fmt.Errorf("invalid transition to PENDING_PAYMENT: order is in status %s", order.Status)
			}
		} else {
			return errors.New("unauthorized: status update restricted to administrative accounts")
		}
	}

	// Stock Rollback Logic: If e-commerce order is transitioning from a stock-allocated state (PENDING_PAYMENT, PAYMENT_FAILED, PAID or PROCESSING)
	// to a cancelled state (CANCELLED or REFUNDED), we trigger an atomic product stock rollback.
	rollbackStock := (order.Status == "PENDING_PAYMENT" || order.Status == "PAYMENT_FAILED" || order.Status == "PAID" || order.Status == "PROCESSING") && (newStatus == "CANCELLED" || newStatus == "REFUNDED")

	// Update status and perform rollback in transaction
	err = s.orderRepo.UpdateStatusWithStockRollback(ctx, orderID, newStatus, rollbackStock, items)
	if err != nil {
		return fmt.Errorf("failed to update order status: %w", err)
	}

	return nil
}

// CleanExpiredOrders finds all orders in PENDING_PAYMENT or PAYMENT_FAILED status
// that are older than the specified duration, cancels them, and rolls back the stock.
func (s *OrderService) CleanExpiredOrders(ctx context.Context, maxAge time.Duration) error {
	threshold := time.Now().Add(-maxAge)
	expiredIDs, err := s.orderRepo.GetExpiredOrders(ctx, threshold)
	if err != nil {
		return fmt.Errorf("failed to retrieve expired orders: %w", err)
	}

	for _, orderID := range expiredIDs {
		// Fetch order details & items
		_, items, err := s.orderRepo.GetByID(ctx, orderID)
		if err != nil {
			log.Printf("Background Worker: Failed to retrieve expired order %s: %v", orderID, err)
			continue
		}

		// Rollback stock and transition status to CANCELLED
		err = s.orderRepo.UpdateStatusWithStockRollback(ctx, orderID, "CANCELLED", true, items)
		if err != nil {
			log.Printf("Background Worker: Failed to cancel expired order %s: %v", orderID, err)
			continue
		}

		log.Printf("Background Worker: Successfully cancelled expired order %s and rolled back stock", orderID)
	}

	return nil
}
