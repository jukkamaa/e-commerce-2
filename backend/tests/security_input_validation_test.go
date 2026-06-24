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
	"ecommerce/internal/domain"
	apphttp "ecommerce/internal/http"
	"ecommerce/internal/repo"
)

func TestSecurity_InputValidation(t *testing.T) {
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
		t.Skipf("Skipping security test: database connection failed: %v", err)
	}
	defer pool.Close()

	// 1. SQL Injection Test on Repo Search Filter
	t.Run("SQL Injection on Search Query", func(t *testing.T) {
		r := repo.NewProductRepo(pool)

		// A query that attempts SQL injection
		sqlInjectionQuery := "'; SELECT * FROM users; --"
		filter := domain.ProductFilter{
			Query: sqlInjectionQuery,
		}

		products, err := r.List(ctx, filter)
		if err != nil {
			t.Fatalf("Unexpected error: DB failed to execute parameterized query safely: %v", err)
		}

		// Since pgx uses parameterized queries, it should escape the input.
		// It will literally search for the string and find nothing.
		if len(products) > 0 {
			t.Errorf("Expected 0 results for injection query, got %d. Parameterized query failed to escape.", len(products))
		}
	})

	// 2. Input Validation Rejection on Auth Register (Malformed Email)
	t.Run("Malformed Email rejection in Auth Register", func(t *testing.T) {
		router := apphttp.NewRouter(cfg, pool)

		w := httptest.NewRecorder()
		// Try to register with an email that is clearly malformed (missing dot, spaces, or script tag with spaces)
		body, _ := json.Marshal(map[string]string{
			"email":    "<script> alert('XSS') </script>@domain.com",
			"password": "SecurePassword123!",
		})

		req, _ := http.NewRequest("POST", "/api/v1/auth/register", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400 for malformed email, got %d", w.Code)
		}
	})

	// 3. Weak Password Rejection in Auth Register
	t.Run("Weak Password rejection in Auth Register", func(t *testing.T) {
		router := apphttp.NewRouter(cfg, pool)

		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]string{
			"email":    "validemail@example.com",
			"password": "weak",
		})

		req, _ := http.NewRequest("POST", "/api/v1/auth/register", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400 for weak password, got %d", w.Code)
		}
	})
}
