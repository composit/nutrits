package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

const maxTokenNameLength = 100

// tokenManager is the subset of db.TokenStore these handlers depend on.
type tokenManager interface {
	CreateToken(ctx context.Context, userID int, name string) (string, int, error)
	ListTokens(ctx context.Context, userID int) ([]db.TokenInfo, error)
	RevokeToken(ctx context.Context, userID, id int) (bool, error)
}

// TokensHandler manages the per-user API tokens used to authenticate to the MCP server.
type TokensHandler struct {
	tokens tokenManager
}

// NewTokensHandler creates a new TokensHandler.
func NewTokensHandler(tokens tokenManager) *TokensHandler {
	return &TokensHandler{tokens: tokens}
}

type createTokenRequest struct {
	Name string `json:"name"`
}

// Create mints a new API token and returns the plaintext exactly once.
func (h *TokensHandler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	var req createTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Invalid create-token request body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Name) > maxTokenNameLength {
		logger.Warn("Token name too long", "length", len(req.Name))
		Error(w, http.StatusBadRequest, "Token name too long")
		return
	}

	plaintext, id, err := h.tokens.CreateToken(ctx, userID, req.Name)
	if err != nil {
		logger.Error("Failed to create API token", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to create token")
		return
	}
	JSON(w, http.StatusCreated, map[string]any{"token": plaintext, "id": id, "name": req.Name})
}

// List returns the caller's tokens (metadata only — never the secret).
func (h *TokensHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	tokens, err := h.tokens.ListTokens(ctx, userID)
	if err != nil {
		logger.Error("Failed to list API tokens", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list tokens")
		return
	}
	JSON(w, http.StatusOK, tokens)
}

// Delete revokes one of the caller's tokens.
func (h *TokensHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		logger.Warn("Invalid token id in delete request", "raw_id", r.PathValue("id"))
		Error(w, http.StatusBadRequest, "Invalid token id")
		return
	}
	found, err := h.tokens.RevokeToken(ctx, userID, id)
	if err != nil {
		logger.Error("Failed to revoke API token", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to revoke token")
		return
	}
	if !found {
		Error(w, http.StatusNotFound, "Token not found")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"message": "Token revoked"})
}
