// Package util contains helper functions and shared utilities for password hashing,
// cryptographic token generation, TOTP MFA, field validation, and reCAPTCHA checks.
package util

import (
	"regexp"
	"strings"
	"unicode"
)

// Regular expression matching standard email address formats (e.g. user@domain.com).
var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// IsValidEmail validates that the given email address string matches a basic RFC-compliant pattern.
func IsValidEmail(email string) bool {
	return emailRe.MatchString(email)
}

// IsValidPassword checks if a plain-text password satisfies the security complexity rules:
// - At least 1 uppercase letter.
// - At least 1 lowercase letter.
// - At least 1 numerical digit.
// - At least 1 special symbol or punctuation character.
// - Length between 8 and 128 characters (inclusive).
// Principle: Enforcing high password complexity limits brute-force susceptibility.
func IsValidPassword(pw string) bool {
	hasUpper := false
	hasLower := false
	hasNumber := false
	hasSymbol := false
	hasLength := false

	// Check all conditions in a single loop for efficiency
	for _, char := range pw {
		if unicode.IsUpper(char) { // has uppercase letter
			hasUpper = true
		} else if unicode.IsLower(char) { // has lowercase letter
			hasLower = true
		} else if unicode.IsNumber(char) { // Has numbers
			hasNumber = true
		} else if unicode.IsPunct(char) || unicode.IsSymbol(char) { // Has symbols and punctuations
			hasSymbol = true
		}
	}

	// Is long enough and not too long
	if len(pw) >= 8 && len(pw) <= 128 {
		hasLength = true
	} else {
		hasLength = false
	}

	return hasLength && hasUpper && hasLower && hasNumber && hasSymbol
}

// ISO 3166-1 alpha-2 valid list of country codes (e.g. US, FI, DE)
var isoCountryCodes = map[string]bool{
	"AF": true, "AX": true, "AL": true, "DZ": true, "AS": true, "AD": true, "AO": true, "AI": true, "AQ": true, "AG": true,
	"AR": true, "AM": true, "AW": true, "AU": true, "AT": true, "AZ": true, "BS": true, "BH": true, "BD": true, "BB": true,
	"BY": true, "BE": true, "BZ": true, "BJ": true, "BM": true, "BT": true, "BO": true, "BQ": true, "BA": true, "BW": true,
	"BV": true, "BR": true, "IO": true, "BN": true, "BG": true, "BF": true, "BI": true, "CV": true, "KH": true, "CM": true,
	"CA": true, "KY": true, "CF": true, "TD": true, "CL": true, "CN": true, "CX": true, "CC": true, "CO": true, "KM": true,
	"CD": true, "CG": true, "CK": true, "CR": true, "CI": true, "HR": true, "CU": true, "CW": true, "CY": true, "CZ": true,
	"DK": true, "DJ": true, "DM": true, "DO": true, "EC": true, "EG": true, "SV": true, "GQ": true, "ER": true, "EE": true,
	"SZ": true, "ET": true, "FK": true, "FO": true, "FJ": true, "FI": true, "FR": true, "GF": true, "PF": true, "TF": true,
	"GA": true, "GM": true, "GE": true, "DE": true, "GH": true, "GI": true, "GR": true, "GL": true, "GD": true, "GP": true,
	"GU": true, "GT": true, "GG": true, "GN": true, "GW": true, "GY": true, "HT": true, "HM": true, "VA": true, "HN": true,
	"HK": true, "HU": true, "IS": true, "IN": true, "ID": true, "IR": true, "IQ": true, "IE": true, "IM": true, "IL": true,
	"IT": true, "JM": true, "JP": true, "JE": true, "JO": true, "KZ": true, "KE": true, "KI": true, "KP": true, "KR": true,
	"KW": true, "KG": true, "LA": true, "LV": true, "LB": true, "LS": true, "LR": true, "LY": true, "LI": true, "LT": true,
	"LU": true, "MO": true, "MG": true, "MW": true, "MY": true, "MV": true, "ML": true, "MT": true, "MH": true, "MQ": true,
	"MR": true, "MU": true, "YT": true, "MX": true, "FM": true, "MD": true, "MC": true, "MN": true, "ME": true, "MS": true,
	"MA": true, "MZ": true, "MM": true, "NA": true, "NR": true, "NP": true, "NL": true, "NC": true, "NZ": true, "NI": true,
	"NE": true, "NG": true, "NU": true, "NF": true, "MP": true, "NO": true, "OM": true, "PK": true, "PW": true, "PS": true,
	"PA": true, "PG": true, "PY": true, "PE": true, "PH": true, "PN": true, "PL": true, "PT": true, "PR": true, "QA": true,
	"RE": true, "RO": true, "RU": true, "RW": true, "BL": true, "SH": true, "KN": true, "LC": true, "MF": true, "PM": true,
	"VC": true, "WS": true, "SM": true, "ST": true, "SA": true, "SN": true, "RS": true, "SC": true, "SL": true, "SG": true,
	"SX": true, "SK": true, "SI": true, "SB": true, "SO": true, "ZA": true, "GS": true, "SS": true, "ES": true, "LK": true,
	"SD": true, "SR": true, "SJ": true, "SE": true, "CH": true, "SY": true, "TW": true, "TJ": true, "TZ": true, "TH": true,
	"TL": true, "TG": true, "TK": true, "TO": true, "TT": true, "TN": true, "TR": true, "TM": true, "TC": true, "TV": true,
	"UG": true, "UA": true, "AE": true, "GB": true, "UM": true, "US": true, "UY": true, "UZ": true, "VU": true, "VE": true,
	"VN": true, "VG": true, "VI": true, "WF": true, "EH": true, "YE": true, "ZM": true, "ZW": true,
}

var postalCodeUS = regexp.MustCompile(`^\d{5}(-\d{4})?$`)
var postalCodeFI = regexp.MustCompile(`^\d{5}$`)
var postalCodeDE = regexp.MustCompile(`^\d{5}$`)
var postalCodeGeneric = regexp.MustCompile(`^[a-zA-Z0-9\s\-]{3,10}$`)

var phoneFormat = regexp.MustCompile(`^\+?[0-9\s\-\(\)]+$`)

// IsValidCountryCode checks if the given country string is a valid ISO 3166-1 alpha-2 code.
func IsValidCountryCode(code string) bool {
	return isoCountryCodes[strings.ToUpper(strings.TrimSpace(code))]
}

// IsValidPostalCode validates postal codes based on numeric or alphanumeric rules and country context.
func IsValidPostalCode(code string, country string) bool {
	c := strings.ToUpper(strings.TrimSpace(country))
	cleanedCode := strings.TrimSpace(code)
	switch c {
	case "US":
		return postalCodeUS.MatchString(cleanedCode)
	case "FI":
		return postalCodeFI.MatchString(cleanedCode)
	case "DE":
		return postalCodeDE.MatchString(cleanedCode)
	default:
		return postalCodeGeneric.MatchString(cleanedCode)
	}
}

// IsValidPhone checks that telephone numbers match valid characters (+, digits, spaces, hyphens, parentheses) and standard digit length (5 to 15 digits).
func IsValidPhone(phone string) bool {
	cleanedPhone := strings.TrimSpace(phone)
	if !phoneFormat.MatchString(cleanedPhone) {
		return false
	}
	digits := 0
	for _, r := range cleanedPhone {
		if unicode.IsDigit(r) {
			digits++
		}
	}
	return digits >= 5 && digits <= 15
}
