// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"context" // Context for DB calls.
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"time" // Token expiry durations.

	"ecommerce/internal/config" // Config for JWT secrets.
	"ecommerce/internal/domain" // Domain User type.
	"ecommerce/internal/repo"   // Repo interfaces/sentinels.
	"ecommerce/internal/util"   // Password hashing + token utils.

	"github.com/golang-jwt/jwt/v5" // JWT creation & validation.
	"github.com/google/uuid"
)

// AuthService manages user authentication state, registration operations, session refresh cycles,
// token rotations, access token blacklisting on logout, email verification flows, and Two-Factor Authentication (MFA).
// Principle: Presenters handle serialization/validation; services enforce transactional business logic.
type AuthService struct {
	cfg    config.Config   // Application runtime settings (e.g. secret keys).
	users  *repo.UserRepo  // Injected database repository layer component for users.
	tokens *repo.TokenRepo // Injected database repository layer component for tokens.
}

// NewAuthService constructs and returns a new AuthService with injected dependencies.
func NewAuthService(cfg config.Config, users *repo.UserRepo, tokens *repo.TokenRepo) *AuthService {
	return &AuthService{cfg: cfg, users: users, tokens: tokens}
}

// AuthResult models authentication responses returned to the HTTP presentation layer.
type AuthResult struct {
	AccessToken  string // The issued JSON Web Token (JWT) used for resource authorization.
	RefreshToken string // The raw generated refresh token string stored in a client-side HttpOnly cookie.
	UserID       string // The unique identifier of the authenticated user (UUID).
	Role         string // The authorization role associated with the user profile.
	MFAPending   bool   // Boolean flag indicating that 2FA is active, requiring a code validation.
	MFAToken     string // Short-lived single-use ticket needed to submit the 2FA verification code.
}

// --- REGISTER ---

// Register registers a new user with the default role of "user".
// 1. It validates the email format and checks the password strength.
// 2. It hashes the plain-text password using bcrypt.
// 3. It writes the user record into the database, catching unique constraint errors if the email already exists.
// 4. It generates the initial session tokens (JWT + refresh token) to immediately log the user in.
func (s *AuthService) Register(ctx context.Context, email string, password string) (*AuthResult, error) {

	// Validate input early (fail fast to avoid hashing computation costs).
	if !util.IsValidEmail(email) || !util.IsValidPassword(password) {
		return nil, ErrValidation
	}

	// Hash password using bcrypt.
	pwHash, err := util.HashPassword(password)
	if err != nil {
		return nil, err
	}

	// Create user in DB with default role "user".
	userID, err := s.users.Create(ctx, email, &pwHash, "user")

	// If email already exists (unique violation), return ErrEmailAlreadyExists
	if err != nil {
		if repo.IsUniqueViolation(err) {
			return nil, ErrEmailAlreadyExists
		}
		return nil, err
	}

	// Issue tokens for immediate login after registration.
	return s.issueTokens(ctx, userID, "user")
}

// --- LOGIN ---

// Login verifies the user credentials and determines the authorization result.
// 1. It fetches the user record by email.
// 2. It verifies the credentials against the hashed password.
//    - For OAuth-only users who lack a password, it yields an invalid credentials error.
// 3. It checks if 2FA is active. If so, it returns an MFA-pending status with a temporary verification ticket.
// 4. If 2FA is off, it generates and returns standard authentication tokens.
func (s *AuthService) Login(ctx context.Context, email string, password string) (*AuthResult, error) {

	// Validate input format early.
	if !util.IsValidEmail(email) || password == "" {
		return nil, ErrValidation
	}

	u, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return nil, ErrInvalidCredentials // Prevent account enumeration by returning a generic error.
	}

	// If password_hash is nil, user might be OAuth-only (no password set).
	if u.PasswordHash == nil {
		return nil, ErrInvalidCredentials
	}

	// Verify password matches hash.
	if err := util.CheckPassword(*u.PasswordHash, password); err != nil {
		return nil, ErrInvalidCredentials
	}

	// Check 2FA status.
	if u.TOTPEnabled {
		mfaToken, err := s.newMFAPendingToken(u.ID)
		if err != nil {
			return nil, err
		}
		return &AuthResult{
			MFAPending: true,
			MFAToken:   mfaToken,
			UserID:     u.ID,
			Role:       u.Role,
		}, nil
	}

	// Issue tokens.
	return s.issueTokens(ctx, u.ID, u.Role)
}

