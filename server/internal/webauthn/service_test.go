package webauthn

import (
	"context"
	"errors"
	"testing"
)

// A missing/absent session id is reported as ErrSession, not a generic error.
func TestFinishRegistration_MissingSession(t *testing.T) {
	svc := &Service{sessions: NewMemStore()} // wa unused on this path
	_, _, err := svc.FinishRegistration(context.Background(), &User{}, "nope", []byte(`{}`))
	if !errors.Is(err, ErrSession) {
		t.Fatalf("want ErrSession, got %v", err)
	}
}

// A session is single-use: Take removes it so a replay sees ErrSession.
func TestSession_SingleUse(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	if err := store.Put(ctx, "abc", Session{Type: SessionTypeLogin}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Take(ctx, "abc"); !ok {
		t.Fatal("first take should find session")
	}
	if _, ok, _ := store.Take(ctx, "abc"); ok {
		t.Fatal("second take should not find session (single-use)")
	}
}

// Wrong ceremony type is rejected.
func TestFinishLogin_WrongType(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	_ = store.Put(ctx, "s1", Session{Type: SessionTypeRegister})
	svc := &Service{sessions: store}
	_, err := svc.FinishLogin(ctx, "s1", []byte(`{}`), nil)
	if !errors.Is(err, ErrSession) {
		t.Fatalf("want ErrSession for wrong type, got %v", err)
	}
}

// TestNewService_MissingEnv verifies that NewService fails when env vars are absent
// and succeeds when all three WEBAUTHN_RP_* vars are set. The success path also
// exercises a BeginLogin round-trip against the MemStore.
func TestNewService_MissingEnv(t *testing.T) {
	ctx := context.Background()

	// Blank all three vars to ensure a clean starting state.
	t.Setenv("WEBAUTHN_RP_ID", "")
	t.Setenv("WEBAUTHN_RP_ORIGINS", "")
	t.Setenv("WEBAUTHN_RP_DISPLAY_NAME", "")

	store := NewMemStore()
	_, err := NewService(ctx, store)
	if err == nil {
		t.Fatal("expected error when env vars are missing, got nil")
	}

	// Now set all three vars and confirm construction succeeds.
	t.Setenv("WEBAUTHN_RP_ID", "localhost")
	t.Setenv("WEBAUTHN_RP_ORIGINS", "http://localhost:5173")
	t.Setenv("WEBAUTHN_RP_DISPLAY_NAME", "Nutrits")

	store2 := NewMemStore()
	svc, err := NewService(ctx, store2)
	if err != nil {
		t.Fatalf("expected no error with all env vars set, got %v", err)
	}

	// BeginLogin round-trip: options must be non-nil, session id non-empty.
	opts, sessionID, err := svc.BeginLogin(ctx)
	if err != nil {
		t.Fatalf("BeginLogin failed: %v", err)
	}
	if opts == nil {
		t.Fatal("BeginLogin returned nil options")
	}
	if sessionID == "" {
		t.Fatal("BeginLogin returned empty session id")
	}

	// The MemStore must contain exactly that session.
	sess, ok, err := store2.Take(ctx, sessionID)
	if err != nil {
		t.Fatalf("Take returned error: %v", err)
	}
	if !ok {
		t.Fatal("Take did not find the session stored by BeginLogin")
	}
	if sess.Type != SessionTypeLogin {
		t.Fatalf("expected session type %q, got %q", SessionTypeLogin, sess.Type)
	}
}
