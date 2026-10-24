package oauth

import (
	"errors"
	"time"
)

// ErrBadCredentials is returned by a PasswordVerifier when email/password is wrong.
var ErrBadCredentials = errors.New("invalid credentials")

// Scope is the single scope this AS issues, covering the log_meal tool.
const Scope = "meals:write"

const (
	accessTokenTTL  = time.Hour
	refreshTokenTTL = 30 * 24 * time.Hour
	authCodeTTL     = 60 * time.Second
)

// Client is a registered OAuth client (dynamically registered by claude.ai).
type Client struct {
	ID                      string
	SecretHash              string // empty for public clients
	Name                    string
	RedirectURIs            []string
	GrantTypes              []string
	TokenEndpointAuthMethod string
	CreatedAt               time.Time
}

// IsConfidential reports whether the client was issued a secret.
func (c Client) IsConfidential() bool { return c.SecretHash != "" }

// AllowsRedirect reports whether uri exactly matches a registered redirect URI.
func (c Client) AllowsRedirect(uri string) bool {
	for _, r := range c.RedirectURIs {
		if r == uri {
			return true
		}
	}
	return false
}

// AuthCode is the short-lived authorization-code record (stored in DynamoDB).
type AuthCode struct {
	ClientID            string `json:"client_id"`
	UserID              int    `json:"user_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Scope               string `json:"scope"`
}

// IssuedTokens is the result of minting a grant.
type IssuedTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int // seconds
	Scope        string
}
