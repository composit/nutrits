package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeClientStore struct{ created *Client }

func (f *fakeClientStore) Create(_ context.Context, c Client) error { f.created = &c; return nil }
func (f *fakeClientStore) Get(_ context.Context, id string) (Client, error) {
	if f.created != nil && f.created.ID == id {
		return *f.created, nil
	}
	return Client{}, ErrClientNotFound
}

func TestRegisterCreatesConfidentialClient(t *testing.T) {
	fcs := &fakeClientStore{}
	s := &Server{clientRepo: fcs, cfg: Config{Issuer: "https://x/prod"}}
	body := `{"redirect_uris":["https://claude.ai/api/mcp/auth_callback"],"client_name":"Claude"}`
	rec := httptest.NewRecorder()
	s.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["client_id"] == "" || resp["client_secret"] == "" {
		t.Fatalf("expected client_id+secret, got %v", resp)
	}
	if fcs.created == nil || !fcs.created.AllowsRedirect("https://claude.ai/api/mcp/auth_callback") {
		t.Fatalf("client not persisted with redirect")
	}
}

func TestRegisterRejectsMissingRedirect(t *testing.T) {
	s := &Server{clientRepo: &fakeClientStore{}}
	rec := httptest.NewRecorder()
	s.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestRegisterRejectsDangerousRedirect(t *testing.T) {
	for _, uri := range []string{
		"javascript:alert(1)",
		"data:text/html,x",
		"http://evil.example/cb", // cleartext non-loopback
		"not-a-url",
		"/relative/only",
	} {
		s := &Server{clientRepo: &fakeClientStore{}}
		body := `{"redirect_uris":["` + uri + `"],"client_name":"x"}`
		rec := httptest.NewRecorder()
		s.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("uri %q: expected 400, got %d", uri, rec.Code)
		}
	}
}

func TestRegisterAllowsHTTPSAndLoopback(t *testing.T) {
	for _, uri := range []string{
		"https://claude.ai/api/mcp/auth_callback",
		"http://localhost:8080/cb",
		"http://127.0.0.1/cb",
	} {
		s := &Server{clientRepo: &fakeClientStore{}}
		body := `{"redirect_uris":["` + uri + `"],"client_name":"x"}`
		rec := httptest.NewRecorder()
		s.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("uri %q: expected 201, got %d body=%s", uri, rec.Code, rec.Body)
		}
	}
}
