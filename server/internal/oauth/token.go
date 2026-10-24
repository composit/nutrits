package oauth

import (
	"net/http"
	"time"
)

func tokenError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

// Token implements the OAuth token endpoint for authorization_code and refresh_token.
func (s *Server) Token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	client, ok := s.authenticateClient(r)
	if !ok {
		tokenError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.grantAuthorizationCode(w, r, client)
	case "refresh_token":
		s.grantRefreshToken(w, r, client)
	default:
		tokenError(w, http.StatusBadRequest, "unsupported_grant_type")
	}
}

// authenticateClient resolves the client and, for confidential clients, checks the secret.
func (s *Server) authenticateClient(r *http.Request) (Client, bool) {
	clientID := r.PostForm.Get("client_id")
	secret := r.PostForm.Get("client_secret")
	if u, p, hasBasic := r.BasicAuth(); hasBasic {
		clientID, secret = u, p
	}
	c, err := s.clientRepo.Get(r.Context(), clientID)
	if err != nil {
		return Client{}, false
	}
	if c.IsConfidential() && hashSecret(secret) != c.SecretHash {
		return Client{}, false
	}
	return c, true
}

func (s *Server) grantAuthorizationCode(w http.ResponseWriter, r *http.Request, client Client) {
	code := r.PostForm.Get("code")
	ac, ok, err := s.codeRepo.Take(r.Context(), hashSecret(code))
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if !ok || ac.ClientID != client.ID ||
		ac.RedirectURI != r.PostForm.Get("redirect_uri") ||
		!VerifyS256(r.PostForm.Get("code_verifier"), ac.CodeChallenge) {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	s.issue(w, r, ac.UserID, client.ID, ac.Scope)
}

func (s *Server) grantRefreshToken(w http.ResponseWriter, r *http.Request, client Client) {
	g, err := s.grantRepo.TakeRefresh(r.Context(), hashSecret(r.PostForm.Get("refresh_token")))
	if err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	if g.ClientID != client.ID {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	s.issue(w, r, g.UserID, client.ID, g.Scope)
}

// issue mints and persists a fresh access+refresh grant and writes the token response.
func (s *Server) issue(w http.ResponseWriter, r *http.Request, userID int, clientID, scope string) {
	access, err := newSecret("nutrits_at_")
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	refresh, err := newSecret("nutrits_rt_")
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	now := time.Now()
	err = s.grantRepo.Create(r.Context(), GrantInput{
		UserID: userID, ClientID: clientID, Scope: scope,
		AccessTokenHash: hashSecret(access), RefreshTokenHash: hashSecret(refresh),
		AccessExpiresAt: now.Add(accessTokenTTL), RefreshExpiresAt: now.Add(refreshTokenTTL),
	})
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessTokenTTL.Seconds()),
		"refresh_token": refresh,
		"scope":         scope,
	})
}
