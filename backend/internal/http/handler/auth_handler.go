// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"net/http" // Status codes.
	"strings"
	"time"     // Cookie expiry.

	"ecommerce/internal/config"  // For environment and cookie settings.
	"ecommerce/internal/service" // Auth service.
	"ecommerce/internal/util"    // Utility functions.

	"github.com/gin-gonic/gin" // Gin.
)

// AuthHandler maps incoming HTTP authentication-related requests (such as register,
// login, refresh, logout, password resets, email verification, and 2FA configuration)
// to the underlying AuthService and MailService interfaces.
// Principle: Present and validate inputs at the HTTP boundary, delegating core business logic to the service layer.
type AuthHandler struct {
	cfg     config.Config        // Injected runtime application configuration parameters.
	svc     *service.AuthService // Injected authentication business logic service.
	mailSvc service.MailService  // Injected mailing service client to dispatch verification/reset emails.
	cartSvc *service.CartService // Injected cart service to merge guest carts.
}

// NewAuthHandler acts as a constructor function to initialize a new AuthHandler with its configuration and service dependencies.
func NewAuthHandler(cfg config.Config, svc *service.AuthService, mailSvc service.MailService, cartSvc *service.CartService) *AuthHandler {
	return &AuthHandler{cfg: cfg, svc: svc, mailSvc: mailSvc, cartSvc: cartSvc}
}

// RegisterRequest holds the expected JSON payload for a user registration endpoint request.
type RegisterRequest struct {
	Email        string `json:"email"`        // User's email address.
	Password     string `json:"password"`     // User's chosen plain-text password.
	CaptchaToken string `json:"captchaToken"` // Frontend Google reCAPTCHA v3 response token for spam protection.
}

// LoginRequest holds the expected JSON payload for traditional email/password user authentication.
type LoginRequest struct {
	Email    string `json:"email"`    // Registered email address.
	Password string `json:"password"` // User's plain-text password.
}

// Register handles POST `/api/v1/auth/register`.
// It parses the JSON input body, validates parameters, verifies Google reCAPTCHA v3 anti-bot token,
// invokes AuthService.Register, asynchronously schedules a verification email, sets the Secure/HttpOnly
// refresh token cookie, and returns the authentication result (access token and identity parameters).
func (h *AuthHandler) Register(c *gin.Context) {

	var req RegisterRequest // Create request struct.

	if err := c.ShouldBindJSON(&req); err != nil { // Parse JSON body into struct.
		writeError(c, err)
		return
	}

	// Basic validation
	if req.Email == "" || req.Password == "" { // Ensure fields present
		writeError(c, service.ErrValidation)
		return
	}

	// CAPTCHA verification
	if err := util.VerifyReCAPTCHA(h.cfg.RecaptchaSecret, req.CaptchaToken); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "CAPTCHA verification failed: " + err.Error()})
		return
	}

	res, err := h.svc.Register(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		writeError(c, err)
		return
	}

	// Merge guest cart if cart_token cookie is present
	if cartToken, err := c.Cookie("cart_token"); err == nil && cartToken != "" {
		_ = h.cartSvc.MergeCart(c.Request.Context(), cartToken, res.UserID)
		h.clearCartTokenCookie(c)
	}

	// Dispatch verification email smoothly
	_ = h.svc.SendVerificationEmail(c.Request.Context(), res.UserID, req.Email, h.mailSvc)

	h.setRefreshCookie(c, res.RefreshToken) // Put refresh token into httpOnly cookie.

	// Return access token in JSON (frontend stores it in memory)
	c.JSON(http.StatusCreated, gin.H{
		"access_token": res.AccessToken,
		"user_id":      res.UserID,
		"role":         res.Role,
	})

}

// Login handles POST `/api/v1/auth/login`.
// It parses the JSON request body, validates user inputs, and delegates authentication to AuthService.Login.
// - If Multi-Factor Authentication (MFA/2FA) is active on the account, it yields an MFA_PENDING status along with
//   a transient verification ticket.
// - If MFA is disabled, it writes a secure HTTP cookie containing the refresh token and returns the initial JSON access token.
// Principle: Present and validate inputs at the HTTP boundary, delegating core business logic to the service layer.
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, err)
		return
	}

	if req.Email == "" || req.Password == "" {
		writeError(c, service.ErrValidation)
		return
	}

	res, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		writeError(c, err)
		return
	}

	if res.MFAPending {
		c.JSON(http.StatusOK, gin.H{
			"mfa_pending": true,
			"mfa_token":   res.MFAToken,
		})
		return
	}

	// Merge guest cart if cart_token cookie is present
	if cartToken, err := c.Cookie("cart_token"); err == nil && cartToken != "" {
		_ = h.cartSvc.MergeCart(c.Request.Context(), cartToken, res.UserID)
		h.clearCartTokenCookie(c)
	}

	setRefreshCookie(c, h.cfg, res.RefreshToken, 7*24*time.Hour)

	c.JSON(http.StatusOK, gin.H{
		"access_token": res.AccessToken,
		"user_id":      res.UserID,
		"role":         res.Role,
	})
}

