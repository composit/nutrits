package oauth

import (
	"net/http"
	"net/url"
)

// authParams are the OAuth request parameters shared by GET and POST.
type authParams struct {
	clientID            string
	redirectURI         string
	responseType        string
	state               string
	codeChallenge       string
	codeChallengeMethod string
	scope               string
}

func parseAuthParams(get func(string) string) authParams {
	return authParams{
		clientID:            get("client_id"),
		redirectURI:         get("redirect_uri"),
		responseType:        get("response_type"),
		state:               get("state"),
		codeChallenge:       get("code_challenge"),
		codeChallengeMethod: get("code_challenge_method"),
		scope:               get("scope"),
	}
}

// validateAuthRequest checks the client, redirect URI, and PKCE method. It returns
// the client and an empty string on success, or a human-readable error message.
func (s *Server) validateAuthRequest(r *http.Request, p authParams) (Client, string) {
	c, err := s.clientRepo.Get(r.Context(), p.clientID)
	if err != nil {
		return Client{}, "Unknown client."
	}
	if !c.AllowsRedirect(p.redirectURI) {
		return Client{}, "Invalid redirect URI."
	}
	if p.codeChallenge == "" || p.codeChallengeMethod != "S256" {
		return Client{}, "PKCE with S256 is required."
	}
	return c, ""
}

// AuthorizeGET renders the login + consent page.
func (s *Server) AuthorizeGET(w http.ResponseWriter, r *http.Request) {
	p := parseAuthParams(r.URL.Query().Get)
	c, msg := s.validateAuthRequest(r, p)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	renderConsent(w, http.StatusOK, authorizeView{
		ClientName: clientLabel(c), Scope: Scope,
		ClientID: p.clientID, RedirectURI: p.redirectURI, State: p.state,
		CodeChallenge: p.codeChallenge, CodeChallengeMethod: p.codeChallengeMethod, RequestedScope: p.scope,
	})
}

// AuthorizePOST verifies the password, mints an authorization code, and redirects.
func (s *Server) AuthorizePOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	p := parseAuthParams(r.PostForm.Get)
	c, msg := s.validateAuthRequest(r, p)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	userID, err := s.passwords.VerifyPassword(r.Context(), r.PostForm.Get("email"), r.PostForm.Get("password"))
	if err != nil {
		renderConsent(w, http.StatusUnauthorized, authorizeView{
			ClientName: clientLabel(c), Scope: Scope, Error: "Invalid email or password.",
			ClientID: p.clientID, RedirectURI: p.redirectURI, State: p.state,
			CodeChallenge: p.codeChallenge, CodeChallengeMethod: p.codeChallengeMethod, RequestedScope: p.scope,
		})
		return
	}

	code, err := newSecret("code_")
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	err = s.codeRepo.Put(r.Context(), hashSecret(code), AuthCode{
		ClientID: p.clientID, UserID: userID, RedirectURI: p.redirectURI,
		CodeChallenge: p.codeChallenge, CodeChallengeMethod: p.codeChallengeMethod, Scope: Scope,
	})
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	redir, err := url.Parse(p.redirectURI)
	if err != nil {
		http.Error(w, "bad redirect", http.StatusBadRequest)
		return
	}
	q := redir.Query()
	q.Set("code", code)
	if p.state != "" {
		q.Set("state", p.state)
	}
	redir.RawQuery = q.Encode()
	http.Redirect(w, r, redir.String(), http.StatusFound)
}

func clientLabel(c Client) string {
	if c.Name != "" {
		return c.Name
	}
	return "An application"
}
