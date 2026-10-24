//go:build integrationTest

package oauth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

func TestEndToEndAuthorizationCodeFlow(t *testing.T) {
	ctx := context.Background()
	dbc := newTestDB(t)
	userID := seedUser(t, dbc)

	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		t.Fatalf("aws config: %v", err)
	}
	dynamo := dynamodb.NewFromConfig(awsCfg)

	s := NewServer(
		Config{Issuer: "https://api.example.com/prod"},
		NewClientStore(dbc), NewGrantStore(dbc), NewCodeStore(dynamo),
		staticPW{userID: userID}, slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/register", s.Register)
	mux.HandleFunc("POST /oauth/authorize", s.AuthorizePOST)
	mux.HandleFunc("POST /oauth/token", s.Token)

	// 1. Register
	regBody := `{"redirect_uris":["https://claude.ai/cb"],"client_name":"Claude","token_endpoint_auth_method":"none"}`
	rec := do(mux, httptest.NewRequest("POST", "/oauth/register", strings.NewReader(regBody)))
	clientID := jsonField(t, rec.Body.Bytes(), "client_id")

	// 2. Authorize (PKCE)
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	form := url.Values{"email": {"x"}, "password": {"y"}, "client_id": {clientID},
		"redirect_uri": {"https://claude.ai/cb"}, "state": {"st"},
		"code_challenge": {challengeFor(verifier)}, "code_challenge_method": {"S256"}, "scope": {Scope}}
	req := httptest.NewRequest("POST", "/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = do(mux, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("authorize status %d", rec.Code)
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	code := loc.Query().Get("code")

	// 3. Token
	tform := url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {"https://claude.ai/cb"}, "client_id": {clientID}, "code_verifier": {verifier}}
	treq := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(tform.Encode()))
	treq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = do(mux, treq)
	access := jsonField(t, rec.Body.Bytes(), "access_token")

	// 4. Resolve the access token as /mcp would
	gotUser, err := NewGrantStore(dbc).ResolveAccess(ctx, hashSecret(access))
	if err != nil || gotUser != userID {
		t.Fatalf("ResolveAccess = %d, %v; want %d", gotUser, err, userID)
	}
}

type staticPW struct{ userID int }

func (s staticPW) VerifyPassword(context.Context, string, string) (int, error) { return s.userID, nil }

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func jsonField(t *testing.T, body []byte, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("json: %v (body=%s)", err, body)
	}
	s, _ := m[key].(string)
	if s == "" {
		t.Fatalf("missing %q in %s", key, body)
	}
	return s
}