// Refresh handles POST `/api/v1/auth/refresh`.
// It extracts the HttpOnly "refresh_token" cookie from the request headers, invokes AuthService.Refresh
// to validate client session validity and perform refresh token rotation, issues a replacement refresh token cookie,
// and returns the newly generated short-lived JSON access token.
// Principle: Rotating refresh tokens limits the replay-attack window for stolen cookies.
func (h *AuthHandler) Refresh(c *gin.Context) {
	refreshToken, err := c.Cookie("refresh_token") // Read httpOnly cookie.
	if err != nil || refreshToken == "" {
		writeError(c, service.ErrUnauthorized)
		return
	}

	res, err := h.svc.Refresh(c.Request.Context(), refreshToken) // Rotate refresh and create new access.
	if err != nil {
		writeError(c, service.ErrUnauthorized)
		return
	}

	setRefreshCookie(c, h.cfg, res.RefreshToken, 7*24*time.Hour) // Replace cookie with new refresh token.

	c.JSON(http.StatusOK, gin.H{
		"access_token": res.AccessToken,
		"user_id":      res.UserID,
		"role":         res.Role,
	})
}

// Logout handles POST `/api/v1/auth/logout`.
// It attempts to extract the client's current refresh token cookie and access token auth header.
// It revokes the refresh token in the database, blacklists the active access token until its expiration date,
// and instructs the client browser to delete the "refresh_token" cookie immediately.
func (h *AuthHandler) Logout(c *gin.Context) {
	refreshToken, _ := c.Cookie("refresh_token") // Try reading cookie (may be missing).
	if refreshToken != "" {                      // If present...
		_ = h.svc.Logout(c.Request.Context(), refreshToken) // Revoke token (ignore error for idempotency).
	}

	// Read Authorization header to blacklist access token on logout.
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
			_ = h.svc.BlacklistAccessToken(c.Request.Context(), parts[1])
		}
	}

	clearRefreshCookie(c, h.cfg) // Clear cookie in browser.
	c.JSON(http.StatusOK, gin.H{"status": "logged out"})
}

// Me handles GET `/api/v1/me`.
// This is a protected endpoint that parses user identity parameters set by JWTAuth middleware.
// It queries the database to return user profile configurations (e.g. email, role, and MFA state).
func (h *AuthHandler) Me(c *gin.Context) {
	userIDStr, ok := c.Get("user_id") // Get user id set by JWT middleware.
	if !ok {
		writeError(c, service.ErrUnauthorized)
		return
	}
	role, _ := c.Get("role") // Get role from JWT claims.

	user, err := h.svc.GetUser(c.Request.Context(), userIDStr.(string))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"id":   userIDStr, // Return user id.
			"role": role,      // Return role.
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":           user.ID,
		"email":        user.Email,
		"role":         user.Role,
		"totp_enabled": user.TOTPEnabled,
	})
}

// setRefreshCookie stores the refresh token string within an HTTP-only response cookie.
// Principle: Encapsulating cookie parameters inside a private handler method for registration flows.
func (h *AuthHandler) setRefreshCookie(c *gin.Context, token string) {
	isSecure := false           // In dev we usually run http, not https.
	if h.cfg.AppEnv == "prod" { // In production you should use HTTPS.
		isSecure = true // Secure cookie only over HTTPS.
	}

	// Set cookie expiration (match DB expiry roughly; DB is source of truth).
	exp := time.Now().Add(7 * 24 * time.Hour) // 7 days from now.

	c.SetCookie(
		"refresh_token",                // Cookie name.
		token,                          // Cookie value (raw refresh token).
		int(time.Until(exp).Seconds()), // MaxAge in seconds.
		"/",                            // Path.
		"",                             // Domain (empty = current domain).
		isSecure,                       // Secure flag.
		true,                           // HttpOnly flag.
	)
}

// clearRefreshCookie sets a negative cookie max-age to delete the "refresh_token" cookie.
func (h *AuthHandler) clearRefreshCookie(c *gin.Context) {
	c.SetCookie(
		"refresh_token",
		"",
		-1, // MaxAge -1 tells browser to delete cookie.
		"/",
		"",
		false,
		true,
	)
}

// ForgotPassword handles POST `/api/v1/auth/forgot-password`.
// It reads the user email, generates a cryptographically random password-reset token with a 15-minute validity window,
// saves the token details inside the database, and dispatches a password recovery hyperlink using MailService.
// Principle: Standardize the API response to avoid user enumeration vulnerability disclosures.
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	_ = h.svc.ForgotPassword(c.Request.Context(), req.Email, h.mailSvc)

	c.JSON(http.StatusOK, gin.H{"message": "If that email is valid, a reset link was sent."})
}

