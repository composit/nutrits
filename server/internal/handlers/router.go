// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// Router handles HTTP request routing.
type Router struct {
	mux    *http.ServeMux
	logger *slog.Logger
}

// NewRouter creates a new Router with all handlers configured.
func NewRouter(
	logger *slog.Logger,
	mealsHandler *MealsHandler,
	chatHandler *ChatHandler,
	authHandler *AuthHandler,
	jobsHandler *JobsHandler,
	goalsHandler *GoalsHandler,
	uploadsHandler *UploadsHandler,
	describeHandler *DescribeHandler,
	mealImageHandler *MealImageHandler,
	tokensHandler *TokensHandler,
	webAuthnHandler *WebAuthnHandler,
	mcpHandler http.Handler,
) *Router {
	mux := http.NewServeMux()
	r := &Router{mux: mux, logger: logger}

	// Public routes (no auth required)
	mux.HandleFunc("POST /register", authHandler.Register)
	mux.HandleFunc("POST /login", authHandler.Login)
	mux.HandleFunc("POST /webauthn/login/begin", webAuthnHandler.LoginBegin)
	mux.HandleFunc("POST /webauthn/login/finish", webAuthnHandler.LoginFinish)

	// Protected routes (auth required)
	mux.Handle("POST /analyze-meal", middleware.Auth(http.HandlerFunc(mealsHandler.AnalyzeMeal)))
	mux.Handle("GET /meals", middleware.Auth(http.HandlerFunc(mealsHandler.GetMealHistory)))
	mux.Handle("DELETE /meals", middleware.Auth(http.HandlerFunc(mealsHandler.DeleteMeal)))
	mux.Handle("POST /meals/reanalyze", middleware.Auth(http.HandlerFunc(mealsHandler.ReanalyzeMeal)))
	mux.Handle("POST /chat-meals", middleware.Auth(http.HandlerFunc(chatHandler.ChatMealHistory)))
	mux.Handle("GET /jobs/{jobId}", middleware.Auth(http.HandlerFunc(jobsHandler.GetJobStatus)))
	mux.Handle("GET /user/goals", middleware.Auth(http.HandlerFunc(goalsHandler.GetGoals)))
	mux.Handle("PUT /user/goals", middleware.Auth(http.HandlerFunc(goalsHandler.UpdateGoals)))
	mux.Handle("POST /uploads/meal-image", middleware.Auth(http.HandlerFunc(uploadsHandler.RequestUpload)))
	mux.Handle("POST /describe-meal-image", middleware.Auth(http.HandlerFunc(describeHandler.Describe)))
	mux.Handle("GET /meals/{id}/image-url", middleware.Auth(http.HandlerFunc(mealImageHandler.GetImageURL)))

	// API token management (JWT-protected; used to mint MCP credentials).
	mux.Handle("POST /user/api-tokens", middleware.Auth(http.HandlerFunc(tokensHandler.Create)))
	mux.Handle("GET /user/api-tokens", middleware.Auth(http.HandlerFunc(tokensHandler.List)))
	mux.Handle("DELETE /user/api-tokens/{id}", middleware.Auth(http.HandlerFunc(tokensHandler.Delete)))

	// Passkey (WebAuthn) management (JWT-protected).
	mux.Handle("POST /webauthn/register/begin", middleware.Auth(http.HandlerFunc(webAuthnHandler.RegisterBegin)))
	mux.Handle("POST /webauthn/register/finish", middleware.Auth(http.HandlerFunc(webAuthnHandler.RegisterFinish)))
	mux.Handle("GET /webauthn/credentials", middleware.Auth(http.HandlerFunc(webAuthnHandler.List)))
	mux.Handle("PATCH /webauthn/credentials/{id}", middleware.Auth(http.HandlerFunc(webAuthnHandler.Rename)))
	mux.Handle("DELETE /webauthn/credentials/{id}", middleware.Auth(http.HandlerFunc(webAuthnHandler.Delete)))

	// MCP server. No method prefix so the SDK handler dispatches POST/GET itself;
	// authentication is handled inside mcpHandler via a Bearer API token (not JWT).
	mux.Handle("/mcp", mcpHandler)

	return r
}

// ServeHTTP implements http.Handler.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	// Handle CORS preflight
	if req.Method == http.MethodOptions {
		HandleCORS(w, req)
		return
	}

	// Apply request logger middleware
	handler := middleware.RequestLogger(r.logger)(r.mux)
	handler.ServeHTTP(w, req)
}

// Handler returns the router as an http.Handler.
func (r *Router) Handler() http.Handler {
	return r
}

// methodPath extracts method and path for routing decisions.
// This is a helper for handlers that need to check the request method.
func methodPath(r *http.Request) (method, path string) {
	return r.Method, r.URL.Path
}

// pathParam extracts a path parameter from the URL.
// For paths like /jobs/{jobId}, call pathParam(r, "jobId").
func pathParam(r *http.Request, name string) string {
	// Go 1.22+ stores path parameters in the request
	return r.PathValue(name)
}

// queryParam extracts a query parameter from the URL.
func queryParam(r *http.Request, name string) string {
	return r.URL.Query().Get(name)
}

// hasPrefix checks if the request path has the given prefix.
func hasPrefix(r *http.Request, prefix string) bool {
	return strings.HasPrefix(r.URL.Path, prefix)
}