// --- LOGOUT ---

// Logout invalidates the client session.
// It hashes the provided raw refresh token, finds its database record, and marks it as revoked.
func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	hash := util.HashToken(rawRefreshToken) // Hash raw token to locate DB record.

	id, _, _, err := s.tokens.FindActiveByHash(ctx, hash)
	if err != nil {
		return err
	}

	return s.tokens.Revoke(ctx, id) // Mark as revoked.
}

// newAccessJWT builds, signs, and issues a JSON Web Token (JWT) with HS256.
// It embeds standard claims (`sub` = userID, `iat`, `exp` = 30 minutes, and `jti` = UUID)
// and custom claims (`role`).
func (s *AuthService) newAccessJWT(userID string, role string) (string, error) {

	now := time.Now()
	jti := uuid.New().String()

	claims := jwt.MapClaims{
		"sub":  userID,
		"role": role,                             // Custom claim for RBAC.
		"iat":  now.Unix(),                       // Issued at.
		"exp":  now.Add(30 * time.Minute).Unix(), // Expires in 30 minutes.
		"jti":  jti,                              // Unique identifier for revocation.
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTAccessSecret))
}

// issueTokensWithRefreshID creates the access token and a new refresh token,
// hashes the refresh token, and saves it to PostgreSQL.
// It returns both the AuthResult and the database row ID of the newly created refresh token.
func (s *AuthService) issueTokensWithRefreshID(ctx context.Context, userID string, role string) (*AuthResult, string, error) {
	accessToken, err := s.newAccessJWT(userID, role)
	if err != nil {
		return nil, "", err
	}

	rawRefresh, err := util.NewRefreshToken()
	if err != nil {
		return nil, "", err
	}

	refreshHash := util.HashToken(rawRefresh)
	expiresAt := time.Now().Add(7 * 24 * time.Hour) // Refresh token valid for 7 days.

	newRefreshRowID, err := s.tokens.Create(ctx, userID, refreshHash, expiresAt, nil)
	if err != nil {
		return nil, "", err
	}

	return &AuthResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		UserID:       userID,
		Role:         role,
	}, newRefreshRowID, nil
}

// issueTokens is a convenience helper function to issue JWT and refresh tokens.
func (s *AuthService) issueTokens(ctx context.Context, userID string, role string) (*AuthResult, error) {
	res, _, err := s.issueTokensWithRefreshID(ctx, userID, role)
	return res, err
}

// Refresh handles token rotation to issue a fresh access and refresh token.
// 1. It searches the database for a token matching the old refresh token hash.
// 2. REUSE DETECTION: If the old token is already marked as revoked, it indicates token theft or hijacking.
//    As a security precaution, it revokes ALL sessions for the target user immediately and returns unauthorized.
// 3. It validates token expiry.
// 4. It issues a new pair of access and refresh tokens, revoking the old refresh token and linking it to the new one.
// Principle: Automatic refresh token rotation prevents replay attacks and limits the hijack window.
func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (*AuthResult, error) {

	if rawRefreshToken == "" {
		return nil, ErrUnauthorized
	}

	// 1. Find token by hash (including revoked ones)
	oldHash := util.HashToken(rawRefreshToken)
	tokenRecord, err := s.tokens.FindByHash(ctx, oldHash)
	if err != nil {
		return nil, ErrUnauthorized // Token not found.
	}

	// 2. REUSE DETECTION: If token is already revoked, it is a security incident.
	if tokenRecord.RevokedAt != nil {
		log.Printf("SECURITY ALERT: Reuse detected for token %s (User ID: %s). Possible session hijacking. Revoking all user sessions.", oldHash, tokenRecord.UserID)
		// Revoke ALL sessions for this user.
		if err := s.tokens.RevokeAllForUser(ctx, tokenRecord.UserID); err != nil {
			log.Printf("SECURITY ERROR: Failed to revoke all sessions for user %s during reuse detection: %v", tokenRecord.UserID, err)
		}

		return nil, ErrUnauthorized
	}

	// 3. Check expiration
	if time.Now().After(tokenRecord.ExpiresAt) {
		return nil, ErrUnauthorized
	}

	// 4. Get User details.
	u, err := s.users.GetByID(ctx, tokenRecord.UserID)
	if err != nil {
		return nil, err
	}

	// 5. Issue new tokens.
	res, newID, err := s.issueTokensWithRefreshID(ctx, u.ID, u.Role)
	if err != nil {
		return nil, err
	}

	// 6. Rotate: Revoke old token and link to new one
	if err := s.tokens.RevokeAndRotate(ctx, tokenRecord.ID, newID); err != nil {
		return nil, err
	}

	return res, nil
}

