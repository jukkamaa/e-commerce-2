package repo

import (
	"context"
	"fmt"

	"ecommerce/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ShippingRepo manages database queries for shipping rates.
type ShippingRepo struct {
	pool *pgxpool.Pool
}

// NewShippingRepo constructs a new ShippingRepo.
func NewShippingRepo(pool *pgxpool.Pool) *ShippingRepo {
	return &ShippingRepo{pool: pool}
}

// ListActive retrieves all active shipping methods ordered by price ascending.
func (r *ShippingRepo) ListActive(ctx context.Context) ([]*domain.ShippingMethod, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, price::text, estimated_days, active
		FROM shipping_methods
		WHERE active = true
		ORDER BY price ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query shipping methods: %w", err)
	}
	defer rows.Close()

	var methods []*domain.ShippingMethod
	for rows.Next() {
		var sm domain.ShippingMethod
		err := rows.Scan(&sm.ID, &sm.Name, &sm.Price, &sm.EstimatedDays, &sm.Active)
		if err != nil {
			return nil, fmt.Errorf("failed to scan shipping method: %w", err)
		}
		methods = append(methods, &sm)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error on shipping methods query: %w", err)
	}

	return methods, nil
}

// GetByID retrieves a single shipping method by its UUID.
func (r *ShippingRepo) GetByID(ctx context.Context, id string) (*domain.ShippingMethod, error) {
	var sm domain.ShippingMethod
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, price::text, estimated_days, active
		FROM shipping_methods
		WHERE id = $1
	`, id).Scan(&sm.ID, &sm.Name, &sm.Price, &sm.EstimatedDays, &sm.Active)
	if err != nil {
		return nil, fmt.Errorf("failed to query shipping method by id: %w", err)
	}
	return &sm, nil
}

