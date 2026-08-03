//go:build integrationTest

package db_test

import (
	"context"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

func TestWebAuthnStore_HandleAndCredentialRoundTrip(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewWebAuthnStore(sqlDB)

	userID := createTestUser(t, sqlDB)

	handle, err := store.EnsureUserHandle(ctx, userID)
	if err != nil || len(handle) != 16 {
		t.Fatalf("ensure handle: %v handle=%x", err, handle)
	}
	handle2, err := store.EnsureUserHandle(ctx, userID)
	if err != nil || string(handle2) != string(handle) {
		t.Fatalf("handle not stable: %v", err)
	}

	id, err := store.CreateCredential(ctx, db.WebAuthnCredential{
		UserID:       userID,
		CredentialID: []byte("cred-1"),
		PublicKey:    []byte("pub"),
		Transports:   []string{"internal", "hybrid"},
		SignCount:    0,
		Name:         "Laptop",
	})
	if err != nil || id == 0 {
		t.Fatalf("create credential: %v", err)
	}

	byHandle, err := store.ListByHandle(ctx, handle)
	if err != nil || len(byHandle) != 1 || string(byHandle[0].CredentialID) != "cred-1" {
		t.Fatalf("list by handle: %v %+v", err, byHandle)
	}
	if len(byHandle[0].Transports) != 2 {
		t.Fatalf("transports not round-tripped: %+v", byHandle[0].Transports)
	}

	if err := store.UpdateSignCount(ctx, []byte("cred-1"), 5); err != nil {
		t.Fatalf("update sign count: %v", err)
	}
	byUser, err := store.ListByUser(ctx, userID)
	if err != nil || byUser[0].SignCount != 5 || byUser[0].LastUsedAt == nil {
		t.Fatalf("sign count/last used not updated: %v %+v", err, byUser)
	}

	deleted, err := store.Delete(ctx, userID, id)
	if err != nil || !deleted {
		t.Fatalf("delete: %v deleted=%v", err, deleted)
	}
}
