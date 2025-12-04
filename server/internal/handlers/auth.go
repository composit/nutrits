// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"unicode"

	"github.com/aws/aws-lambda-go/events"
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
// Requirements: min 8 chars, at least one uppercase, one lowercase, one digit.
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

// Register handles user registration.
func (h *AuthHandler) Register(_ context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("User registration attempt")

	var userReq models.UserRequest
	if err := json.Unmarshal([]byte(request.Body), &userReq); err != nil {
		logger.Error("Failed to unmarshal registration request", "error", err)
		return errorResponse(StatusBadRequest, "Invalid request body"), nil
	}

	// Validate required fields
	if userReq.Email == "" || userReq.Password == "" {
		logger.Warn("Missing required fields in registration")
		return errorResponse(StatusBadRequest, "Email and password are required"), nil
	}

	// Validate email format
	if !validateEmail(userReq.Email) {
		logger.Warn("Invalid email format", "email", userReq.Email)
		return errorResponse(StatusBadRequest, "Invalid email format"), nil
	}

	// Validate password strength
	if valid, errMsg := validatePassword(userReq.Password); !valid {
		logger.Warn("Weak password rejected", "email", userReq.Email)
		return errorResponse(StatusBadRequest, errMsg), nil
	}

	// Validate name lengths
	if len(userReq.FirstName) > maxNameLength || len(userReq.LastName) > maxNameLength {
		logger.Warn("Name too long", "email", userReq.Email)
		return errorResponse(StatusBadRequest, "Name must be less than 100 characters"), nil
	}

	// Validate invite code
	validInviteCode := getInviteCode()
	if validInviteCode == "" {
		logger.Error("INVITE_CODE environment variable not set")
		return errorResponse(StatusInternalError, "Registration is currently unavailable"), nil
	}
	if userReq.InviteCode != validInviteCode {
		logger.Warn("Invalid invite code", "email", userReq.Email)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusForbidden,
			Headers:    corsHeaders(),
			Body:       jsonString(map[string]string{"error": "Invalid invite code"}),
		}, nil
	}

	// Check if user already exists
	existingUser, _, err := h.usersStore.GetByEmail(userReq.Email)
	if err != nil && err != sql.ErrNoRows {
		logger.Error("Failed to check existing user", "error", err)
		return errorResponse(StatusInternalError, "Registration failed"), nil
	}
	if existingUser != nil {
		logger.Warn("Registration attempt with existing email", "email", userReq.Email)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusConflict,
			Headers:    corsHeaders(),
			Body:       jsonString(map[string]string{"error": "An account with this email already exists"}),
		}, nil
	}

	// Hash password
	passwordHash, err := middleware.HashPassword(userReq.Password)
	if err != nil {
		logger.Error("Failed to hash password", "error", err)
		return errorResponse(StatusInternalError, "Registration failed"), nil
	}

	// Create user
	user, err := h.usersStore.Create(userReq.Email, passwordHash, userReq.FirstName, userReq.LastName)
	if err != nil {
		logger.Error("Failed to create user", "error", err)
		return errorResponse(StatusInternalError, "Registration failed"), nil
	}

	// Generate JWT token
	token, err := middleware.GenerateJWT(user.ID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		return errorResponse(StatusInternalError, "Failed to generate token"), nil
	}

	logger.Info("User registered successfully", "user_id", user.ID, "email", user.Email)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusCreated,
		Headers:    corsHeaders(),
		Body:       jsonString(models.AuthResponse{Token: token, User: *user}),
	}, nil
}

// Login handles user authentication.
func (h *AuthHandler) Login(_ context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("User login attempt")

	var userReq models.UserRequest
	if err := json.Unmarshal([]byte(request.Body), &userReq); err != nil {
		logger.Error("Failed to unmarshal login request", "error", err)
		return errorResponse(StatusBadRequest, "Invalid request body"), nil
	}

	if userReq.Email == "" || userReq.Password == "" {
		logger.Warn("Missing credentials in login")
		return errorResponse(StatusBadRequest, "Email and password are required"), nil
	}

	// Get user from database
	user, passwordHash, err := h.usersStore.GetByEmail(userReq.Email)
	if err != nil {
		if err == sql.ErrNoRows {
			logger.Warn("Login attempt with non-existent email", "email", userReq.Email)
			return events.APIGatewayProxyResponse{
				StatusCode: http.StatusUnauthorized,
				Body:       jsonString(map[string]string{"error": "Invalid credentials"}),
			}, nil
		}
		logger.Error("Failed to query user", "error", err)
		return errorResponse(StatusInternalError, "Login failed"), nil
	}

	// Check password
	if !middleware.CheckPasswordHash(userReq.Password, passwordHash) {
		logger.Warn("Login attempt with incorrect password", "email", userReq.Email)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Body:       jsonString(map[string]string{"error": "Invalid credentials"}),
		}, nil
	}

	// Generate JWT token
	token, err := middleware.GenerateJWT(user.ID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		return errorResponse(StatusInternalError, "Failed to generate token"), nil
	}

	logger.Info("User logged in successfully", "user_id", user.ID, "email", user.Email)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(models.AuthResponse{Token: token, User: *user}),
	}, nil
}