// GetUser retrieves a user's details by their UUID.
func (s *AuthService) GetUser(ctx context.Context, id string) (*domain.User, error) {
	return s.users.GetByID(ctx, id)
}

// --- EMAIL FLOWS ---

// ForgotPassword generates a secure password-reset token, hashes it, stores it,
// and sends a recovery email to the user.
func (s *AuthService) ForgotPassword(ctx context.Context, email string, mailService MailService) error {
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return nil // Return nil silently to avoid revealing that the email exists in the database.
	}

	b := make([]byte, 32)
	_, err = rand.Read(b)
	if err != nil {
		return err
	}
	rawToken := hex.EncodeToString(b)
	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])
	expiresAt := time.Now().Add(15 * time.Minute) // Link is valid for 15 minutes.

	err = s.users.StorePasswordResetToken(ctx, user.ID, tokenHash, expiresAt)
	if err != nil {
		return err
	}

	return mailService.SendPasswordResetEmail(email, rawToken)
}

// ResetPassword validates a password reset token and updates the user's password.
// It hashes the new password with bcrypt and purges the consumed reset token in a transaction.
func (s *AuthService) ResetPassword(ctx context.Context, token, newPassword string) error {
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	userID, err := s.users.GetUserIDByResetToken(ctx, tokenHash)
	if err != nil {
		return fmt.Errorf("invalid or expired token")
	}

	pwHash, err := util.HashPassword(newPassword)
	if err != nil {
		return err
	}

	return s.users.UpdatePassword(ctx, userID, pwHash)
}

// SendVerificationEmail generates a verification token, stores its hash,
// and sends an email containing the raw token link.
func (s *AuthService) SendVerificationEmail(ctx context.Context, userID, email string, mailService MailService) error {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return err
	}
	rawToken := hex.EncodeToString(b)
	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	expiresAt := time.Now().Add(24 * time.Hour) // Verification link is valid for 24 hours.
	err = s.users.StoreEmailVerificationToken(ctx, userID, tokenHash, expiresAt)
	if err != nil {
		return err
	}

	return mailService.SendVerificationEmail(email, rawToken)
}

// VerifyEmail marks a user's email as verified if the token hash matches a valid record.
func (s *AuthService) VerifyEmail(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	return s.users.VerifyEmail(ctx, tokenHash)
}

// BlacklistAccessToken parses a valid access token and adds its JTI claim to the revocation list.
// This prevents immediate reuse of a logged-out access token before its naturally scheduled expiration time.
func (s *AuthService) BlacklistAccessToken(ctx context.Context, tokenStr string) error {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return []byte(s.cfg.JWTAccessSecret), nil
	})
	if err != nil || token == nil || !token.Valid {
		return nil
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil
	}

	jti, _ := claims["jti"].(string)
	expVal, _ := claims["exp"].(float64)
	if jti == "" || expVal == 0 {
		return nil
	}

	expiresAt := time.Unix(int64(expVal), 0)
	if time.Now().After(expiresAt) {
		return nil
	}

	return s.tokens.BlacklistAccessToken(ctx, jti, expiresAt)
}

// newMFAPendingToken builds and signs a short-lived, 5-minute JWT indicating that 2FA verification is pending.
func (s *AuthService) newMFAPendingToken(userID string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":         userID,
		"mfa_pending": true,
		"iat":         now.Unix(),
		"exp":         now.Add(5 * time.Minute).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTAccessSecret))
}

