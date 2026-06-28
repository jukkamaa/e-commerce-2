package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	apphttp "ecommerce/internal/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestAuthResilience_MeEndpointNotFound(t *testing.T) {
	ctx := context.Background()

	cfg := config.Config{
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBName:            getEnv("POSTGRES_DB", "app"),
		DBUser:            getEnv("POSTGRES_USER", "app"),
		DBPassword:        getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:            getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:         "disable",
		JWTAccessSecret:   "test-access-secret-key-12345",
		JWTRefreshSecret:  "test-refresh-secret-key-12345",
		WebOrigin:         "http://localhost:3000",
		GoogleRedirectURL: "http://localhost:8080/api/v1/auth/google/callback",
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test: database connection failed: %v", err)
	}
	defer pool.Close()

	router := apphttp.NewRouter(cfg, pool)

	// Create JWT for a random user ID (which won't exist in the database)
	userID := uuid.New().String()
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":  userID,
		"role": "user",
		"iat":  now.Unix(),
		"exp":  now.Add(15 * time.Minute).Unix(),
		"jti":  uuid.New().String(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString([]byte(cfg.JWTAccessSecret))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}

	// Make request to GET /api/v1/me
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	router.ServeHTTP(w, req)

	// We expect a 500 Internal Server Error, indicating it did not return partial data with 200 OK.
	if w.Code != http.StatusInternalServerError {
		t.Errorf("Expected status 500 on user not found, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response body: %v", err)
	}

	errMap, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected error object in response: %v", resp)
	}

	if errMap["code"] != "INTERNAL_ERROR" {
		t.Errorf("expected error code INTERNAL_ERROR, got %v", errMap["code"])
	}
}

func TestAuthResilience_RabbitMQGracefulDegradation(t *testing.T) {
	ctx := context.Background()

	// Use an environment/URL configuration that triggers rabbitmq initialization failure
	cfg := config.Config{
		AppEnv:            "prod", // avoid "test" app env branch that automatically uses SyncEventBus
		RabbitMQURL:       "amqp://invalid-user:invalid-pwd@localhost:9999/", // invalid URL
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBName:            getEnv("POSTGRES_DB", "app"),
		DBUser:            getEnv("POSTGRES_USER", "app"),
		DBPassword:        getEnv("POSTGRES_PASSWORD", "app"),
		DBPort:            getEnv("POSTGRES_PORT", "5432"),
		DBSSLMode:         "disable",
		JWTAccessSecret:   "test-access-secret-key-12345",
		JWTRefreshSecret:  "test-refresh-secret-key-12345",
		WebOrigin:         "http://localhost:3000",
		GoogleRedirectURL: "http://localhost:8080/api/v1/auth/google/callback",
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test: database connection failed: %v", err)
	}
	defer pool.Close()

	// This should NOT crash/call log.Fatalf, but complete and return the router.
	router := apphttp.NewRouter(cfg, pool)
	if router == nil {
		t.Errorf("Expected router to be initialized, got nil")
	}
}
