// Package config loads, validates, and stores runtime environment configurations
// for the backend server, ensuring all required parameters are present at startup.
package config

import (
	"encoding/base64"
	"log"
	"os" // Used to read environment variables.
	"strconv"
)

// Config groups all runtime configuration settings needed by the application.
// This structure holds API server settings, database connection parameters,
// JWT signing keys, CORS origins, cookie security settings, Google OAuth secrets,
// Google reCAPTCHA keys, and SMTP server details.
// Principle: A single strongly-typed struct keeps configuration explicit and easy to pass around.
type Config struct {
	AppEnv  string // "dev" or "prod" specifying the environment.
	APIPort string // Port on which the API server listens (e.g., "8080").

	DBHost     string // PostgreSQL hostname (e.g., "postgres" within docker or "localhost").
	DBName     string // Database name for Postgres.
	DBUser     string // Username for Postgres.
	DBPassword string // Password for Postgres.
	DBPort     string // Connection port for Postgres (e.g., "5432").
	DBSSLMode  string // SSL mode for PostgreSQL connection (e.g., "disable", "require").

	JWTAccessSecret  string // Secret signing key for generating/verifying JWT Access Tokens.
	JWTRefreshSecret string // Secret signing key for generating/verifying JWT Refresh Tokens.

	WebOrigin string // The allowed origin for CORS requests (typically the frontend URL).

	CookieSecure   bool   // Boolean flag indicating if cookies should be sent only over HTTPS.
	CookieSameSite string // SameSite configuration policy for cookies (e.g., "lax", "strict", "none").

	GoogleClientID     string // Client ID used to verify Google OAuth authentication requests.
	GoogleClientSecret string // Client secret used to exchange Google authorization codes for tokens.
	GoogleRedirectURL  string // Registered redirect URI callback for Google OAuth authentication flow.

	RecaptchaSecret string // Google reCAPTCHA v3 private secret key for robot verification.

	SMTPHost string // Hostname of the SMTP server for sending emails.
	SMTPPort string // Port of the SMTP server (e.g., "1025" or "587").
	SMTPFrom string // Sender email address for outgoing system emails.

	TOTPEncryptionKey string // AES-256 key used to encrypt/decrypt TOTP secrets inside the database.
	DBEncryptionKey   []byte // Loaded from DB_ENCRYPTION_KEY (decoded from Base64)
	TaxRate           float64 // Configurable tax rate (e.g. 0.24 for 24% VAT)
	StripeSecretKey   string  // Stripe API secret key for payment intent operations
	RabbitMQURL       string  // URL for RabbitMQ connection (e.g. amqp://app:app@rabbitmq:5672/)
}

// Load parses environment variables and constructs a Config struct populated with values.
// Standard default values are fallback options for optional configurations.
// Critical settings (like credentials/keys) enforce presence via mustEnv and exit if missing.
// Principle: Centralize env parsing so other packages don't touch os.Getenv directly.
func Load() Config {
	dbEncKeyBase64 := getEnv("DB_ENCRYPTION_KEY", "")
	var dbEncKey []byte
	if dbEncKeyBase64 != "" {
		var err error
		dbEncKey, err = base64.StdEncoding.DecodeString(dbEncKeyBase64)
		if err != nil {
			log.Fatalf("invalid DB_ENCRYPTION_KEY base64: %v", err)
		}
		if len(dbEncKey) != 32 {
			log.Fatalf("DB_ENCRYPTION_KEY must be exactly 32 bytes after base64 decoding, got %d bytes", len(dbEncKey))
		}
	} else {
		// Fallback for development if not provided or empty
		dbEncKey = []byte("this-is-a-32-byte-encryption-key")
	}

	taxRateStr := getEnv("TAX_RATE", "0.24")
	taxRate, err := strconv.ParseFloat(taxRateStr, 64)
	if err != nil {
		log.Printf("invalid TAX_RATE %q, fallback to 0.24: %v", taxRateStr, err)
		taxRate = 0.24
	}

	return Config{
		AppEnv:  getEnv("APP_ENV", "dev"),   // Read APP_ENV or default "dev".
		APIPort: getEnv("API_PORT", "8080"), // Read API_PORT or default "8080".

		DBHost:     getEnv("DB_HOST", "postgres"),      // Use "postgres" (docker service name) by default.
		DBName:     mustEnv("POSTGRES_DB"),             // Read DB name from env used by Postgres container.
		DBUser:     mustEnv("POSTGRES_USER"),           // Read DB user.
		DBPassword: mustEnv("POSTGRES_PASSWORD"),       // Read DB password.
		DBPort:     getEnv("POSTGRES_PORT", "5432"),    // Read DB port.
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),    // In dev, disable SSL for simplicity.

		JWTAccessSecret:  mustEnv("JWT_ACCESS_SECRET"),   // Required access secret
		JWTRefreshSecret: mustEnv("JWT_REFRESH_SECRET"), // Required refresh secret

		WebOrigin: mustEnv("WEB_ORIGIN"),

		CookieSecure:   getEnv("COOKIE_SECURE", "false") == "true", // Set true for HTTPS-only cookies.
		CookieSameSite: getEnv("COOKIE_SAMESITE", "lax"),           // SameSite policy for cookies.

		GoogleClientID:     mustEnv("GOOGLE_OAUTH_CLIENT_ID"),     // Required Google OAuth Client ID.
		GoogleClientSecret: mustEnv("GOOGLE_OAUTH_CLIENT_SECRET"), // Required Google OAuth Client Secret.
		GoogleRedirectURL:  mustEnv("GOOGLE_OAUTH_REDIRECT_URL"),  // Required Google OAuth Redirect URL.

		RecaptchaSecret: getEnv("RECAPTCHA_SECRET", ""), // Required in prod, optional in dev depending on setup.

		SMTPHost: getEnv("SMTP_HOST", "mailpit"),
		SMTPPort: getEnv("SMTP_PORT", "1025"),
		SMTPFrom: getEnv("SMTP_FROM", "noreply@example.com"),

		TOTPEncryptionKey: getEnv("TOTP_ENCRYPTION_KEY", ""),
		DBEncryptionKey:   dbEncKey,
		TaxRate:           taxRate,
		StripeSecretKey:   mustEnv("STRIPE_SECRET_KEY"),
		RabbitMQURL:       getEnv("RABBITMQ_URL", "amqp://app:app@rabbitmq:5672/"),
	}
}

// getEnv retrieves the environment variable value associated with key.
// If the variable is empty or not set, it returns the provided fallback string.
// Principle: Keeps Load() clean and avoids repeated conditional check boilerplate.
func getEnv(key, fallback string) string {
	v := os.Getenv(key) // Read environment variable by key.
	if v == "" {        // If not set (empty), use fallback.
		return fallback // Return the default.
	}
	return v // Return actual env var value.
}

// mustEnv retrieves the environment variable value associated with key.
// If the variable is empty or not set, it writes a fatal log and terminates the application immediately.
// Principle: Fail-fast on startup when required environment variables are missing.
func mustEnv(key string) string {
	value := os.Getenv(key) // Read environment variable by key.
	if value == "" {        // If not set (empty), the application cannot proceed.
		log.Fatalf("missing required env var: %s", key) // Terminate program with error message.
	}
	return value // Return required env var value.
}
