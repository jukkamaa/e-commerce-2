package repo

import (
	"context"
	"errors"

	"ecommerce/internal/domain"
	"ecommerce/internal/util"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AddressRepo manages data access for the user address book.
type AddressRepo struct {
	pool          *pgxpool.Pool
	encryptionKey []byte
}

// NewAddressRepo constructs a new AddressRepo with encryption support.
func NewAddressRepo(pool *pgxpool.Pool, encryptionKey []byte) *AddressRepo {
	return &AddressRepo{
		pool:          pool,
		encryptionKey: encryptionKey,
	}
}

// Create stores a new address in the database, encrypting all sensitive PII columns.
func (r *AddressRepo) Create(ctx context.Context, addr *domain.Address) (string, error) {
	enc, err := r.encryptAddress(addr)
	if err != nil {
		return "", err
	}

	var id string
	err = r.pool.QueryRow(ctx, `
		INSERT INTO addresses (user_id, full_name, line1, line2, city, region, postal_code, country, phone)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, enc.UserID, enc.FullName, enc.Line1, enc.Line2, enc.City, enc.Region, enc.PostalCode, enc.Country, enc.Phone).Scan(&id)

	if err != nil {
		return "", err
	}
	return id, nil
}

// GetByID retrieves a single address, decrypting sensitive fields.
func (r *AddressRepo) GetByID(ctx context.Context, id string) (*domain.Address, error) {
	var addr domain.Address

	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, full_name, line1, line2, city, region, postal_code, country, phone, created_at
		FROM addresses
		WHERE id = $1
	`, id).Scan(
		&addr.ID,
		&addr.UserID,
		&addr.FullName,
		&addr.Line1,
		&addr.Line2,
		&addr.City,
		&addr.Region,
		&addr.PostalCode,
		&addr.Country,
		&addr.Phone,
		&addr.CreatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	if err := r.decryptAddress(&addr); err != nil {
		return nil, err
	}

	return &addr, nil
}

// ListByUserID retrieves all addresses for a specific user, decrypting each address.
func (r *AddressRepo) ListByUserID(ctx context.Context, userID string) ([]*domain.Address, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, full_name, line1, line2, city, region, postal_code, country, phone, created_at
		FROM addresses
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.Address
	for rows.Next() {
		var addr domain.Address
		err := rows.Scan(
			&addr.ID,
			&addr.UserID,
			&addr.FullName,
			&addr.Line1,
			&addr.Line2,
			&addr.City,
			&addr.Region,
			&addr.PostalCode,
			&addr.Country,
			&addr.Phone,
			&addr.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		if err := r.decryptAddress(&addr); err != nil {
			return nil, err
		}
		result = append(result, &addr)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// Update updates an existing address in the database, encrypting all PII columns.
func (r *AddressRepo) Update(ctx context.Context, addr *domain.Address) error {
	enc, err := r.encryptAddress(addr)
	if err != nil {
		return err
	}

	res, err := r.pool.Exec(ctx, `
		UPDATE addresses
		SET full_name = $1, line1 = $2, line2 = $3, city = $4, region = $5, postal_code = $6, country = $7, phone = $8
		WHERE id = $9 AND user_id = $10
	`, enc.FullName, enc.Line1, enc.Line2, enc.City, enc.Region, enc.PostalCode, enc.Country, enc.Phone, enc.ID, enc.UserID)

	if err != nil {
		return err
	}

	if res.RowsAffected() == 0 {
		return domain.ErrNotFound
	}

	return nil
}

// Delete deletes an address from the database.
func (r *AddressRepo) Delete(ctx context.Context, id string) error {
	res, err := r.pool.Exec(ctx, `
		DELETE FROM addresses
		WHERE id = $1
	`, id)
	if err != nil {
		return err
	}

	if res.RowsAffected() == 0 {
		return domain.ErrNotFound
	}

	return nil
}

func (r *AddressRepo) encryptAddress(addr *domain.Address) (domain.Address, error) {
	enc := *addr

	var err error
	enc.FullName, err = util.Encrypt(addr.FullName, r.encryptionKey)
	if err != nil {
		return enc, err
	}
	enc.Line1, err = util.Encrypt(addr.Line1, r.encryptionKey)
	if err != nil {
		return enc, err
	}
	if addr.Line2 != nil && *addr.Line2 != "" {
		encLine2, err := util.Encrypt(*addr.Line2, r.encryptionKey)
		if err != nil {
			return enc, err
		}
		enc.Line2 = &encLine2
	}
	enc.City, err = util.Encrypt(addr.City, r.encryptionKey)
	if err != nil {
		return enc, err
	}
	if addr.Region != nil && *addr.Region != "" {
		encRegion, err := util.Encrypt(*addr.Region, r.encryptionKey)
		if err != nil {
			return enc, err
		}
		enc.Region = &encRegion
	}
	enc.PostalCode, err = util.Encrypt(addr.PostalCode, r.encryptionKey)
	if err != nil {
		return enc, err
	}
	enc.Country, err = util.Encrypt(addr.Country, r.encryptionKey)
	if err != nil {
		return enc, err
	}
	if addr.Phone != nil && *addr.Phone != "" {
		encPhone, err := util.Encrypt(*addr.Phone, r.encryptionKey)
		if err != nil {
			return enc, err
		}
		enc.Phone = &encPhone
	}

	return enc, nil
}

func (r *AddressRepo) decryptAddress(addr *domain.Address) error {
	var err error
	addr.FullName, err = util.Decrypt(addr.FullName, r.encryptionKey)
	if err != nil {
		return err
	}
	addr.Line1, err = util.Decrypt(addr.Line1, r.encryptionKey)
	if err != nil {
		return err
	}
	if addr.Line2 != nil && *addr.Line2 != "" {
		decLine2, err := util.Decrypt(*addr.Line2, r.encryptionKey)
		if err != nil {
			return err
		}
		addr.Line2 = &decLine2
	}
	addr.City, err = util.Decrypt(addr.City, r.encryptionKey)
	if err != nil {
		return err
	}
	if addr.Region != nil && *addr.Region != "" {
		decRegion, err := util.Decrypt(*addr.Region, r.encryptionKey)
		if err != nil {
			return err
		}
		addr.Region = &decRegion
	}
	addr.PostalCode, err = util.Decrypt(addr.PostalCode, r.encryptionKey)
	if err != nil {
		return err
	}
	addr.Country, err = util.Decrypt(addr.Country, r.encryptionKey)
	if err != nil {
		return err
	}
	if addr.Phone != nil && *addr.Phone != "" {
		decPhone, err := util.Decrypt(*addr.Phone, r.encryptionKey)
		if err != nil {
			return err
		}
		addr.Phone = &decPhone
	}
	return nil
}
