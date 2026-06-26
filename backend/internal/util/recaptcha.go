// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ReCAPTCHAResponse represents the JSON response returned by Google's siteverify API.
type ReCAPTCHAResponse struct {
	Success     bool     `json:"success"`      // Whether the user's captcha token is valid.
	ChallengeTS string   `json:"challenge_ts"` // Timestamp of the challenge load.
	Hostname    string   `json:"hostname"`     // Hostname of the site where the reCAPTCHA was solved.
	ErrorCodes  []string `json:"error-codes"`  // Optional list of error codes if verification failed.
}

// VerifyReCAPTCHA verifies the client-side reCAPTCHA response token against Google's API.
// It sends a POST request formatted as `application/x-www-form-urlencoded` containing the token and secret key.
// If secret is blank, it logs a warning and skips check (to simplify local development setup without internet access).
// Principle: Multi-factor bot detection prevents automated registration/crawling spam attacks.
func VerifyReCAPTCHA(secret, token string) error {
	if secret == "" {
		// If no secret is configured, bypass for local dev to prevent blocking.
		if flag.Lookup("test.v") == nil {
			fmt.Println("Warning: RECAPTCHA_SECRET is not set, skipping verification")
		}
		return nil
	}

	if token == "" {
		return fmt.Errorf("captcha token is missing")
	}

	apiURL := "https://www.google.com/recaptcha/api/siteverify"

	// Using x-www-form-urlencoded
	data := url.Values{}
	data.Set("secret", secret)
	data.Set("response", token)

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest("POST", apiURL, strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create recaptcha request: %w", err)
	}

	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute recaptcha request: %w", err)
	}
	defer resp.Body.Close()

	var result ReCAPTCHAResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to parse recaptcha response: %w", err)
	}

	if !result.Success {
		return fmt.Errorf("recaptcha validation failed: %v", result.ErrorCodes)
	}

	return nil
}
