//go:build integrationTest

package oauth

import (
	"context"
	"testing"
	"time"
)

func TestGrantStore(t *testing.T) {
	ctx := context.Background()
	dbc := newTestDB(t)
	userID := seedUser(t, dbc)
	seedClient(t, dbc, "grant-cli")
	store := NewGrantStore(dbc)

	access, _ := newSecret("nutrits_at_")
	refresh, _ := newSecret("nutrits_rt_")
	err := store.Create(ctx, GrantInput{
		UserID: userID, ClientID: "grant-cli", Scope: Scope,
		AccessTokenHash: hashSecret(access), RefreshTokenHash: hashSecret(refresh),
		AccessExpiresAt: time.Now().Add(time.Hour), RefreshExpiresAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	uid, err := store.ResolveAccess(ctx, hashSecret(access))
	if err != nil || uid != userID {
		t.Fatalf("ResolveAccess = %d, %v; want %d", uid, err, userID)
	}
	if _, err := store.ResolveAccess(ctx, hashSecret("bogus")); err != ErrGrantNotFound {
		t.Fatalf("expected ErrGrantNotFound, got %v", err)
	}

	g, err := store.TakeRefresh(ctx, hashSecret(refresh))
	if err != nil || g.UserID != userID {
		t.Fatalf("TakeRefresh = %+v, %v", g, err)
	}
	if _, err := store.TakeRefresh(ctx, hashSecret(refresh)); err != ErrGrantNotFound {
		t.Fatalf("expected refresh single-use, got %v", err)
	}
}
