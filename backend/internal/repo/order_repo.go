package repo

import (
	"context"
	"encoding/json"
	"errors"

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
