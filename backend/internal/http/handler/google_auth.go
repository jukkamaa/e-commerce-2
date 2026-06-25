// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"log"
	"net/http"
	"time"

	"ecommerce/internal/config"
	"ecommerce/internal/oauth"
	"ecommerce/internal/service"
	"ecommerce/internal/util"

	"github.com/gin-gonic/gin"
)

// GoogleAuthHandler coordinates the Google OAuth2 web authorization flow.
// It generates state tokens for security, redirects users to Google's sign-in consent screen,
// handles the authorization code callback, exchanges the code for user profiles, and logs users in.
type GoogleAuthHandler struct {
	cfg     config.Config            // Application environment configuration.
	oauth   *oauth.GoogleOAuthClient // Injected client wrapper that executes Google API requests.
	service *service.OAuthService    // Service layer responsible for OAuth account mappings.
	cartSvc *service.CartService     // Injected cart service to merge guest carts.
}

// NewGoogleAuthHandler constructs a new GoogleAuthHandler.
func NewGoogleAuthHandler(
	cfg config.Config,
	oauth *oauth.GoogleOAuthClient,
	service *service.OAuthService,
	cartSvc *service.CartService,
) *GoogleAuthHandler {
	return &GoogleAuthHandler{cfg: cfg, oauth: oauth, service: service, cartSvc: cartSvc}
}

// Start initiates the Google OAuth2 flow by generating a secure, cryptographically random `state` token,
// saving it in a short-lived browser cookie (`oauth_state`), and redirecting the client to Google's consent screen.
// Principle: Storing a secure state token in a cookie and checking it during callback prevents Cross-Site Request Forgery (CSRF).
func (h *GoogleAuthHandler) Start(c *gin.Context) {
	state, err := util.GenerateState()
	if err != nil {
		writeError(c, err)
		return
	}

	// store state in short-lived cookie (valid for 5 minutes)
	c.SetSameSite(parseSameSite(h.cfg.CookieSameSite))
	c.SetCookie(
		"oauth_state",
		state,
		300, // 5 minutes max-age
		"/",
		"",
		h.cfg.CookieSecure,
		true, // HttpOnly to prevent script extraction
	)

	c.Redirect(http.StatusFound, h.oauth.AuthURL(state))
}

// Callback processes the Google OAuth2 callback. It retrieves the temporary `code` and `state` parameters from Google.
// 1. It compares the returned state with the state stored in the client's `oauth_state` cookie.
//    (In development mode, mismatches log a warning instead of failing to ease local HTTP-only setup).
// 2. It contacts Google's API to exchange the authorization code for an OAuth2 token.
// 3. It fetches the user's email, name, and subject identifier from Google using the token.
// 4. It logs the user in (or registers a new user mapped to this Google subject ID).
// 5. It writes a secure HttpOnly refresh token cookie to the client and redirects back to the frontend application page.
func (h *GoogleAuthHandler) Callback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	storedState, err := c.Cookie("oauth_state")
	if err != nil || state != storedState {
		if h.cfg.AppEnv == "dev" {
			log.Printf("Callback warning: state mismatch or missing cookie in dev mode. storedState=%q, state=%q, err=%v. Bypassing check for dev convenience over HTTP.", storedState, state, err)
		} else {
			log.Printf("Callback error: state mismatch or missing cookie. storedState=%q, state=%q, err=%v", storedState, state, err)
			writeError(c, service.ErrUnauthorized)
			return
		}
	}

	// exchange code -> google token
	token, err := h.oauth.ExchangeCode(c.Request.Context(), code)
	if err != nil {
		log.Printf("Callback error: ExchangeCode failed: %v", err)
		writeError(c, err)
		return
	}

	info, err := h.oauth.FetchUserInfo(c.Request.Context(), token)
	if err != nil {
		log.Printf("Callback error: FetchUserInfo failed: %v", err)
		writeError(c, err)
		return
	}

	// delegate user handling to service layer (updates or inserts users mapping)
	res, err := h.service.LoginWithGoogle(
		c.Request.Context(),
		info.Sub,
		info.Email,
		info.Name,
	)
	if err != nil {
		log.Printf("Callback error: LoginWithGoogle failed: %v", err)
		writeError(c, err)
		return
	}

	// Merge guest cart if cart_token cookie is present
	if cartToken, err := c.Cookie("cart_token"); err == nil && cartToken != "" {
		_ = h.cartSvc.MergeCart(c.Request.Context(), cartToken, res.UserID)
		h.clearCartTokenCookie(c)
	}

	// Write refresh token cookie valid for 7 days
	setRefreshCookie(c, h.cfg, res.RefreshToken, 7*24*time.Hour)

	// redirect to frontend application callback page with short-lived access token query param
	c.Redirect(
		http.StatusFound,
		h.cfg.WebOrigin+"/auth/callback?access_token="+res.AccessToken,
	)
	log.Printf("Redirecting to: %s", h.cfg.WebOrigin+"/auth/callback?access_token="+res.AccessToken)

}

// clearCartTokenCookie deletes the "cart_token" cookie.
func (h *GoogleAuthHandler) clearCartTokenCookie(c *gin.Context) {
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
