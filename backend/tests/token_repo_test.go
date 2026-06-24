package tests

import (
	"context"
	"testing"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	"ecommerce/internal/repo"

	"github.com/google/uuid"
)

func TestTokenRepo_Blacklist(t *testing.T) {
	ctx := context.Background()

	cfg := config.Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBName:     getEnv("POSTGRES_DB", "app"),
		DBUser:     getEnv("POSTGRES_USER", "app"),
		DBPassword: getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:     getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:  "disable",
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping integration test: %v", err)
	}
	defer pool.Close()

	r := repo.NewTokenRepo(pool)

	testJTI := uuid.New().String()
	expiresAt := time.Now().Add(10 * time.Minute)

	// 1. Initially it should not be blacklisted
	isBlacklisted, err := r.IsAccessTokenBlacklisted(ctx, testJTI)
	if err != nil {
		t.Fatalf("Unexpected error checking blacklist: %v", err)
	}
	if isBlacklisted {
		t.Errorf("Expected test JTI to not be blacklisted initially")
	}

	// 2. Blacklist it
	err = r.BlacklistAccessToken(ctx, testJTI, expiresAt)
	if err != nil {
		t.Fatalf("Unexpected error blacklisting token: %v", err)
	}

	// 3. Verify it is now blacklisted
	isBlacklisted, err = r.IsAccessTokenBlacklisted(ctx, testJTI)
	if err != nil {
		t.Fatalf("Unexpected error checking blacklist: %v", err)
	}
	if !isBlacklisted {
		t.Errorf("Expected test JTI to be blacklisted after calling BlacklistAccessToken")
	}
}
