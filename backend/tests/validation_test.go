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
