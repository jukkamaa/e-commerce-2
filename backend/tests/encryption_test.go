package tests

import (
	"context"
	"encoding/json"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/domain"
	"ecommerce/internal/repo"
	"ecommerce/internal/util"

	"github.com/google/uuid"
)

func TestEncryptionAtRest(t *testing.T) {
	ctx := context.Background()

	cfg := config.Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBName:     getEnv("POSTGRES_DB", "app"),
		DBUser:     getEnv("POSTGRES_USER", "app"),
		DBPassword: getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:     getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:  "disable",
	}

	// Use standard 32-byte key for encryption test
	encryptionKey := []byte("this-is-a-32-byte-encryption-key")

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	// Clean up and setup test environment with user and order
	userID := uuid.New().String()
	_, err = pool.Exec(ctx, "INSERT INTO users (id, email) VALUES ($1, $2)", userID, "test-encrypt-"+userID+"@example.com")
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID)

	orderID := uuid.New().String()
	_, err = pool.Exec(ctx, "INSERT INTO orders (id, user_id) VALUES ($1, $2)", orderID, userID)
	if err != nil {
		t.Fatalf("Failed to create test order: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM orders WHERE id = $1", orderID)

	t.Run("Address Book Encryption", func(t *testing.T) {
		r := repo.NewAddressRepo(pool, encryptionKey)

		addr := &domain.Address{
			UserID:     userID,
			FullName:   "John Doe",
			Line1:      "123 Main St",
			City:       "Springfield",
			PostalCode: "12345",
			Country:    "USA",
		}

		id, err := r.Create(ctx, addr)
		if err != nil {
			t.Fatalf("Failed to create address: %v", err)
		}
		defer r.Delete(ctx, id)

		// 1. Verify direct DB lookup returns encrypted values (PII should not be plaintext)
		var rawFullName, rawLine1, rawCity string
		err = pool.QueryRow(ctx, "SELECT full_name, line1, city FROM addresses WHERE id = $1", id).Scan(&rawFullName, &rawLine1, &rawCity)
		if err != nil {
			t.Fatalf("Failed to query raw db address: %v", err)
		}

		if rawFullName == "John Doe" || rawLine1 == "123 Main St" || rawCity == "Springfield" {
			t.Errorf("PII data is stored in plaintext in the database!")
		}

		// Verify we can decrypt them
		decName, err := util.Decrypt(rawFullName, encryptionKey)
		if err != nil || decName != "John Doe" {
			t.Errorf("Failed to decrypt raw full_name, got %s, err: %v", decName, err)
		}

		// 2. Verify repo GetByID returns decrypted address
		fetched, err := r.GetByID(ctx, id)
		if err != nil {
			t.Fatalf("Failed to get address via repo: %v", err)
		}

		if fetched.FullName != "John Doe" || fetched.Line1 != "123 Main St" || fetched.City != "Springfield" {
			t.Errorf("Fetched address did not decrypt properly, got: %+v", fetched)
		}

		// 3. Test list endpoint
		list, err := r.ListByUserID(ctx, userID)
		if err != nil || len(list) == 0 {
			t.Fatalf("Failed to list user addresses, err: %v", err)
		}
		if list[0].FullName != "John Doe" {
			t.Errorf("Listed address was not decrypted")
		}
	})

	t.Run("Order Address Payload Encryption", func(t *testing.T) {
		r := repo.NewOrderRepo(pool, encryptionKey)

		shipping := domain.Address{
			FullName:   "Jane Doe",
			Line1:      "456 Oak Ave",
			City:       "Metropolis",
			PostalCode: "54321",
			Country:    "USA",
		}
		billing := domain.Address{
			FullName:   "Jane Doe",
			Line1:      "456 Oak Ave",
			City:       "Metropolis",
			PostalCode: "54321",
			Country:    "USA",
		}

		err := r.SaveOrderAddresses(ctx, orderID, shipping, billing)
		if err != nil {
			t.Fatalf("Failed to save order addresses: %v", err)
		}

		// Verify database has encrypted JSON strings
		var rawShipping, rawBilling []byte
		err = pool.QueryRow(ctx, "SELECT shipping_address, billing_address FROM order_addresses WHERE order_id = $1", orderID).Scan(&rawShipping, &rawBilling)
		if err != nil {
			t.Fatalf("Failed to query raw db order addresses: %v", err)
		}

		var encShippingStr string
		if err := json.Unmarshal(rawShipping, &encShippingStr); err != nil {
			t.Fatalf("Failed to unmarshal raw shipping jsonb to string: %v", err)
		}

		if encShippingStr == "" || len(encShippingStr) < 10 {
			t.Errorf("Expected encrypted shipping string, got: %s", encShippingStr)
		}

		// Verify it decrypts back to valid JSON address
		decShipping, err := util.Decrypt(encShippingStr, encryptionKey)
		if err != nil {
			t.Fatalf("Failed to decrypt shipping address: %v", err)
		}

		var decAddr domain.Address
		if err := json.Unmarshal([]byte(decShipping), &decAddr); err != nil {
			t.Fatalf("Decrypted string is not valid JSON: %v", err)
		}
		if decAddr.FullName != "Jane Doe" {
			t.Errorf("Decrypted address struct has wrong values")
		}

		// Verify repo retrieval decrypts automatically
		sFetched, bFetched, err := r.GetOrderAddresses(ctx, orderID)
		if err != nil {
			t.Fatalf("Failed to get order addresses via repo: %v", err)
		}

		if sFetched.FullName != "Jane Doe" || bFetched.FullName != "Jane Doe" {
			t.Errorf("Repo-fetched order addresses are incorrect or not decrypted")
		}
	})

	t.Run("Payment Fields Encryption", func(t *testing.T) {
		r := repo.NewPaymentRepo(pool, encryptionKey)

		providerRef := "ch_123456789"
		email := "jane.doe@example.com"
		meta := &domain.CardNetworkMetadata{
			Brand:    "Visa",
			Last4:    "4242",
			ExpMonth: 12,
			ExpYear:  2030,
		}

		payment := &domain.Payment{
			OrderID:             orderID,
			Provider:            "stripe",
			ProviderRef:         &providerRef,
			Status:              "SUCCESS",
			CustomerEmail:       &email,
			CardNetworkMetadata: meta,
		}

		id, err := r.Create(ctx, payment)
		if err != nil {
			t.Fatalf("Failed to create payment: %v", err)
		}

		// Verify database stores encrypted strings
		var rawRef, rawEmail, rawMeta *string
		err = pool.QueryRow(ctx, "SELECT provider_ref, customer_email, card_network_metadata FROM payments WHERE id = $1", id).Scan(&rawRef, &rawEmail, &rawMeta)
		if err != nil {
			t.Fatalf("Failed to query raw db payment: %v", err)
		}

		if rawRef == nil || rawEmail == nil || rawMeta == nil {
			t.Fatalf("Unexpected NULL values in encrypted columns")
		}

		if *rawRef == providerRef || *rawEmail == email {
			t.Errorf("Payment fields stored in plaintext!")
		}

		// Decrypt manually to verify
		decRef, err := util.Decrypt(*rawRef, encryptionKey)
		if err != nil || decRef != providerRef {
			t.Errorf("Failed to decrypt providerRef")
		}

		decEmail, err := util.Decrypt(*rawEmail, encryptionKey)
		if err != nil || decEmail != email {
			t.Errorf("Failed to decrypt email")
		}

		// Verify repo GetByOrderID returns decrypted fields
		fetched, err := r.GetByOrderID(ctx, orderID)
		if err != nil {
			t.Fatalf("Failed to get payment by order ID: %v", err)
		}

		if fetched.ProviderRef == nil || *fetched.ProviderRef != providerRef {
			t.Errorf("Decrypted provider ref mismatch")
		}
		if fetched.CustomerEmail == nil || *fetched.CustomerEmail != email {
			t.Errorf("Decrypted email mismatch")
		}
		if fetched.CardNetworkMetadata == nil || fetched.CardNetworkMetadata.Brand != "Visa" {
			t.Errorf("Decrypted card metadata mismatch")
		}
	})
}
