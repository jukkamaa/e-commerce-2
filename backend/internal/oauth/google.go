// Package oauth provides clients and utilities to integrate with external OAuth2 identity providers like Google.
package oauth

import (
	"context"
	"encoding/json"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// GoogleOAuthClient wraps the official golang.org/x/oauth2 configurations and handles API calls to Google's identity servers.
// Principle: Decouples network communications and token exchanges from application database entities or JWT issuance.
type GoogleOAuthClient struct {
	config *oauth2.Config // The core OAuth2 client parameters (Client ID, Secret, redirect URL, scopes).
}

// NewGoogleOAuthClient initializes and returns a GoogleOAuthClient instance configured with the client credentials
// and scopes ("openid", "email", "profile") required to fetch user identity information.
func NewGoogleOAuthClient(
	clientID 		string,
	clientSecret	string,
	redirectURL		string,
) *GoogleOAuthClient {

	return &GoogleOAuthClient{
		config: &oauth2.Config{
			ClientID:		clientID,
			ClientSecret:	clientSecret,
			RedirectURL:	redirectURL,
			Scopes:			[]string{"openid", "email", "profile"},
			Endpoint:		google.Endpoint,
		},
	}
}

// AuthURL generates the Google OAuth2 consent page URL, embedding the provided state token.
// The state token is verified on callback to prevent Cross-Site Request Forgery (CSRF).
func (g *GoogleOAuthClient) AuthURL(state string) string {
	return g.config.AuthCodeURL(state, oauth2.AccessTypeOffline)
}

// ExchangeCode communicates with Google's token endpoint to trade a temporary authorization code for an OAuth2 Token.
func (g *GoogleOAuthClient) ExchangeCode(
	ctx context.Context,
	code string,
) (*oauth2.Token, error) {

	return g.config.Exchange(ctx, code)
}

// FetchUserInfo makes an authenticated HTTP GET request to Google's OpenID Connect userinfo endpoint
// (`https://openidconnect.googleapis.com/v1/userinfo`) using the exchanged OAuth2 token, decoding
// the returned JSON payload into a GoogleUserInfo struct.
func (g *GoogleOAuthClient ) FetchUserInfo(
	ctx context.Context,
	token *oauth2.Token,
) (*GoogleUserInfo, error) {

	client := g.config.Client(ctx, token)

	resp, err := client.Get("https://openidconnect.googleapis.com/v1/userinfo")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var info GoogleUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, err
	}

	return &info, nil
}

// GoogleUserInfo represents Google's standard OpenID Connect profile payload.
type GoogleUserInfo struct {
	Sub   string `json:"sub"`   // Unique stable subject identifier for the user in Google.
	Email string `json:"email"` // User's email address.
	Name  string `json:"name"`  // User's full display name.
}