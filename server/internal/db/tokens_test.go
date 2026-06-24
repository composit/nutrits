//go:build integrationTest

package db_test

import (
	"context"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

func TestTokenStore_CreateResolveRevoke(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewTokenStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	plaintext, err := store.CreateToken(ctx, userID, "laptop")
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if plaintext == "" {
		t.Fatal("expected non-empty token")
	}

	gotID, err := store.ResolveToken(ctx, plaintext)
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if gotID != userID {
		t.Fatalf("ResolveToken user: want %d, got %d", userID, gotID)
	}

	tokens, err := store.ListTokens(ctx, userID)
	if err != nil {
		t.Fatalf("ListTokens: %v", err)
	}
	if len(tokens) != 1 {
		t.Fatalf("want 1 token, got %d", len(tokens))
	}
	if tokens[0].Name != "laptop" {
		t.Fatalf("want name laptop, got %q", tokens[0].Name)
	}

	ok, err := store.RevokeToken(ctx, userID, tokens[0].ID)
	if err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if !ok {
		t.Fatal("expected revoke to affect a row")
	}

	if _, err := store.ResolveToken(ctx, plaintext); err == nil {
		t.Fatal("expected revoked token to fail resolution")
	}
}

func TestTokenStore_ResolveInvalid(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewTokenStore(sqlDB)
	if _, err := store.ResolveToken(ctx, "nutrits_pat_does_not_exist"); err == nil {
		t.Fatal("expected error for unknown token")
	}
}
