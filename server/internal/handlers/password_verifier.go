package handlers

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/internal/oauth"
	"golang.org/x/crypto/bcrypt"
)

// Compile-time check that PasswordVerifier satisfies the oauth interface.
var _ oauth.PasswordVerifier = (*PasswordVerifier)(nil)

// dummyHash is a valid bcrypt hash compared against when the email is unknown, so
// a non-existent account is not observably faster than a wrong password
// (mitigates user enumeration via response timing).
var dummyHash []byte

func init() {
	dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)
}

// PasswordVerifier adapts db.UsersStore + bcrypt to oauth.PasswordVerifier.
type PasswordVerifier struct {
	users *db.UsersStore
}

// NewPasswordVerifier creates a PasswordVerifier.
func NewPasswordVerifier(users *db.UsersStore) *PasswordVerifier {
	return &PasswordVerifier{users: users}
}

// VerifyPassword returns the user id for valid credentials, or oauth.ErrBadCredentials.
func (v *PasswordVerifier) VerifyPassword(_ context.Context, email, password string) (int, error) {
	user, hash, err := v.users.GetByEmail(email)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password)) // equalize timing
		return 0, oauth.ErrBadCredentials
	}
	if err != nil {
		return 0, err
	}
	if !middleware.CheckPasswordHash(password, hash) {
		return 0, oauth.ErrBadCredentials
	}
	return user.ID, nil
}
