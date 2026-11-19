// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

// Security constants
const (
	minPasswordLength = 8
	maxPasswordLength = 128
	maxEmailLength    = 254
	maxNameLength     = 100
)

// emailRegex validates email format per RFC 5322 (simplified)
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// AuthHandler handles authentication operations.
type AuthHandler struct {
	usersStore *db.UsersStore
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(usersStore *db.UsersStore) *AuthHandler {
	return &AuthHandler{
		usersStore: usersStore,
	}
}

// validateEmail checks if the email format is valid.
func validateEmail(email string) bool {
	if len(email) > maxEmailLength {
		return false
	}
	return emailRegex.MatchString(email)
}

// validatePassword checks password strength requirements.
func validatePassword(password string) (bool, string) {
	if len(password) < minPasswordLength {
		return false, "Password must be at least 8 characters long"
	}
	if len(password) > maxPasswordLength {
		return false, "Password must be less than 128 characters"
	}

	var hasUpper, hasLower, hasDigit bool
	for _, c := range password {
		switch {
		case unicode.IsUpper(c):
			hasUpper = true
		case unicode.IsLower(c):
			hasLower = true
		case unicode.IsDigit(c):
			hasDigit = true
		}
	}

	if !hasUpper {
		return false, "Password must contain at least one uppercase letter"
	}
	if !hasLower {
		return false, "Password must contain at least one lowercase letter"
	}
	if !hasDigit {
		return false, "Password must contain at least one digit"
	}

	return true, ""
}

// getInviteCode retrieves the invite code from environment variable.
func getInviteCode() string {
	return os.Getenv("INVITE_CODE")
}

// inviteCodeMatches reports whether got equals want, ignoring surrounding
// whitespace (mobile keyboards often append a space). The comparison is
// constant-time and stays case-sensitive.
func inviteCodeMatches(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(strings.TrimSpace(want))) == 1
}

// Register handles user registration.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	logger := middleware.GetLogger(r.Context())
	logger.Info("User registration attempt")

	var userReq models.UserRequest
	if err := json.NewDecoder(r.Body).Decode(&userReq); err != nil {
		logger.Error("Failed to unmarshal registration request", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if userReq.Email == "" || userReq.Password == "" {
		logger.Warn("Missing required fields in registration")
		Error(w, http.StatusBadRequest, "Email and password are required")
		return
	}

	if !validateEmail(userReq.Email) {
		logger.Warn("Invalid email format", "email", userReq.Email)
		Error(w, http.StatusBadRequest, "Invalid email format")
		return
	}

	if valid, errMsg := validatePassword(userReq.Password); !valid {
		logger.Warn("Weak password rejected", "email", userReq.Email)
		Error(w, http.StatusBadRequest, errMsg)
		return
	}

	if len(userReq.FirstName) > maxNameLength || len(userReq.LastName) > maxNameLength {
		logger.Warn("Name too long", "email", userReq.Email)
		Error(w, http.StatusBadRequest, "Name must be less than 100 characters")
		return
	}

	validInviteCode := getInviteCode()
	if validInviteCode == "" {
		logger.Error("INVITE_CODE environment variable not set")
		Error(w, http.StatusInternalServerError, "Registration is currently unavailable")
		return
	}
	if !inviteCodeMatches(userReq.InviteCode, validInviteCode) {
		logger.Warn("Invalid invite code", "email", userReq.Email)
		Error(w, http.StatusForbidden, "Invalid invite code")
		return
	}

	existingUser, _, err := h.usersStore.GetByEmail(userReq.Email)
	if err != nil && err != sql.ErrNoRows {
		logger.Error("Failed to check existing user", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	if existingUser != nil {
		logger.Warn("Registration attempt with existing email", "email", userReq.Email)
		Error(w, http.StatusConflict, "An account with this email already exists")
		return
	}

	passwordHash, err := middleware.HashPassword(userReq.Password)
	if err != nil {
		logger.Error("Failed to hash password", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	user, err := h.usersStore.Create(userReq.Email, passwordHash, userReq.FirstName, userReq.LastName)
	if err != nil {
		logger.Error("Failed to create user", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}

	token, err := middleware.GenerateJWT(user.ID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	logger.Info("User registered successfully", "user_id", user.ID, "email", user.Email)
	JSON(w, http.StatusCreated, models.AuthResponse{Token: token, User: *user})
}

// Login handles user authentication.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	logger := middleware.GetLogger(r.Context())
	logger.Info("User login attempt")

	var userReq models.UserRequest
	if err := json.NewDecoder(r.Body).Decode(&userReq); err != nil {
		logger.Error("Failed to unmarshal login request", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if userReq.Email == "" || userReq.Password == "" {
		logger.Warn("Missing credentials in login")
		Error(w, http.StatusBadRequest, "Email and password are required")
		return
	}

	user, passwordHash, err := h.usersStore.GetByEmail(userReq.Email)
	if err != nil {
		if err == sql.ErrNoRows {
			logger.Warn("Login attempt with non-existent email", "email", userReq.Email)
			Error(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		logger.Error("Failed to query user", "error", err)
		Error(w, http.StatusInternalServerError, "Login failed")
		return
	}

	if !middleware.CheckPasswordHash(userReq.Password, passwordHash) {
		logger.Warn("Login attempt with incorrect password", "email", userReq.Email)
		Error(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	token, err := middleware.GenerateJWT(user.ID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	logger.Info("User logged in successfully", "user_id", user.ID, "email", user.Email)
	JSON(w, http.StatusOK, models.AuthResponse{Token: token, User: *user})
}
