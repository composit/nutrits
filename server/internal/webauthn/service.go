package webauthn

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	walib "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// ErrSession indicates a missing, expired, or already-consumed ceremony session.
var ErrSession = errors.New("webauthn session not found")

// ErrCeremony indicates the attestation/assertion failed verification. The
// wrapped detail is for logs only — handlers must return a generic error to
// clients and never echo err.Error().
var ErrCeremony = errors.New("webauthn ceremony failed")

// Service wraps go-webauthn and the session store.
type Service struct {
	wa       *walib.WebAuthn
	sessions SessionStore
}

// NewService constructs a Service from the WEBAUTHN_RP_* environment variables.
func NewService(ctx context.Context, sessions SessionStore) (*Service, error) {
	rpID := os.Getenv("WEBAUTHN_RP_ID")
	origins := os.Getenv("WEBAUTHN_RP_ORIGINS")
	display := os.Getenv("WEBAUTHN_RP_DISPLAY_NAME")
	if rpID == "" || origins == "" || display == "" {
		return nil, fmt.Errorf("WEBAUTHN_RP_ID, WEBAUTHN_RP_ORIGINS and WEBAUTHN_RP_DISPLAY_NAME must be set")
	}
	var originList []string
	for _, o := range strings.Split(origins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			originList = append(originList, o)
		}
	}
	if len(originList) == 0 {
		return nil, fmt.Errorf("WEBAUTHN_RP_ORIGINS contains no valid origins")
	}
	wa, err := walib.New(&walib.Config{
		RPID:          rpID,
		RPDisplayName: display,
		RPOrigins:     originList,
		// Enforce challenge expiry server-side, independent of the session
		// store's TTL (matches the DynamoStore sessionTTL of 5 minutes).
		Timeouts: walib.TimeoutsConfig{
			Login: walib.TimeoutConfig{
				Enforce: true,
				Timeout: 5 * time.Minute,
			},
			Registration: walib.TimeoutConfig{
				Enforce: true,
				Timeout: 5 * time.Minute,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to init webauthn: %w", err)
	}
	return &Service{wa: wa, sessions: sessions}, nil
}

// BeginRegistration starts enrolling a passkey for a logged-in user. It returns the
// creation options to send to the browser and an opaque session id.
func (s *Service) BeginRegistration(ctx context.Context, u *User, userID int) (*protocol.CredentialCreation, string, error) {
	// Exclude already-enrolled credentials so the same authenticator can't
	// register twice.
	existing := u.WebAuthnCredentials()
	exclusions := make([]protocol.CredentialDescriptor, 0, len(existing))
	for _, cred := range existing {
		exclusions = append(exclusions, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: cred.ID,
		})
	}
	// Require a resident/discoverable credential so usernameless login works.
	opts, session, err := s.wa.BeginRegistration(u,
		walib.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		walib.WithExclusions(exclusions),
	)
	if err != nil {
		return nil, "", fmt.Errorf("begin registration: %w", err)
	}
	id := uuid.NewString()
	if err := s.sessions.Put(ctx, id, Session{Data: *session, Type: SessionTypeRegister, UserID: userID}); err != nil {
		return nil, "", fmt.Errorf("store session: %w", err)
	}
	return opts, id, nil
}

// FinishRegistration validates the attestation and returns the new credential.
func (s *Service) FinishRegistration(ctx context.Context, u *User, sessionID string, credential []byte) (*walib.Credential, int, error) {
	sess, ok, err := s.sessions.Take(ctx, sessionID)
	if err != nil {
		return nil, 0, fmt.Errorf("take session: %w", err)
	}
	if !ok || sess.Type != SessionTypeRegister {
		return nil, 0, ErrSession
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(credential))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	cred, err := s.wa.CreateCredential(u, sess.Data, parsed)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	return cred, sess.UserID, nil
}

// BeginLogin starts a usernameless (discoverable) login ceremony.
func (s *Service) BeginLogin(ctx context.Context) (*protocol.CredentialAssertion, string, error) {
	opts, session, err := s.wa.BeginDiscoverableLogin()
	if err != nil {
		return nil, "", fmt.Errorf("begin login: %w", err)
	}
	id := uuid.NewString()
	if err := s.sessions.Put(ctx, id, Session{Data: *session, Type: SessionTypeLogin}); err != nil {
		return nil, "", fmt.Errorf("store session: %w", err)
	}
	return opts, id, nil
}

// UserHandler resolves (rawID, userHandle) to the matching go-webauthn user.
type UserHandler func(rawID, userHandle []byte) (walib.User, error)

// FinishLogin validates the assertion. The lookup resolves the user from the
// returned user handle; it must return the SAME user object whose credential matches.
func (s *Service) FinishLogin(ctx context.Context, sessionID string, credential []byte, lookup UserHandler) (*walib.Credential, error) {
	sess, ok, err := s.sessions.Take(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("take session: %w", err)
	}
	if !ok || sess.Type != SessionTypeLogin {
		return nil, ErrSession
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(credential))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	cred, err := s.wa.ValidateDiscoverableLogin(walib.DiscoverableUserHandler(lookup), sess.Data, parsed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	return cred, nil
}