// ResetPassword handles POST `/api/v1/auth/reset-password`.
// It verifies the token sent in the payload. If the token is valid, active, and has not expired,
// it validates the password complexity strength requirements, hashes the new password using bcrypt,
// and saves the updated credentials to PostgreSQL, disabling the consumed reset token.
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or expired token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "password reset successfully"})
}

// VerifyEmail handles POST `/api/v1/auth/verify-email`.
// It checks the verification token payload and verifies the email verification token.
// If valid and matches the user identity, it toggles the `is_email_verified` status to true.
func (h *AuthHandler) VerifyEmail(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	err := h.svc.VerifyEmail(c.Request.Context(), req.Token)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or expired token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "email verified successfully"})
}

// MFAVerify handles POST `/api/v1/auth/mfa/verify`.
// It acts as the final step of the multi-factor authentication login flow.
// It parses the verification `mfa_token` (holding claims on which user is logging in) and a 6-digit TOTP `code`.
// If the TOTP verification code matches the decrypted secret stored in the database, it signs
// and returns a fresh JWT access token and refresh cookie to establish the session.
func (h *AuthHandler) MFAVerify(c *gin.Context) {
	var req struct {
		MFAToken string `json:"mfa_token" binding:"required"`
		Code     string `json:"code" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	res, err := h.svc.VerifyMFA(c.Request.Context(), req.MFAToken, req.Code)
	if err != nil {
		writeError(c, err)
		return
	}

	// Merge guest cart if cart_token cookie is present
	if cartToken, err := c.Cookie("cart_token"); err == nil && cartToken != "" {
		_ = h.cartSvc.MergeCart(c.Request.Context(), cartToken, res.UserID)
		h.clearCartTokenCookie(c)
	}

	setRefreshCookie(c, h.cfg, res.RefreshToken, 7*24*time.Hour)

	c.JSON(http.StatusOK, gin.H{
		"access_token": res.AccessToken,
		"user_id":      res.UserID,
		"role":         res.Role,
	})
}

// Setup2FA handles POST `/api/v1/users/2fa/setup`.
// This is a protected endpoint where users request a new TOTP configuration.
// It generates a new secret key, saves it in a pending state, and returns the raw secret
// and an `otpauth://` URI configuration string (which frontend renders as a QR Code).
func (h *AuthHandler) Setup2FA(c *gin.Context) {
	userIDStr, ok := c.Get("user_id")
	if !ok {
		writeError(c, service.ErrUnauthorized)
		return
	}

	user, err := h.svc.GetUser(c.Request.Context(), userIDStr.(string))
	if err != nil {
		writeError(c, err)
		return
	}

	secret, otpauthURL, err := h.svc.Setup2FA(c.Request.Context(), user.ID, user.Email)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"secret":      secret,
		"otpauth_url": otpauthURL,
	})
}

// Verify2FA handles POST `/api/v1/users/2fa/verify`.
// This is a protected endpoint where the user submits their first 6-digit verification code
// to activate Two-Factor Authentication. It verifies the code against the user's pending secret.
// If valid, the pending secret is confirmed and the `totp_enabled` flag is toggled to true.
func (h *AuthHandler) Verify2FA(c *gin.Context) {
	userIDStr, ok := c.Get("user_id")
	if !ok {
		writeError(c, service.ErrUnauthorized)
		return
	}

	var req struct {
		Code string `json:"code" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	err := h.svc.Confirm2FA(c.Request.Context(), userIDStr.(string), req.Code)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "2FA activated successfully"})
}

// Disable2FA handles POST `/api/v1/users/2fa/disable`.
// This is a protected endpoint where the user requests to disable Two-Factor Authentication.
// To prevent hijacking, it verifies the user's current account password. If the password is correct,
// the TOTP secret key is purged from the database, and the `totp_enabled` status is turned off.
func (h *AuthHandler) Disable2FA(c *gin.Context) {
	userIDStr, ok := c.Get("user_id")
	if !ok {
		writeError(c, service.ErrUnauthorized)
		return
	}

	var req struct {
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	err := h.svc.Disable2FA(c.Request.Context(), userIDStr.(string), req.Password)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "2FA disabled successfully"})
}

// clearCartTokenCookie deletes the "cart_token" cookie.
func (h *AuthHandler) clearCartTokenCookie(c *gin.Context) {
	c.SetSameSite(parseSameSite(h.cfg.CookieSameSite))
	c.SetCookie(
		"cart_token",
		"",
		-1,
		"/",
		"",
		h.cfg.CookieSecure,
		true,
	)
}
