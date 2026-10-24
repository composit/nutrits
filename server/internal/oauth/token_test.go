package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type fakeGrantStore struct{ created *GrantInput }

func (f *fakeGrantStore) Create(_ context.Context, in GrantInput) error { f.created = &in; return nil }
func (f *fakeGrantStore) ResolveAccess(_ context.Context, _ string) (int, error) {
	return 0, ErrGrantNotFound
}
func (f *fakeGrantStore) TakeRefresh(_ context.Context, _ string) (Grant, error) {
	return Grant{UserID: 7, ClientID: "cli", Scope: Scope}, nil
}

func tokenServer(codes *fakeCodeStore, grants *fakeGrantStore) *Server {
	fcs := &fakeClientStore{}
	_ = fcs.Create(context.Background(), Client{ID: "cli", RedirectURIs: []string{"https://claude.ai/cb"}, TokenEndpointAuthMethod: "none"})
	return &Server{clientRepo: fcs, codeRepo: codes, grantRepo: grants, cfg: Config{Issuer: "https://x/prod"}}
}

func TestTokenAuthorizationCodeFlow(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	codes := &fakeCodeStore{put: &AuthCode{
		ClientID: "cli", UserID: 7, RedirectURI: "https://claude.ai/cb",
		CodeChallenge: challengeFor(verifier), CodeChallengeMethod: "S256", Scope: Scope,
	}}
	grants := &fakeGrantStore{}
	s := tokenServer(codes, grants)

	form := url.Values{"grant_type": {"authorization_code"}, "code": {"anything"},
		"redirect_uri": {"https://claude.ai/cb"}, "client_id": {"cli"}, "code_verifier": {verifier}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Token(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["access_token"] == "" || resp["refresh_token"] == "" || resp["token_type"] != "Bearer" {
		t.Fatalf("bad token response: %v", resp)
	}
	if grants.created == nil || grants.created.UserID != 7 {
		t.Fatalf("grant not persisted: %+v", grants.created)
	}
}

func TestTokenRejectsBadPKCE(t *testing.T) {
	codes := &fakeCodeStore{put: &AuthCode{
		ClientID: "cli", UserID: 7, RedirectURI: "https://claude.ai/cb",
		CodeChallenge: challengeFor("real"), CodeChallengeMethod: "S256", Scope: Scope,
	}}
	s := tokenServer(codes, &fakeGrantStore{})
	form := url.Values{"grant_type": {"authorization_code"}, "code": {"x"},
		"redirect_uri": {"https://claude.ai/cb"}, "client_id": {"cli"}, "code_verifier": {"wrong"}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Token(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestTokenRefreshRotation(t *testing.T) {
	grants := &fakeGrantStore{}
	s := tokenServer(&fakeCodeStore{}, grants)
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"nutrits_rt_x"}, "client_id": {"cli"}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Token(rec, req)
	if rec.Code != http.StatusOK || grants.created == nil {
		t.Fatalf("status=%d created=%v", rec.Code, grants.created)
	}
}
