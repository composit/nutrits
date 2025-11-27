// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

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

// Register handles user registration (currently disabled).
func (h *AuthHandler) Register(_ context.Context, logger *slog.Logger, _ *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Registration attempt blocked - registration closed")

	return events.APIGatewayProxyResponse{
		StatusCode: http.StatusForbidden,
		Body:       jsonString(map[string]string{"error": "Registration is temporarily closed"}),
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
