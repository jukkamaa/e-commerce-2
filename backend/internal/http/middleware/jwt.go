// Package middleware defines custom HTTP server middlewares to intercepts and decorate HTTP requests
// with tracing, logging, metrics, CORS, and authentication details.
package middleware

import (
	"net/http" // Status codes.
	"strings"  // Header parsing.

	"ecommerce/internal/config" // JWT secret.
	"ecommerce/internal/repo"

	"github.com/gin-gonic/gin" // Gin middleware.
	"github.com/golang-jwt/jwt/v5" // JWT parsing.
)

// JWTAuth returns a Gin HandlerFunc middleware that guards endpoints requiring user authentication.
// 1. It extracts the raw JWT token from the `Authorization: Bearer <token>` HTTP header.
// 2. It parses the token and verifies its signature against the JWTAccessSecret key.
//    - It strictly enforces the HMAC-SHA256 (HS256) signing algorithm to protect against algorithm confusion attacks.
// 3. It parses standard and custom claims, checking if the token identifier (jti) is blacklisted in TokenRepo (revocation verification).
// 4. It extracts user identity (`sub`) and role (`role`) details from the claims, setting them in the Gin context.
// Principle: Verifying authentication credentials centrally at the middleware layer prevents unauthorized endpoint access.
func JWTAuth(cfg config.Config, tokenRepo *repo.TokenRepo) gin.HandlerFunc {

	return func(c *gin.Context) {

		auth := c.GetHeader("Authorization") // Read Authorization header

		if auth == "" { // If missing..
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing Authorization header"})	
			c.Abort() // Stop request pipeline.
			return
		}

		parts := strings.SplitN(auth, " ", 2) // Split into ["Bearer", "<token>"].

		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" { // Validate format.
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid Authorization format"})
			c.Abort()
			return
		}

		rawToken := parts[1] // Extract token string.

		// Parse token with secret and verify signing method.
		token, err := jwt.Parse(rawToken, func(t *jwt.Token) (any, error) {

			// Ensure token uses HS256 to prevent algorithm confusion attacks.
			if t.Method.Alg() != jwt. SigningMethodHS256.Alg() {
				return nil, jwt.ErrTokenSignatureInvalid
			}
			return []byte(cfg.JWTAccessSecret), nil // Provide secret for signature verification.
		})

		if err != nil || token == nil || !token.Valid { // If parse fails or invalid...
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims) // Extract claims as map.
		if !ok { // If claims not in expected format...
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token claims"})
			c.Abort()
			return
		}

		// Check if access token is blacklisted.
		jti, _ := claims["jti"].(string)
		if jti != "" {
			blacklisted, err := tokenRepo.IsAccessTokenBlacklisted(c.Request.Context(), jti)
			if err != nil || blacklisted {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "token has been revoked"})
				c.Abort()
				return
			}
		}

		// Exract subject (user id).
		sub, _ := claims["sub"].(string) 	// Read "sub" claim,
		role, _ :=claims["role"].(string) 	// Read "role" claim.

		if sub == "" { // If missing user id...
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token missing sub"})
			c.Abort()
			return
		}

		// Store values to Gin context for handlers.
		c.Set("user_id", sub)	// Save user id.
		c.Set("role", role)		// Save role.

		c.Next()	// Continue to next handler.
	}
}