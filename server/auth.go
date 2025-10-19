// auth.go contains authentication and authorization logic.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// withAuth is a middleware that validates JWT tokens before proceeding
func (h *Handler) withAuth(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest, handler func(context.Context, *slog.Logger, *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error)) (events.APIGatewayProxyResponse, error) {
	authHeader := request.Headers["Authorization"]
	if authHeader == "" {
		authHeader = request.Headers["authorization"] // case insensitive fallback
	}

	if authHeader == "" {
		logger.Warn("Missing authorization header")
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Authorization header required"}),
		}, nil
	}

	tokenString := strings.TrimPrefix(authHeader, "Bearer ")
	if tokenString == authHeader {
		logger.Warn("Invalid authorization header format")
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Bearer token required"}),
		}, nil
	}

	userID, err := validateJWT(tokenString)
	if err != nil {
		logger.Warn("Invalid JWT token", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Invalid token"}),
		}, nil
	}

	// Add user ID to context
	ctx = withUserID(ctx, userID)
	logger = logger.With("user_id", userID)

	return handler(ctx, logger, request)
}

// register handles user registration (currently disabled)
func (h *Handler) register(_ context.Context, logger *slog.Logger, _ *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Registration attempt blocked - registration closed")

	return events.APIGatewayProxyResponse{
		StatusCode: http.StatusForbidden,
		Body:       jsonString(map[string]string{"error": "Registration is temporarily closed"}),
	}, nil
}

// login handles user authentication
func (h *Handler) login(_ context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("User login attempt")

	var userReq UserRequest
	if err := json.Unmarshal([]byte(request.Body), &userReq); err != nil {
		logger.Error("Failed to unmarshal login request", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Invalid request body"}),
		}, nil
	}

	if userReq.Email == "" || userReq.Password == "" {
		logger.Warn("Missing credentials in login")
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Email and password are required"}),
		}, nil
	}

	// Get user from database
	var user User
	var passwordHash string
	err := h.db.QueryRow(`
		SELECT id, email, password_hash, first_name, last_name, created_at
		FROM users WHERE email = $1`,
		userReq.Email,
	).Scan(&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName, &user.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			logger.Warn("Login attempt with non-existent email", "email", userReq.Email)
			return events.APIGatewayProxyResponse{
				StatusCode: http.StatusUnauthorized,
				Body:       jsonString(map[string]string{"error": "Invalid credentials"}),
			}, nil
		}
		logger.Error("Failed to query user", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Login failed"}),
		}, nil
	}

	// Check password
	if !checkPasswordHash(userReq.Password, passwordHash) {
		logger.Warn("Login attempt with incorrect password", "email", userReq.Email)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Body:       jsonString(map[string]string{"error": "Invalid credentials"}),
		}, nil
	}

	// Generate JWT token
	token, err := generateJWT(user.ID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to generate token"}),
		}, nil
	}

	logger.Info("User logged in successfully", "user_id", user.ID, "email", user.Email)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(AuthResponse{Token: token, User: user}),
	}, nil
}

// generateJWT creates a JWT token for a user
func generateJWT(userID int) (string, error) {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return "", errors.New("JWT_SECRET not set")
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
		"iat":     time.Now().Unix(),
	})

	return token.SignedString([]byte(jwtSecret))
}

// validateJWT validates a JWT token and returns the user ID
func validateJWT(tokenString string) (int, error) {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return 0, errors.New("JWT_SECRET not set")
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(jwtSecret), nil
	})
	if err != nil {
		return 0, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		if userID, ok := claims["user_id"].(float64); ok {
			return int(userID), nil
		}
	}

	return 0, ErrInvalidToken
}

// checkPasswordHash checks if a password matches a hash
func checkPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
