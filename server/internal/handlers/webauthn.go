package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	walib "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	waservice "github.com/mr_mattr/nutrits/server/internal/webauthn"
	"github.com/mr_mattr/nutrits/server/models"
)

const maxPasskeyNameLength = 100

// webAuthnCredentials is the DB subset the handler depends on.
type webAuthnCredentials interface {
	EnsureUserHandle(ctx context.Context, userID int) ([]byte, error)
	UserByHandle(ctx context.Context, handle []byte) (int, string, error)
	CreateCredential(ctx context.Context, c db.WebAuthnCredential) (int, error)
	ListByUser(ctx context.Context, userID int) ([]db.WebAuthnCredential, error)
	ListByHandle(ctx context.Context, handle []byte) ([]db.WebAuthnCredential, error)
	UpdateSignCount(ctx context.Context, credentialID []byte, signCount uint32) error
	Delete(ctx context.Context, userID, id int) (bool, error)
	Rename(ctx context.Context, userID, id int, name string) (bool, error)
}

// userGetter is the UsersStore subset used to load users for responses/registration.
type userGetter interface {
	GetByID(ctx context.Context, id int) (*models.User, string, error)
}

// WebAuthnHandler handles passkey registration and login.
type WebAuthnHandler struct {
	svc   *waservice.Service
	creds webAuthnCredentials
	users userGetter
}

// NewWebAuthnHandler creates a WebAuthnHandler.
func NewWebAuthnHandler(svc *waservice.Service, creds webAuthnCredentials, users userGetter) *WebAuthnHandler {
	return &WebAuthnHandler{svc: svc, creds: creds, users: users}
}

