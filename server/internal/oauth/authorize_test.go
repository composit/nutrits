package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type fakePasswords struct {
	id  int
	err error
}

func (f fakePasswords) VerifyPassword(_ context.Context, _, _ string) (int, error) {
	return f.id, f.err
}

type fakeCodeStore struct{ put *AuthCode }

func (f *fakeCodeStore) Put(_ context.Context, _ string, c AuthCode) error { f.put = &c; return nil }
func (f *fakeCodeStore) Take(_ context.Context, _ string) (AuthCode, bool, error) {
	if f.put == nil {
		return AuthCode{}, false, nil
	}
	return *f.put, true, nil
}

func authorizeServer(pw PasswordVerifier, codes *fakeCodeStore) *Server {
	fcs := &fakeClientStore{}
	_ = fcs.Create(context.Background(), Client{
		ID: "cli", RedirectURIs: []string{"https://claude.ai/cb"},
		GrantTypes: []string{"authorization_code"}, TokenEndpointAuthMethod: "none",
	})
	return &Server{clientRepo: fcs, codeRepo: codes, passwords: pw, cfg: Config{Issuer: "https://x/prod"}}
}

func TestAuthorizeGETRendersForm(t *testing.T) {
	s := authorizeServer(fakePasswords{id: 1}, &fakeCodeStore{})
	q := url.Values{"client_id": {"cli"}, "redirect_uri": {"https://claude.ai/cb"},
		"response_type": {"code"}, "code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "state": {"xyz"}}
	rec := httptest.NewRecorder()
	s.AuthorizeGET(rec, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Approve") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}

func TestAuthorizeGETRejectsBadRedirect(t *testing.T) {
	s := authorizeServer(fakePasswords{id: 1}, &fakeCodeStore{})
	q := url.Values{"client_id": {"cli"}, "redirect_uri": {"https://evil.example/cb"},
		"response_type": {"code"}, "code_challenge": {"abc"}, "code_challenge_method": {"S256"}}
	rec := httptest.NewRecorder()
	s.AuthorizeGET(rec, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unregistered redirect, got %d", rec.Code)
	}
}

func TestAuthorizePOSTMintsCodeAndRedirects(t *testing.T) {
	codes := &fakeCodeStore{}
	s := authorizeServer(fakePasswords{id: 7}, codes)
	form := url.Values{"email": {"a@b.c"}, "password": {"pw"}, "client_id": {"cli"},
		"redirect_uri": {"https://claude.ai/cb"}, "state": {"xyz"},
		"code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "scope": {Scope}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.AuthorizePOST(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "https://claude.ai/cb?") || !strings.Contains(loc, "state=xyz") || !strings.Contains(loc, "code=") {
		t.Fatalf("redirect = %q", loc)
	}
	if codes.put == nil || codes.put.UserID != 7 || codes.put.CodeChallenge != "abc" {
		t.Fatalf("code not stored correctly: %+v", codes.put)
	}
}

func TestAuthorizePOSTBadPasswordReRenders(t *testing.T) {
	s := authorizeServer(fakePasswords{err: ErrBadCredentials}, &fakeCodeStore{})
	form := url.Values{"email": {"a@b.c"}, "password": {"wrong"}, "client_id": {"cli"},
		"redirect_uri": {"https://claude.ai/cb"}, "code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "scope": {Scope}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.AuthorizePOST(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Invalid") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}
