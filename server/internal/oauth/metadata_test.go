package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testServer() *Server {
	return &Server{cfg: Config{Issuer: "https://api.example.com/prod"}}
}

func TestProtectedResourceMetadata(t *testing.T) {
	rec := httptest.NewRecorder()
	testServer().ProtectedResourceMetadata(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body["resource"] != "https://api.example.com/prod/mcp" {
		t.Fatalf("resource = %v", body["resource"])
	}
	servers, _ := body["authorization_servers"].([]any)
	if len(servers) != 1 || servers[0] != "https://api.example.com/prod" {
		t.Fatalf("authorization_servers = %v", body["authorization_servers"])
	}
}

func TestAuthServerMetadata(t *testing.T) {
	rec := httptest.NewRecorder()
	testServer().AuthorizationServerMetadata(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["issuer"] != "https://api.example.com/prod" {
		t.Fatalf("issuer = %v", body["issuer"])
	}
	if body["token_endpoint"] != "https://api.example.com/prod/oauth/token" {
		t.Fatalf("token_endpoint = %v", body["token_endpoint"])
	}
	methods, _ := body["code_challenge_methods_supported"].([]any)
	if len(methods) != 1 || methods[0] != "S256" {
		t.Fatalf("code_challenge_methods_supported = %v", body["code_challenge_methods_supported"])
	}
}
