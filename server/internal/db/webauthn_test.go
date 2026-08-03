//go:build integrationTest

package db_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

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

	// UserByHandle: found path returns the created user's id and email.
	var wantEmail string
	if err := sqlDB.QueryRow(`SELECT email FROM users WHERE id = $1`, userID).Scan(&wantEmail); err != nil {
		t.Fatalf("read user email: %v", err)
	}
	gotID, gotEmail, err := store.UserByHandle(ctx, handle)
	if err != nil || gotID != userID || gotEmail != wantEmail {
		t.Fatalf("user by handle: %v id=%d want %d email=%q want %q", err, gotID, userID, gotEmail, wantEmail)
	}

	// UserByHandle: not-found path returns bare sql.ErrNoRows.
	missing := make([]byte, 16)
	if _, err := rand.Read(missing); err != nil {
		t.Fatalf("generate missing handle: %v", err)
	}
	if _, _, err := store.UserByHandle(ctx, missing); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("user by unknown handle: want sql.ErrNoRows, got %v", err)
	}

	credentialID := fmt.Sprintf("cred-%d", time.Now().UnixNano())
	id, err := store.CreateCredential(ctx, db.WebAuthnCredential{
		UserID:       userID,
		CredentialID: []byte(credentialID),
		PublicKey:    []byte("pub"),
		Transports:   []string{"internal", "hybrid"},
		SignCount:    0,
		Name:         "Laptop",
	})
	if err != nil || id == 0 {
		t.Fatalf("create credential: %v", err)
	}

	byHandle, err := store.ListByHandle(ctx, handle)
	if err != nil || len(byHandle) != 1 || string(byHandle[0].CredentialID) != credentialID {
		t.Fatalf("list by handle: %v %+v", err, byHandle)
	}
	if len(byHandle[0].Transports) != 2 {
		t.Fatalf("transports not round-tripped: %+v", byHandle[0].Transports)
	}

	if err := store.UpdateSignCount(ctx, []byte(credentialID), 5); err != nil {
		t.Fatalf("update sign count: %v", err)
	}
	byUser, err := store.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("list by user: %v", err)
	}
	if len(byUser) != 1 {
		t.Fatalf("list by user: want 1 credential, got %d: %+v", len(byUser), byUser)
	}
	if byUser[0].SignCount != 5 || byUser[0].LastUsedAt == nil {
		t.Fatalf("sign count/last used not updated: %+v", byUser[0])
	}

	renamed, err := store.Rename(ctx, userID, id, "Work laptop")
	if err != nil || !renamed {
		t.Fatalf("rename: %v renamed=%v", err, renamed)
	}
	byUser, err = store.ListByUser(ctx, userID)
	if err != nil || len(byUser) != 1 || byUser[0].Name != "Work laptop" {
		t.Fatalf("rename not persisted: %v %+v", err, byUser)
	}

	// Renaming to the empty string nulls the name.
	renamed, err = store.Rename(ctx, userID, id, "")
	if err != nil || !renamed {
		t.Fatalf("rename to empty: %v renamed=%v", err, renamed)
	}
	byUser, err = store.ListByUser(ctx, userID)
	if err != nil || len(byUser) != 1 || byUser[0].Name != "" {
		t.Fatalf("empty rename not persisted: %v %+v", err, byUser)
	}

	// Renaming a nonexistent credential reports no row updated.
	renamed, err = store.Rename(ctx, userID, id+999999, "nope")
	if err != nil || renamed {
		t.Fatalf("rename of missing credential: %v renamed=%v", err, renamed)
	}

	deleted, err := store.Delete(ctx, userID, id)
	if err != nil || !deleted {
		t.Fatalf("delete: %v deleted=%v", err, deleted)
	}
}
