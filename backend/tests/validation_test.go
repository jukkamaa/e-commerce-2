package tests

import (
	"ecommerce/internal/util"
	"testing"
)

func TestValidation_Email(t *testing.T) {
	tests := []struct {
		email string
		valid bool
	}{
		// Valid cases
		{"test@example.com", true},
		{"user.name+tag@domain.co.uk", true},
		{"a@b.c", true},
		{"123@456.com", true},

		// Invalid cases
		{"", false},
		{"missingat.com", false},
		{"@domain.com", false},
		{"user@domain", false},
		{"user@", false},
		{"user@domain.", false},
		{"user @domain.com", false},
		{"user@domain. com", false},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			got := util.IsValidEmail(tt.email)
			if got != tt.valid {
				t.Errorf("IsValidEmail(%q) = %v; want %v", tt.email, got, tt.valid)
			}
		})
	}
}

func TestValidation_Password(t *testing.T) {
	tests := []struct {
		name     string
		password string
		valid    bool
	}{
		// Valid cases
		{"Valid password", "SecurePass123!", true},
		{"Valid password with punctuation", "aB1.cDeFgHiJkL", true},
		{"Valid password maximum length", "aB1!asdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdf123", true},

		// Invalid cases
		{"Empty password", "", false},
		{"Too short", "Sec123!", false},
		{"Missing uppercase", "securepass123!", false},
		{"Missing lowercase", "SECUREPASS123!", false},
		{"Missing digit", "SecurePass!!!", false},
		{"Missing symbol/punctuation", "SecurePass123", false},
		{"Too long", "aB1!asdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdfasdf12345", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := util.IsValidPassword(tt.password)
			if got != tt.valid {
				t.Errorf("IsValidPassword(%q) = %v; want %v", tt.password, got, tt.valid)
			}
		})
	}
}

func TestValidation_CountryCode(t *testing.T) {
	tests := []struct {
		code  string
		valid bool
	}{
		{"US", true},
		{"FI", true},
		{"de", true}, // case insensitivity check
		{"SE", true},
		{"XX", false}, // invalid code
		{"", false},
		{"USA", false}, // 3-letter code
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			got := util.IsValidCountryCode(tt.code)
			if got != tt.valid {
				t.Errorf("IsValidCountryCode(%q) = %v; want %v", tt.code, got, tt.valid)
			}
		})
	}
}

func TestValidation_PostalCode(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		country string
		valid   bool
	}{
		{"FI Valid", "00100", "FI", true},
		{"FI Invalid length", "0010", "FI", false},
		{"FI Invalid char", "0010a", "FI", false},
		{"US Valid 5-digit", "90210", "US", true},
		{"US Valid 9-digit", "90210-1234", "US", true},
		{"US Invalid", "902101", "US", false},
		{"Generic Valid", "ABC-123", "CA", true},
		{"Generic Too Long", "ABC-12345678", "CA", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := util.IsValidPostalCode(tt.code, tt.country)
			if got != tt.valid {
				t.Errorf("IsValidPostalCode(%q, %q) = %v; want %v", tt.code, tt.country, got, tt.valid)
			}
		})
	}
}

func TestValidation_Phone(t *testing.T) {
	tests := []struct {
		name  string
		phone string
		valid bool
	}{
		{"Valid standard", "+358 40 1234567", true},
		{"Valid dashes", "040-123-4567", true},
		{"Valid parens", "(09) 123 456", true},
		{"Too short", "123", false},
		{"Too long", "+358123456789012345", false},
		{"Invalid char", "phone-12345", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := util.IsValidPhone(tt.phone)
			if got != tt.valid {
				t.Errorf("IsValidPhone(%q) = %v; want %v", tt.phone, got, tt.valid)
			}
		})
	}
}
