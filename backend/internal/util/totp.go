// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// GenerateTOTPSecret generates a secure, cryptographically random Base32 encoded string.
// It generates 20 random bytes (160 bits, which is the standard size recommended by RFC 4226/6238 for TOTP).
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20) // 160 bits is standard for TOTP
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// GenerateTOTPCode calculates a 6-digit TOTP code for a given secret at a specific 30-second timeStep.
// It performs standard HMAC-SHA1 signature calculations:
// 1. Decodes the Base32 secret key.
// 2. Converts the time step into an 8-byte big-endian byte array.
// 3. Computes the HMAC-SHA1 hash of the time step array using the decoded secret key.
// 4. Extracts a 4-byte dynamic binary code from the hash using the offset indicator.
// 5. Converts the dynamic code to a 6-digit integer and formats it with leading zeros.
func GenerateTOTPCode(secret string, timeStep int64) (string, error) {
	secret = strings.ToUpper(strings.TrimSpace(secret))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		// Try standard decoding if no-padding decode fails
		key, err = base32.StdEncoding.DecodeString(secret)
		if err != nil {
			return "", err
		}
	}

	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(timeStep))

	h := hmac.New(sha1.New, key)
	h.Write(buf)
	sum := h.Sum(nil)

	offset := sum[len(sum)-1] & 0xf
	code := (int32(sum[offset])&0x7f)<<24 |
		(int32(sum[offset+1])&0xff)<<16 |
		(int32(sum[offset+2])&0xff)<<8 |
		(int32(sum[offset+3])&0xff)

	code = code % 1000000
	return fmt.Sprintf("%06d", code), nil
}

// VerifyTOTPCode checks if the given 6-digit code matches the secret.
// It verifies the code against three time steps: the current time step, the previous step (current - 1),
// and the next step (current + 1) to tolerate clock drift between the server and the client's authenticator app.
func VerifyTOTPCode(secret string, code string) bool {
	if len(code) != 6 {
		return false
	}
	currentTime := time.Now().Unix()
	currentStep := currentTime / 30

	// Check current step, step -1, and step +1 for drift tolerance
	for _, step := range []int64{currentStep, currentStep - 1, currentStep + 1} {
		expectedCode, err := GenerateTOTPCode(secret, step)
		if err == nil && expectedCode == code {
			return true
		}
	}
	return false
}