// getTOTPEncryptionKey retrieves or derives the 256-bit AES encryption key used to protect TOTP secrets.
func (s *AuthService) getTOTPEncryptionKey() []byte {
	keyStr := s.cfg.TOTPEncryptionKey
	if keyStr == "" {
		hash := sha256.Sum256([]byte(s.cfg.JWTAccessSecret))
		return hash[:]
	}
	hash := sha256.Sum256([]byte(keyStr))
	return hash[:]
}

// VerifyMFA completes the login flow by validating a short-lived MFA pending token and the user's submitted TOTP code.
// It decrypts the user's TOTP secret and checks if the code is valid for the current time window.
func (s *AuthService) VerifyMFA(ctx context.Context, mfaToken string, code string) (*AuthResult, error) {
	token, err := jwt.Parse(mfaToken, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return []byte(s.cfg.JWTAccessSecret), nil
	})
	if err != nil || token == nil || !token.Valid {
		return nil, ErrUnauthorized
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrUnauthorized
	}

	mfaPending, _ := claims["mfa_pending"].(bool)
	userID, _ := claims["sub"].(string)
	if !mfaPending || userID == "" {
		return nil, ErrUnauthorized
	}

	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	encryptedSecret, enabled, err := s.users.GetTOTPState(ctx, userID)
	if err != nil {
		return nil, err
	}

	if !enabled || encryptedSecret == nil {
		return nil, ErrUnauthorized
	}

	secret, err := util.Decrypt(*encryptedSecret, s.getTOTPEncryptionKey())
	if err != nil {
		return nil, err
	}

	if !util.VerifyTOTPCode(secret, code) {
		return nil, ErrInvalidCredentials
	}

	return s.issueTokens(ctx, u.ID, u.Role)
}

// Setup2FA generates a new random TOTP secret key for the user, encrypts it,
// and returns both the plain-text secret and the structured configuration URI (`otpauth://`).
func (s *AuthService) Setup2FA(ctx context.Context, userID string, userEmail string) (string, string, error) {
	secret, err := util.GenerateTOTPSecret()
	if err != nil {
		return "", "", err
	}

	encryptedSecret, err := util.Encrypt(secret, s.getTOTPEncryptionKey())
	if err != nil {
		return "", "", err
	}

	err = s.users.UpdateTOTPSecret(ctx, userID, &encryptedSecret)
	if err != nil {
		return "", "", err
	}

	otpauthURL := fmt.Sprintf("otpauth://totp/I-Love-Shopping:%s?secret=%s&issuer=I-Love-Shopping", userEmail, secret)
	return secret, otpauthURL, nil
}

// Confirm2FA activates a user's pending 2FA configuration if they successfully submit
// a matching 6-digit verification code. If valid, `totp_enabled` is set to true.
func (s *AuthService) Confirm2FA(ctx context.Context, userID string, code string) error {
	encryptedSecret, _, err := s.users.GetTOTPState(ctx, userID)
	if err != nil {
		return err
	}

	if encryptedSecret == nil {
		return fmt.Errorf("2FA setup not initialized")
	}

	secret, err := util.Decrypt(*encryptedSecret, s.getTOTPEncryptionKey())
	if err != nil {
		return err
	}

	if !util.VerifyTOTPCode(secret, code) {
		return fmt.Errorf("invalid verification code")
	}

	return s.users.UpdateTOTPEnabled(ctx, userID, true)
}

// Disable2FA disables 2FA on a user's account.
// It verifies the user's password before purging the TOTP secret key and setting `totp_enabled` to false.
func (s *AuthService) Disable2FA(ctx context.Context, userID string, password string) error {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	// Fetch user by email to compare password_hash.
	userWithHash, err := s.users.GetByEmail(ctx, u.Email)
	if err != nil {
		return err
	}

	if userWithHash.PasswordHash == nil {
		return ErrInvalidCredentials
	}

	if err := util.CheckPassword(*userWithHash.PasswordHash, password); err != nil {
		return ErrInvalidCredentials
	}

	err = s.users.UpdateTOTPSecret(ctx, userID, nil)
	if err != nil {
		return err
	}

	return s.users.UpdateTOTPEnabled(ctx, userID, false)
}
