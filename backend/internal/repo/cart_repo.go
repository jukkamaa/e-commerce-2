package repo

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"ecommerce/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CartRepo handles PostgreSQL database operations for carts and cart items.
type CartRepo struct {
	pool *pgxpool.Pool
}

// NewCartRepo constructs and returns a new CartRepo instance.
func NewCartRepo(pool *pgxpool.Pool) *CartRepo {
	return &CartRepo{pool: pool}
}

// GetCartByUserID retrieves a user's persistent cart along with all its items.
func (r *CartRepo) GetCartByUserID(ctx context.Context, userID string) (*domain.Cart, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, user_id, cart_token, created_at, updated_at
		FROM carts
		WHERE user_id = $1
	`, userID)

	var cart domain.Cart
	err := row.Scan(&cart.ID, &cart.UserID, &cart.CartToken, &cart.CreatedAt, &cart.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan cart by user_id failed: %w", err)
	}

	items, err := r.getCartItems(ctx, cart.ID)
	if err != nil {
		return nil, err
	}
	cart.Items = items

	return &cart, nil
}

// GetCartByToken retrieves a guest's temporary cart along with all its items.
func (r *CartRepo) GetCartByToken(ctx context.Context, token string) (*domain.Cart, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, user_id, cart_token, created_at, updated_at
		FROM carts
		WHERE cart_token = $1
	`, token)

	var cart domain.Cart
	err := row.Scan(&cart.ID, &cart.UserID, &cart.CartToken, &cart.CreatedAt, &cart.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan cart by token failed: %w", err)
	}

	items, err := r.getCartItems(ctx, cart.ID)
	if err != nil {
		return nil, err
	}
	cart.Items = items

	return &cart, nil
}

// CreateCart creates a new cart row in the database.
func (r *CartRepo) CreateCart(ctx context.Context, cart *domain.Cart) error {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO carts (user_id, cart_token)
		VALUES ($1, $2)
		RETURNING id, created_at, updated_at
	`, cart.UserID, cart.CartToken)

	err := row.Scan(&cart.ID, &cart.CreatedAt, &cart.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert cart failed: %w", err)
	}
	return nil
}

// GetCartItem retrieves a specific cart item by its ID.
func (r *CartRepo) GetCartItem(ctx context.Context, itemID string) (*domain.CartItem, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, cart_id, product_id, qty, unit_price::text
		FROM cart_items
		WHERE id = $1
	`, itemID)

	var item domain.CartItem
	err := row.Scan(&item.ID, &item.CartID, &item.ProductID, &item.Qty, &item.UnitPrice)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan cart item failed: %w", err)
	}
	return &item, nil
}

// GetCartItemByProduct retrieves a cart item matching a specific cart ID and product ID.
func (r *CartRepo) GetCartItemByProduct(ctx context.Context, cartID, productID string) (*domain.CartItem, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, cart_id, product_id, qty, unit_price::text
		FROM cart_items
		WHERE cart_id = $1 AND product_id = $2
	`, cartID, productID)

	var item domain.CartItem
	err := row.Scan(&item.ID, &item.CartID, &item.ProductID, &item.Qty, &item.UnitPrice)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan cart item by product failed: %w", err)
	}
	return &item, nil
}

// AddCartItem inserts a new product item into a cart.
func (r *CartRepo) AddCartItem(ctx context.Context, cartID, productID string, qty int, unitPrice string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO cart_items (cart_id, product_id, qty, unit_price)
		VALUES ($1, $2, $3, $4)
	`, cartID, productID, qty, unitPrice)
	if err != nil {
		return fmt.Errorf("insert cart item failed: %w", err)
	}
	return nil
}

// UpdateCartItemQty updates the quantity of an existing cart item.
func (r *CartRepo) UpdateCartItemQty(ctx context.Context, itemID string, qty int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE cart_items
		SET qty = $1
		WHERE id = $2
	`, qty, itemID)
	if err != nil {
		return fmt.Errorf("update cart item qty failed: %w", err)
	}
	return nil
}

// DeleteCartItem removes a cart item from the cart.
func (r *CartRepo) DeleteCartItem(ctx context.Context, itemID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM cart_items
		WHERE id = $1
	`, itemID)
	if err != nil {
		return fmt.Errorf("delete cart item failed: %w", err)
	}
	return nil
}

