//go:build integrationTest

package oauth

import (
	"context"
	"testing"
)

func TestClientStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbc := newTestDB(t)
	store := NewClientStore(dbc)

	c := Client{
		ID:                      "client-abc",
		SecretHash:              hashSecret("nutrits_cs_secret"),
		Name:                    "Claude",
		RedirectURIs:            []string{"https://claude.ai/api/mcp/auth_callback"},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMethod: "client_secret_post",
	}
	if err := store.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := store.Get(ctx, "client-abc")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Claude" || !got.AllowsRedirect("https://claude.ai/api/mcp/auth_callback") {
		t.Fatalf("unexpected client: %+v", got)
	}
	if _, err := store.Get(ctx, "missing"); err != ErrClientNotFound {
		t.Fatalf("expected ErrClientNotFound, got %v", err)
	}
}
