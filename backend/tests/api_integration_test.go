package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ecommerce/internal/config"
	"ecommerce/internal/db"
	apphttp "ecommerce/internal/http"
)

func TestAPIIntegration_Endpoints(t *testing.T) {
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
		t.Skipf("Skipping API integration test: database connection failed: %v", err)
	}
	defer pool.Close()

	// Initialize Router
	router := apphttp.NewRouter(cfg, pool)

	// 1. Test GET /healthz
	t.Run("GET /healthz", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/healthz", nil)
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}
		if resp["status"] != "ok" {
			t.Errorf("Expected status 'ok', got %q", resp["status"])
		}
	})

	// 2. Test GET /api/v1/products
	t.Run("GET /api/v1/products", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/api/v1/products", nil)
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse products list response: %v", err)
		}
		if _, ok := resp["items"]; !ok {
			t.Errorf("Expected 'items' field in response")
		}
	})

	// 3. Test GET /api/v1/products/:id with invalid ID
	t.Run("GET /api/v1/products/:id with invalid format", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/api/v1/products/invalid-id-format", nil)
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}
	})

	// 4. Test GET /api/v1/products/:id with non-existent UUID
	t.Run("GET /api/v1/products/:id not found", func(t *testing.T) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/api/v1/products/00000000-0000-0000-0000-000000000000", nil)
		router.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status 404, got %d", w.Code)
		}
	})

	// 5. Test POST /api/v1/auth/login with invalid input (validation failure)
	t.Run("POST /api/v1/auth/login empty credentials", func(t *testing.T) {
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]string{
			"email":    "",
			"password": "",
		})
		req, _ := http.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}
	})
}
