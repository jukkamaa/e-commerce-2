// Package handler defines HTTP presentation layer logic for handling requests, binding data,
// and returning standardized responses for various APIs like catalog, authentication, and OAuth.
package handler

import (
	"net/http"
	"time"

	"ecommerce/internal/config"
	"github.com/gin-gonic/gin"
)

// setRefreshCookie configures and sets the "refresh_token" HTTP cookie on the client browser.
// It applies security options based on config: HttpOnly is set to true to prevent access by client-side JS (XSS defense),
// Secure matches cfg.CookieSecure (restricts cookie to HTTPS), SameSite policy prevents Cross-Site Request Forgery (CSRF).
func setRefreshCookie(c *gin.Context, cfg config.Config, token string, maxAge time.Duration) {

	c.SetSameSite(parseSameSite(cfg.CookieSameSite))

	c.SetCookie(
		"refresh_token",		// name
		token,					// value
		int(maxAge.Seconds()),	// maxAge in seconds
		"/",					// path
		"",						// domain (empty = current host)
		cfg.CookieSecure,		// secure (HTTPS only if true)
		true,					// httpOnly (prevents JS cookie theft)
	)
}

// clearRefreshCookie deletes the "refresh_token" cookie from the client browser.
// It sets a blank token value and a negative max-age (-1), prompting the browser to remove the cookie immediately.
func clearRefreshCookie(c *gin.Context, cfg config.Config) {

	c.SetSameSite(parseSameSite(cfg.CookieSameSite))

	c.SetCookie(
		"refresh_token",		// name
		"",						// value
		-1,						// maxAge. negative = delete immediately
		"/",					// path
		"",						// domain (empty = current host)
		cfg.CookieSecure,		// secure
		true,					// httpOnly
	)
}

// parseSameSite maps a string configuration option to its corresponding net/http.SameSite enum value.
// It supports "none", "strict", and defaults to SameSiteLaxMode (standard safe default for external OAuth redirections).
func parseSameSite(v string) http.SameSite{

	switch v {
		case "none":
			return http.SameSiteNoneMode
		case "strict":
			return http.SameSiteStrictMode
		default:
			return http.SameSiteLaxMode
	}
}