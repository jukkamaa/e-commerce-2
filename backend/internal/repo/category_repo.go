// Package repo implements the data access layer, executing raw SQL queries
// against PostgreSQL using the pgx connection pool.
package repo

import (
	"context"

	"ecommerce/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CategoryRepo manages database operations for product categories inside the `categories` table.
type CategoryRepo struct {
	pool *pgxpool.Pool // Shared PostgreSQL connection pool.
}

// NewCategoryRepo acts as a constructor function to instantiate a CategoryRepo with its pool dependency.
func NewCategoryRepo(pool *pgxpool.Pool) *CategoryRepo {
	return &CategoryRepo{pool: pool}
}

// List retrieves all categories from PostgreSQL ordered alphabetically by their name.
// It maps database rows to a slice of domain.Category structures.
func (r *CategoryRepo) List(ctx context.Context) ([]domain.Category, error) {

	// Executing the query to retrieve all categories.
	rows, err := r.pool.Query(ctx, "SELECT id, name, parent_id FROM categories ORDER BY name ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Initializing an empty slice for categories.
	categories := []domain.Category{}

	// Iterating over query result set rows.
	for rows.Next() {
		var c domain.Category

		// Reading column values into the category structure fields.
		if err := rows.Scan(&c.ID, &c.Name, &c.ParentID); err != nil {
			return nil, err
		}

		// Appending record to list.
		categories = append(categories, c)
	}

	return categories, rows.Err()
}
