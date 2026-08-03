// Package webauthn wraps go-webauthn for passkey registration and login.
package webauthn

import (
	"github.com/go-webauthn/webauthn/protocol"
	walib "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

// User adapts our user + stored credentials to the go-webauthn User interface.
type User struct {
	Handle      []byte
	Email       string
	Display     string
	Credentials []walib.Credential
}

// WebAuthnID returns the discoverable-credential user handle.
func (u *User) WebAuthnID() []byte { return u.Handle }

// WebAuthnName returns a human-facing identifier (the email).
func (u *User) WebAuthnName() string { return u.Email }

// WebAuthnDisplayName returns the display name.
func (u *User) WebAuthnDisplayName() string {
	if u.Display != "" {
		return u.Display
	}
	return u.Email
}

// WebAuthnCredentials returns the user's enrolled credentials.
func (u *User) WebAuthnCredentials() []walib.Credential { return u.Credentials }

// NewUser builds a go-webauthn user from a handle, email, and stored credentials.
func NewUser(handle []byte, email, display string, stored []db.WebAuthnCredential) *User {
	creds := make([]walib.Credential, 0, len(stored))
	for _, c := range stored {
		creds = append(creds, FromStored(c))
	}
	return &User{Handle: handle, Email: email, Display: display, Credentials: creds}
}

// FromStored converts a DB credential into a go-webauthn Credential.
func FromStored(c db.WebAuthnCredential) walib.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(c.Transports))
	for _, t := range c.Transports {
		transports = append(transports, protocol.AuthenticatorTransport(t))
	}
	return walib.Credential{
		ID:              c.CredentialID,
		PublicKey:       c.PublicKey,
		AttestationType: c.AttestationType,
		Transport:       transports,
		Flags: walib.CredentialFlags{
			BackupEligible: c.BackupEligible,
			BackupState:    c.BackupState,
		},
		Authenticator: walib.Authenticator{
			AAGUID:    c.AAGUID,
			SignCount: c.SignCount,
		},
	}
}

// ToStored converts a go-webauthn Credential into a DB credential for a user.
func ToStored(userID int, name string, c *walib.Credential) db.WebAuthnCredential {
	transports := make([]string, 0, len(c.Transport))
	for _, t := range c.Transport {
		transports = append(transports, string(t))
	}
	return db.WebAuthnCredential{
		UserID:          userID,
		CredentialID:    c.ID,
		PublicKey:       c.PublicKey,
		AttestationType: c.AttestationType,
		Transports:      transports,
		AAGUID:          c.Authenticator.AAGUID,
		SignCount:       c.Authenticator.SignCount,
		BackupEligible:  c.Flags.BackupEligible,
		BackupState:     c.Flags.BackupState,
		Name:            name,
	}
}
