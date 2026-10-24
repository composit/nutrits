package oauth

import "testing"

func TestConfigMetadataURLs(t *testing.T) {
	cfg := Config{Issuer: "https://api.example.com/prod"}
	if got := cfg.authorizationEndpoint(); got != "https://api.example.com/prod/oauth/authorize" {
		t.Fatalf("authorizationEndpoint = %q", got)
	}
	if got := cfg.tokenEndpoint(); got != "https://api.example.com/prod/oauth/token" {
		t.Fatalf("tokenEndpoint = %q", got)
	}
	if got := cfg.registrationEndpoint(); got != "https://api.example.com/prod/oauth/register" {
		t.Fatalf("registrationEndpoint = %q", got)
	}
	if got := cfg.resource(); got != "https://api.example.com/prod/mcp" {
		t.Fatalf("resource = %q", got)
	}
}
