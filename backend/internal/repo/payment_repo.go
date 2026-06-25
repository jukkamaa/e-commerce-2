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

// PaymentRepo manages persistent payment transactions in Postgres.
type PaymentRepo struct {
	pool          *pgxpool.Pool
	encryptionKey []byte
}

// NewPaymentRepo constructs a new PaymentRepo.
func NewPaymentRepo(pool *pgxpool.Pool, encryptionKey []byte) *PaymentRepo {
	return &PaymentRepo{
		pool:          pool,
		encryptionKey: encryptionKey,
	}
}

// Create inserts a payment, automatically encrypting the provider ref, customer email, and card metadata.
func (r *PaymentRepo) Create(ctx context.Context, p *domain.Payment) (string, error) {
	var encProviderRef *string
	if p.ProviderRef != nil && *p.ProviderRef != "" {
		enc, err := util.Encrypt(*p.ProviderRef, r.encryptionKey)
		if err != nil {
			return "", err
		}
		encProviderRef = &enc
	}

	var encCustomerEmail *string
	if p.CustomerEmail != nil && *p.CustomerEmail != "" {
		enc, err := util.Encrypt(*p.CustomerEmail, r.encryptionKey)
		if err != nil {
			return "", err
		}
		encCustomerEmail = &enc
	}

	var encCardMetadata *string
	if p.CardNetworkMetadata != nil {
		bytes, err := json.Marshal(p.CardNetworkMetadata)
		if err != nil {
			return "", err
		}
		enc, err := util.Encrypt(string(bytes), r.encryptionKey)
		if err != nil {
			return "", err
		}
		encCardMetadata = &enc
	}

	var id string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO payments (order_id, provider, provider_ref, status, failure_reason, customer_email, card_network_metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, p.OrderID, p.Provider, encProviderRef, p.Status, p.FailureReason, encCustomerEmail, encCardMetadata).Scan(&id)

	if err != nil {
		return "", err
	}

	return id, nil
}

// GetByOrderID retrieves a payment matching the order ID, decrypting sensitive fields.
func (r *PaymentRepo) GetByOrderID(ctx context.Context, orderID string) (*domain.Payment, error) {
	var p domain.Payment
	var encProviderRef, encCustomerEmail, encCardMetadata *string

	err := r.pool.QueryRow(ctx, `
		SELECT id, order_id, provider, provider_ref, status, failure_reason, customer_email, card_network_metadata, created_at, updated_at
		FROM payments
		WHERE order_id = $1
	`, orderID).Scan(
		&p.ID,
		&p.OrderID,
		&p.Provider,
		&encProviderRef,
		&p.Status,
		&p.FailureReason,
		&encCustomerEmail,
		&encCardMetadata,
		&p.CreatedAt,
		&p.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	if encProviderRef != nil && *encProviderRef != "" {
		dec, err := util.Decrypt(*encProviderRef, r.encryptionKey)
		if err != nil {
			return nil, err
		}
		p.ProviderRef = &dec
	}

	if encCustomerEmail != nil && *encCustomerEmail != "" {
		dec, err := util.Decrypt(*encCustomerEmail, r.encryptionKey)
		if err != nil {
			return nil, err
		}
		p.CustomerEmail = &dec
	}

	if encCardMetadata != nil && *encCardMetadata != "" {
		dec, err := util.Decrypt(*encCardMetadata, r.encryptionKey)
		if err != nil {
			return nil, err
		}
		var cardMeta domain.CardNetworkMetadata
		if err := json.Unmarshal([]byte(dec), &cardMeta); err != nil {
			return nil, err
		}
		p.CardNetworkMetadata = &cardMeta
	}

	return &p, nil
}

// UpdateStatus updates the transaction status.
func (r *PaymentRepo) UpdateStatus(ctx context.Context, paymentID string, status string, failureReason *string) error {
	res, err := r.pool.Exec(ctx, `
		UPDATE payments
		SET status = $1, failure_reason = $2, updated_at = now()
		WHERE id = $3
	`, status, failureReason, paymentID)
	if err != nil {
		return err
	}

	if res.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Update updates a payment's status, failure reason, and encrypted card metadata.
func (r *PaymentRepo) Update(ctx context.Context, p *domain.Payment) error {
	var encCardMetadata *string
	if p.CardNetworkMetadata != nil {
		bytes, err := json.Marshal(p.CardNetworkMetadata)
		if err != nil {
			return err
		}
		enc, err := util.Encrypt(string(bytes), r.encryptionKey)
		if err != nil {
			return err
		}
		encCardMetadata = &enc
	}

	_, err := r.pool.Exec(ctx, `
		UPDATE payments
		SET status = $1, failure_reason = $2, card_network_metadata = $3, updated_at = now()
		WHERE id = $4
	`, p.Status, p.FailureReason, encCardMetadata, p.ID)
	if err != nil {
		return fmt.Errorf("failed to update payment: %w", err)
	}
	return nil
}

