package tests

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestJWT_TokenHandling(t *testing.T) {
	secret := "my_test_jwt_access_secret_12345"
	userID := uuid.New().String()
	role := "user"

	// 1. Test JWT Generation & Successful Validation
	now := time.Now()
	jti := uuid.New().String()
	claims := jwt.MapClaims{
		"sub":  userID,
		"role": role,
		"iat":  now.Unix(),
		"exp":  now.Add(15 * time.Minute).Unix(),
		"jti":  jti,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("Failed to sign token: %v", err)
	}

	// Parse and validate the token
	parsedToken, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return []byte(secret), nil
	})

	if err != nil {
		t.Fatalf("Expected token to be valid, got error: %v", err)
	}

	if parsedToken == nil || !parsedToken.Valid {
		t.Fatalf("Expected parsed token to be valid")
	}

	parsedClaims, ok := parsedToken.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("Expected claims to be jwt.MapClaims")
	}

	if parsedClaims["sub"] != userID {
		t.Errorf("Expected sub claim to be %s, got %v", userID, parsedClaims["sub"])
	}

	if parsedClaims["role"] != role {
		t.Errorf("Expected role claim to be %s, got %v", role, parsedClaims["role"])
	}

	if parsedClaims["jti"] != jti {
		t.Errorf("Expected jti claim to be %s, got %v", jti, parsedClaims["jti"])
	}

	// 2. Test JWT Expiration
	expiredClaims := jwt.MapClaims{
		"sub":  userID,
		"role": role,
		"iat":  now.Add(-30 * time.Minute).Unix(),
		"exp":  now.Add(-15 * time.Minute).Unix(),
		"jti":  jti,
	}

	expiredToken := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims)
	expiredTokenStr, err := expiredToken.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("Failed to sign expired token: %v", err)
	}

	_, err = jwt.Parse(expiredTokenStr, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})

	if err == nil {
		t.Errorf("Expected parse error for expired token, but got none")
	}

	// 3. Test Invalid Signature (Different secret)
	wrongSecret := "wrong_jwt_secret_99999"
	wrongToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	wrongTokenStr, err := wrongToken.SignedString([]byte(wrongSecret))
	if err != nil {
		t.Fatalf("Failed to sign token with wrong secret: %v", err)
	}

	_, err = jwt.Parse(wrongTokenStr, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})

	if err == nil {
		t.Errorf("Expected signature verification to fail, but got no error")
	}
}