type finishRequest struct {
	SessionID  string          `json:"session_id"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

// loadWebAuthnUser builds the go-webauthn user for an authenticated user by
// loading the user record, ensuring a user handle, and listing stored credentials.
func (h *WebAuthnHandler) loadWebAuthnUser(ctx context.Context, userID int) (*waservice.User, error) {
	user, _, err := h.users.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load user: %w", err)
	}
	handle, err := h.creds.EnsureUserHandle(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("ensure user handle: %w", err)
	}
	stored, err := h.creds.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	return waservice.NewUser(handle, user.Email, displayName(user), stored), nil
}

// RegisterBegin starts the passkey registration ceremony for an authenticated user.
func (h *WebAuthnHandler) RegisterBegin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	waUser, err := h.loadWebAuthnUser(ctx, userID)
	if err != nil {
		logger.Error("Failed to load user for passkey registration", "error", err, "user_id", userID)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	opts, sessionID, err := h.svc.BeginRegistration(ctx, waUser, userID)
	if err != nil {
		logger.Error("Failed to begin passkey registration", "error", err, "user_id", userID)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	JSON(w, http.StatusOK, map[string]any{"session_id": sessionID, "options": opts})
}

// RegisterFinish completes the passkey registration ceremony.
func (h *WebAuthnHandler) RegisterFinish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	var req finishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Invalid passkey registration finish body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Name) > maxPasskeyNameLength {
		logger.Warn("Passkey name too long", "length", len(req.Name))
		Error(w, http.StatusBadRequest, "Passkey name too long")
		return
	}

	waUser, err := h.loadWebAuthnUser(ctx, userID)
	if err != nil {
		logger.Error("Failed to load user for passkey registration finish", "error", err, "user_id", userID)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	cred, sessUserID, err := h.svc.FinishRegistration(ctx, waUser, req.SessionID, req.Credential)
	if err != nil {
		logger.Warn("Passkey registration failed", "error", err)
		Error(w, http.StatusBadRequest, "Passkey registration failed")
		return
	}
	if sessUserID != userID {
		logger.Warn("Passkey registration session user mismatch", "session_user_id", sessUserID, "user_id", userID)
		Error(w, http.StatusBadRequest, "Passkey registration failed")
		return
	}

	if _, err := h.creds.CreateCredential(ctx, waservice.ToStored(userID, req.Name, cred)); err != nil {
		if errors.Is(err, db.ErrDuplicateCredential) {
			logger.Warn("Duplicate passkey credential", "user_id", userID)
			Error(w, http.StatusConflict, "Passkey already registered")
			return
		}
		logger.Error("Failed to store passkey credential", "error", err, "user_id", userID)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	JSON(w, http.StatusCreated, map[string]string{"message": "Passkey registered"})
}

// LoginBegin starts a usernameless passkey login ceremony.
func (h *WebAuthnHandler) LoginBegin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	opts, sessionID, err := h.svc.BeginLogin(ctx)
	if err != nil {
		logger.Error("Failed to begin passkey login", "error", err)
		Error(w, http.StatusInternalServerError, "Login failed")
		return
	}

	JSON(w, http.StatusOK, map[string]any{"session_id": sessionID, "options": opts})
}

// LoginFinish completes the passkey login ceremony.
func (h *WebAuthnHandler) LoginFinish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	var req finishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Invalid passkey login finish body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var matchedUserID int
	lookup := func(rawID, userHandle []byte) (walib.User, error) {
		uid, email, err := h.creds.UserByHandle(ctx, userHandle)
		if err != nil {
			return nil, err
		}
		stored, err := h.creds.ListByHandle(ctx, userHandle)
		if err != nil {
			return nil, err
		}
		matchedUserID = uid
		return waservice.NewUser(userHandle, email, email, stored), nil
	}

	cred, err := h.svc.FinishLogin(ctx, req.SessionID, req.Credential, waservice.UserHandler(lookup))
	if err != nil {
		logger.Warn("Passkey login failed", "error", err)
		Error(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	// Synced passkeys legitimately report a sign count of 0, so a clone warning
	// is a signal to surface, not grounds for rejection.
	if cred.Authenticator.CloneWarning {
		logger.Warn("Possible cloned authenticator", "user_id", matchedUserID)
	}

	if err := h.creds.UpdateSignCount(ctx, cred.ID, cred.Authenticator.SignCount); err != nil {
		logger.Warn("Failed to update sign count after passkey login", "error", err)
	}

	token, err := middleware.GenerateJWT(matchedUserID)
	if err != nil {
		logger.Error("Failed to generate JWT after passkey login", "error", err, "user_id", matchedUserID)
		Error(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	user, _, err := h.users.GetByID(ctx, matchedUserID)
	if err != nil {
		logger.Error("Failed to load user after passkey login", "error", err, "user_id", matchedUserID)
		Error(w, http.StatusInternalServerError, "Login failed")
		return
	}

	logger.Info("Passkey login success", "user_id", matchedUserID)
	JSON(w, http.StatusOK, models.AuthResponse{Token: token, User: *user})
}

// passkeyView is the JSON shape returned by the List endpoint.
type passkeyView struct {
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// List returns the caller's enrolled passkeys.
func (h *WebAuthnHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	creds, err := h.creds.ListByUser(ctx, userID)
	if err != nil {
		logger.Error("Failed to list passkeys", "error", err, "user_id", userID)
		Error(w, http.StatusInternalServerError, "Failed to list passkeys")
		return
	}

	out := make([]passkeyView, 0, len(creds))
	for _, c := range creds {
		out = append(out, passkeyView{
			ID:         c.ID,
			Name:       c.Name,
			CreatedAt:  c.CreatedAt,
			LastUsedAt: c.LastUsedAt,
		})
	}
	JSON(w, http.StatusOK, out)
}

// Delete removes one of the caller's enrolled passkeys.
func (h *WebAuthnHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		logger.Warn("Invalid passkey id in delete request", "raw_id", r.PathValue("id"))
		Error(w, http.StatusBadRequest, "Invalid passkey id")
		return
	}

	found, err := h.creds.Delete(ctx, userID, id)
	if err != nil {
		logger.Error("Failed to delete passkey", "error", err, "user_id", userID, "id", id)
		Error(w, http.StatusInternalServerError, "Failed to delete passkey")
		return
	}
	if !found {
		Error(w, http.StatusNotFound, "Passkey not found")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"message": "Passkey removed"})
}

// Rename updates the name of one of the caller's enrolled passkeys.
func (h *WebAuthnHandler) Rename(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		logger.Warn("Invalid passkey id in rename request", "raw_id", r.PathValue("id"))
		Error(w, http.StatusBadRequest, "Invalid passkey id")
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Invalid passkey rename body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Name) > maxPasskeyNameLength {
		logger.Warn("Passkey name too long", "length", len(req.Name))
		Error(w, http.StatusBadRequest, "Passkey name too long")
		return
	}

	found, err := h.creds.Rename(ctx, userID, id, req.Name)
	if err != nil {
		logger.Error("Failed to rename passkey", "error", err, "user_id", userID, "id", id)
		Error(w, http.StatusInternalServerError, "Failed to rename passkey")
		return
	}
	if !found {
		Error(w, http.StatusNotFound, "Passkey not found")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"message": "Passkey renamed"})
}

// displayName returns the user's first name when set, otherwise their email.
func displayName(u *models.User) string {
	if u.FirstName.Valid && u.FirstName.String != "" {
		return u.FirstName.String
	}
	return u.Email
}
