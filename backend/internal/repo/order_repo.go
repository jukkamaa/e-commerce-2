package repo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"ecommerce/internal/domain"
	"ecommerce/internal/util"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OrderRepo manages the persistence of order-related structures (like encrypted shipping and billing addresses).
type OrderRepo struct {
	pool          *pgxpool.Pool
	encryptionKey []byte
}

// NewOrderRepo constructs a new OrderRepo.
func NewOrderRepo(pool *pgxpool.Pool, encryptionKey []byte) *OrderRepo {
	return &OrderRepo{
		pool:          pool,
		encryptionKey: encryptionKey,
	}
}

// SaveOrderAddresses encrypts shipping and billing addresses and stores them as JSON strings inside JSONB columns.
func (r *OrderRepo) SaveOrderAddresses(ctx context.Context, orderID string, shipping domain.Address, billing domain.Address) error {
	shippingJSON, err := json.Marshal(shipping)
	if err != nil {
		return err
	}

	encryptedShipping, err := util.Encrypt(string(shippingJSON), r.encryptionKey)
	if err != nil {
		return err
	}
	shippingJSONValue, err := json.Marshal(encryptedShipping)
	if err != nil {
		return err
	}

	billingJSON, err := json.Marshal(billing)
	if err != nil {
		return err
	}

	encryptedBilling, err := util.Encrypt(string(billingJSON), r.encryptionKey)
	if err != nil {
		return err
	}
	billingJSONValue, err := json.Marshal(encryptedBilling)
	if err != nil {
		return err
	}

	_, err = r.pool.Exec(ctx, `
		INSERT INTO order_addresses (order_id, shipping_address, billing_address)
		VALUES ($1, $2, $3)
		ON CONFLICT (order_id) DO UPDATE
		SET shipping_address = EXCLUDED.shipping_address,
		    billing_address = EXCLUDED.billing_address
	`, orderID, shippingJSONValue, billingJSONValue)

	return err
}

// GetOrderAddresses retrieves and decrypts the shipping and billing addresses for a given order.
func (r *OrderRepo) GetOrderAddresses(ctx context.Context, orderID string) (shipping *domain.Address, billing *domain.Address, err error) {
	var rawShipping, rawBilling []byte

	err = r.pool.QueryRow(ctx, `
		SELECT shipping_address, billing_address
		FROM order_addresses
		WHERE order_id = $1
	`, orderID).Scan(&rawShipping, &rawBilling)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, err
	}

	var encryptedShipping string
	if err := json.Unmarshal(rawShipping, &encryptedShipping); err != nil {
		return nil, nil, err
	}

	var encryptedBilling string
	if err := json.Unmarshal(rawBilling, &encryptedBilling); err != nil {
		return nil, nil, err
	}

	shippingJSON, err := util.Decrypt(encryptedShipping, r.encryptionKey)
	if err != nil {
		return nil, nil, err
	}

	billingJSON, err := util.Decrypt(encryptedBilling, r.encryptionKey)
	if err != nil {
		return nil, nil, err
	}

	var shippingAddr domain.Address
	if err := json.Unmarshal([]byte(shippingJSON), &shippingAddr); err != nil {
		return nil, nil, err
	}

	var billingAddr domain.Address
	if err := json.Unmarshal([]byte(billingJSON), &billingAddr); err != nil {
		return nil, nil, err
	}

	return &shippingAddr, &billingAddr, nil
}

// Create inserts a new order and its items in a single transaction.
func (r *OrderRepo) Create(ctx context.Context, order *domain.Order, items []domain.OrderItem) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
		INSERT INTO orders (user_id, guest_email, status, currency, subtotal, shipping_total, tax_total, grand_total, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
		RETURNING id, created_at, updated_at
	`, order.UserID, order.GuestEmail, order.Status, order.Currency, order.Subtotal, order.ShippingTotal, order.TaxTotal, order.GrandTotal).Scan(&order.ID, &order.CreatedAt, &order.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to insert order: %w", err)
	}

	for i := range items {
		items[i].OrderID = order.ID
		err = tx.QueryRow(ctx, `
			INSERT INTO order_items (order_id, product_id, qty, unit_price, created_at)
			VALUES ($1, $2, $3, $4, now())
			RETURNING id, created_at
		`, items[i].OrderID, items[i].ProductID, items[i].Qty, items[i].UnitPrice).Scan(&items[i].ID, &items[i].CreatedAt)
		if err != nil {
			return fmt.Errorf("failed to insert order item at index %d: %w", i, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit order transaction: %w", err)
	}
	return nil
}

// GetByID retrieves an order record along with its matching order items.
func (r *OrderRepo) GetByID(ctx context.Context, id string) (*domain.Order, []domain.OrderItem, error) {
	var order domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, guest_email, status, currency, subtotal::text, shipping_total::text, tax_total::text, grand_total::text, created_at, updated_at
		FROM orders
		WHERE id = $1
	`, id).Scan(
		&order.ID,
		&order.UserID,
		&order.GuestEmail,
		&order.Status,
		&order.Currency,
		&order.Subtotal,
		&order.ShippingTotal,
		&order.TaxTotal,
		&order.GrandTotal,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, fmt.Errorf("failed to query order: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, order_id, product_id, qty, unit_price::text, created_at
		FROM order_items
		WHERE order_id = $1
	`, id)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query order items: %w", err)
	}
	defer rows.Close()

	var items []domain.OrderItem
	for rows.Next() {
		var item domain.OrderItem
		err := rows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.Qty, &item.UnitPrice, &item.CreatedAt)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to scan order item: %w", err)
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("error reading order items rows: %w", err)
	}

	return &order, items, nil
}

// UpdateStatus updates the order status.
func (r *OrderRepo) UpdateStatus(ctx context.Context, orderID string, status string) error {
	res, err := r.pool.Exec(ctx, `
		UPDATE orders
		SET status = $1, updated_at = now()
		WHERE id = $2
	`, status, orderID)
	if err != nil {
		return fmt.Errorf("failed to update order status: %w", err)
	}
	if res.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

