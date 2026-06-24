package util

import (
	"testing"
	"time"
)

func TestCrypto(t *testing.T) {
	key := []byte("01234567890123456789012345678901") // 32-bytes
	plainText := "secret_totp_key_123"

	cipherText, err := Encrypt(plainText, key)
	if err != nil {
		t.Fatalf("encryption failed: %v", err)
	}

	decrypted, err := Decrypt(cipherText, key)
	if err != nil {
		t.Fatalf("decryption failed: %v", err)
	}

	if decrypted != plainText {
		t.Errorf("decrypted text %q does not match plain text %q", decrypted, plainText)
	}
}

func TestTOTP(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("secret generation failed: %v", err)
	}

	if len(secret) == 0 {
		t.Error("expected non-empty secret")
	}

	// Generate code at current step
	step := time.Now().Unix() / 30
	code, err := GenerateTOTPCode(secret, step)
	if err != nil {
		t.Fatalf("code generation failed: %v", err)
	}

	if len(code) != 6 {
		t.Errorf("expected 6-digit code, got %q", code)
	}

	// Verify code
	if !VerifyTOTPCode(secret, code) {
		t.Error("expected code verification to succeed")
	}

	// Verify code with drift
	codeDrift, err := GenerateTOTPCode(secret, step-1)
	if err == nil {
		if !VerifyTOTPCode(secret, codeDrift) {
			t.Error("expected code verification with drift -1 to succeed")
		}
	}

	// Verify invalid code
	if VerifyTOTPCode(secret, "123456") {
		t.Error("expected invalid code to fail verification")
	}
}