// MergeCarts merges the items of a guest cart (via cartToken) with a persistent user cart (via userID).
// It runs in a transaction to ensure complete atomicity.
func (r *CartRepo) MergeCarts(ctx context.Context, cartToken string, userID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin merge transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Locate guest cart
	var guestCartID string
	err = tx.QueryRow(ctx, "SELECT id FROM carts WHERE cart_token = $1", cartToken).Scan(&guestCartID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// No guest cart found, nothing to merge.
			return nil
		}
		return fmt.Errorf("failed to locate guest cart during merge: %w", err)
	}

	// 2. Locate user cart
	var userCartID string
	err = tx.QueryRow(ctx, "SELECT id FROM carts WHERE user_id = $1", userID).Scan(&userCartID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// 3. User has no cart yet. Associate the guest cart with user_id and make it permanent.
			_, err = tx.Exec(ctx, "UPDATE carts SET user_id = $1, cart_token = NULL WHERE id = $2", userID, guestCartID)
			if err != nil {
				return fmt.Errorf("failed to re-associate guest cart to user: %w", err)
			}
			return tx.Commit(ctx)
		}
		return fmt.Errorf("failed to check user cart during merge: %w", err)
	}

	// 4. User cart already exists. We must merge items one by one.
	rows, err := tx.Query(ctx, "SELECT product_id, qty, unit_price FROM cart_items WHERE cart_id = $1", guestCartID)
	if err != nil {
		return fmt.Errorf("failed to query guest cart items: %w", err)
	}
	defer rows.Close()

	type itemToMerge struct {
		productID string
		qty       int
		unitPrice string
	}
	var items []itemToMerge
	for rows.Next() {
		var it itemToMerge
		if err := rows.Scan(&it.productID, &it.qty, &it.unitPrice); err != nil {
			return fmt.Errorf("failed to scan guest cart item: %w", err)
		}
		items = append(items, it)
	}
	rows.Close()

	for _, it := range items {
		// Get stock quantity of the product to cap our quantity
		var stockQty int
		err = tx.QueryRow(ctx, "SELECT stock_qty FROM products WHERE id = $1", it.productID).Scan(&stockQty)
		if err != nil {
			// Skip or handle if product no longer exists
			continue
		}

		var userItemID string
		var userQty int
		err = tx.QueryRow(ctx, "SELECT id, qty FROM cart_items WHERE cart_id = $1 AND product_id = $2", userCartID, it.productID).Scan(&userItemID, &userQty)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// Insert new item, cap at stock
				finalQty := it.qty
				if finalQty > stockQty {
					finalQty = stockQty
				}
				if finalQty > 0 {
					_, err = tx.Exec(ctx, `
						INSERT INTO cart_items (cart_id, product_id, qty, unit_price)
						VALUES ($1, $2, $3, $4)
					`, userCartID, it.productID, finalQty, it.unitPrice)
					if err != nil {
						return fmt.Errorf("failed to insert merged cart item: %w", err)
					}
				}
			} else {
				return fmt.Errorf("failed to lookup user cart item: %w", err)
			}
		} else {
			// Update existing item, cap at stock
			finalQty := userQty + it.qty
			if finalQty > stockQty {
				finalQty = stockQty
			}
			_, err = tx.Exec(ctx, "UPDATE cart_items SET qty = $1 WHERE id = $2", finalQty, userItemID)
			if err != nil {
				return fmt.Errorf("failed to update merged cart item: %w", err)
			}
		}
	}

	// 5. Delete guest cart (will cascade delete remaining guest items)
	_, err = tx.Exec(ctx, "DELETE FROM carts WHERE id = $1", guestCartID)
	if err != nil {
		return fmt.Errorf("failed to delete guest cart after merge: %w", err)
	}

	return tx.Commit(ctx)
}

