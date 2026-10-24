package oauth

import (
	"encoding/json"
	"net/http"
	"net/url"
)

type registerRequest struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	GrantTypes              []string `json:"grant_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// Register implements RFC 7591 dynamic client registration.
func (s *Server) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_client_metadata"})
		return
	}
	if len(req.RedirectURIs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_redirect_uri"})
		return
	}
	for _, uri := range req.RedirectURIs {
		if !validRedirectURI(uri) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_redirect_uri"})
			return
		}
	}
	clientID, err := newSecret("client_")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}

	authMethod := req.TokenEndpointAuthMethod
	if authMethod == "" {
		authMethod = "client_secret_post" // default to confidential
	}
	grantTypes := req.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{"authorization_code", "refresh_token"}
	}

	var secretPlain, secretHash string
	if authMethod != "none" {
		secretPlain, err = newSecret("nutrits_cs_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
			return
		}
		secretHash = hashSecret(secretPlain)
	}

	c := Client{
		ID: clientID, SecretHash: secretHash, Name: req.ClientName,
		RedirectURIs: req.RedirectURIs, GrantTypes: grantTypes,
		TokenEndpointAuthMethod: authMethod,
	}
	if err := s.clientRepo.Create(r.Context(), c); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}

	resp := map[string]any{
		"client_id":                  clientID,
		"redirect_uris":              req.RedirectURIs,
		"grant_types":                grantTypes,
		"token_endpoint_auth_method": authMethod,
	}
	if secretPlain != "" {
		resp["client_secret"] = secretPlain
	}
	writeJSON(w, http.StatusCreated, resp)
}

// validRedirectURI reports whether uri is an acceptable OAuth redirect: an absolute
// https URL, or an http URL whose host is loopback (RFC 8252 native-app exception).
// Everything else — relative URLs, cleartext http to remote hosts, and dangerous
// schemes like javascript:/data: — is rejected.
func validRedirectURI(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		host := u.Hostname()
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	default:
		return false
	}
}
