package webauthn

import (
	"context"
	"sync"

	walib "github.com/go-webauthn/webauthn/webauthn"
)

// SessionTypeRegister marks a session created by a registration ceremony.
const SessionTypeRegister = "register"

// SessionTypeLogin marks a session created by a login ceremony.
const SessionTypeLogin = "login"

// Session is the persisted WebAuthn ceremony state, keyed by an opaque id.
type Session struct {
	Data   walib.SessionData `json:"data"`
	Type   string            `json:"type"`    // "register" | "login"
	UserID int               `json:"user_id"` // 0 for discoverable login
}

// SessionStore persists ceremony state between the begin and finish steps.
type SessionStore interface {
	// Put stores session data under id with a TTL, returning any error.
	Put(ctx context.Context, id string, s Session) error
	// Take atomically loads and deletes the session (single-use). Returns
	// (Session, true, nil) when found, (_, false, nil) when absent/expired.
	Take(ctx context.Context, id string) (Session, bool, error)
}

// MemStore is an in-memory SessionStore for tests.
type MemStore struct {
	mu sync.Mutex
	m  map[string]Session
}

// NewMemStore creates an empty in-memory store.
func NewMemStore() *MemStore { return &MemStore{m: map[string]Session{}} }

// Put stores the session.
func (s *MemStore) Put(_ context.Context, id string, sess Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[id] = sess
	return nil
}

// Take loads and deletes the session.
func (s *MemStore) Take(_ context.Context, id string) (Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	delete(s.m, id)
	return sess, ok, nil
}