// GetRecommendedProducts retrieves recommended products based on category IDs or top products in the catalog.
func (r *CartRepo) GetRecommendedProducts(ctx context.Context, categoryIDs []string, excludeProductIDs []string) ([]domain.Product, error) {
	var rows pgx.Rows
	var err error

	// Common product query base
	baseQuery := `
		SELECT 
			p.id, p.name, p.description, p.price::text, p.stock_qty, p.category_id, p.brand, p.attributes, 
			p.weight_metric, p.width_metric, p.height_metric, p.depth_metric,
			p.weight_imperial, p.width_imperial, p.height_imperial, p.depth_imperial,
			COALESCE((SELECT AVG(rating) FROM reviews WHERE product_id = p.id AND is_hidden = false), 0.0) AS avg_rating,
			COALESCE(
				(
					SELECT json_agg(json_build_object('id', pi.id, 'url', pi.url, 'is_main', (pi.sort_order = 0))) 
					FROM product_images pi 
					WHERE pi.product_id = p.id
				), 
				'[]'::json
			) AS images,
			p.created_at, p.updated_at
		FROM products p
	`

	if len(categoryIDs) > 0 {
		// Category-based recommendation
		query := baseQuery + `
			WHERE p.category_id = ANY($1) AND NOT (p.id = ANY($2))
			ORDER BY avg_rating DESC, p.created_at DESC
			LIMIT 5
		`
		rows, err = r.pool.Query(ctx, query, categoryIDs, excludeProductIDs)
	} else {
		// Fallback top products
		query := baseQuery + `
			ORDER BY avg_rating DESC, p.created_at DESC
			LIMIT 5
		`
		rows, err = r.pool.Query(ctx, query)
	}

	if err != nil {
		return nil, fmt.Errorf("query recommended products failed: %w", err)
	}
	defer rows.Close()

	var products []domain.Product
	for rows.Next() {
		var p domain.Product
		err := rows.Scan(
			&p.ID, &p.Name, &p.Description, &p.Price, &p.StockQty,
			&p.CategoryID, &p.Brand, &p.Attributes,
			&p.WeightMetric, &p.WidthMetric, &p.HeightMetric, &p.DepthMetric,
			&p.WeightImperial, &p.WidthImperial, &p.HeightImperial, &p.DepthImperial,
			&p.AvgRating, &p.Images, &p.CreatedAt, &p.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan recommended product failed: %w", err)
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

// getCartItems is a helper to retrieve all items belonging to a cart ID.
func (r *CartRepo) getCartItems(ctx context.Context, cartID string) ([]domain.CartItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT 
			ci.id, 
			ci.cart_id, 
			ci.product_id, 
			ci.qty, 
			ci.unit_price::text, 
			p.name AS product_name, 
			p.price::text AS product_price,
			(
				SELECT url 
				FROM product_images 
				WHERE product_id = ci.product_id 
				ORDER BY sort_order ASC 
				LIMIT 1
			) AS thumbnail_url
		FROM cart_items ci
		JOIN products p ON ci.product_id = p.id
		WHERE ci.cart_id = $1
		ORDER BY ci.created_at ASC
	`, cartID)

	if err != nil {
		return nil, fmt.Errorf("query cart items failed: %w", err)
	}
	defer rows.Close()

	var items []domain.CartItem
	for rows.Next() {
		var item domain.CartItem
		err := rows.Scan(
			&item.ID, &item.CartID, &item.ProductID, &item.Qty, &item.UnitPrice,
			&item.ProductName, &item.ProductPrice, &item.ProductImageURL,
		)
		if err != nil {
			return nil, fmt.Errorf("scan cart item failed: %w", err)
		}

		// Calculate Subtotal: qty * unitPrice
		unitPriceFloat, _ := strconv.ParseFloat(item.UnitPrice, 64)
		item.Subtotal = fmt.Sprintf("%.2f", float64(item.Qty)*unitPriceFloat)

		items = append(items, item)
	}

	return items, rows.Err()
}

// Clear deletes all items from a cart by its ID.
func (r *CartRepo) Clear(ctx context.Context, cartID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM cart_items
		WHERE cart_id = $1
	`, cartID)
	if err != nil {
		return fmt.Errorf("failed to clear cart items: %w", err)
	}
	return nil
}

