// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
)

// Encrypt encrypts standard plainText using AES-GCM (Galois/Counter Mode) authenticated symmetric encryption with a 256-bit (32-byte) key.
// It generates a secure random nonce, prepends it to the encrypted byte output, and formats the result as a Base64 string.
// Principle: GCM provides both confidentiality and integrity verification (authenticated encryption).
func Encrypt(plainText string, key []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("key must be exactly 32 bytes")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	cipherText := gcm.Seal(nonce, nonce, []byte(plainText), nil)
	return base64.StdEncoding.EncodeToString(cipherText), nil
}

// Decrypt decrypts a Base64 encoded ciphertext using AES-GCM decryption with a 256-bit (32-byte) key.
// It extracts the nonce value prefixed to the start of the decoded byte slice to open the cipher text.
func Decrypt(cryptoText string, key []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("key must be exactly 32 bytes")
	}

	cipherText, err := base64.StdEncoding.DecodeString(cryptoText)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(cipherText) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	nonce, actualCipherText := cipherText[:nonceSize], cipherText[nonceSize:]
	plainText, err := gcm.Open(nil, nonce, actualCipherText, nil)
	if err != nil {
		return "", err
	}

	return string(plainText), nil
}
