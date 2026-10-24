package mcp

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// AuthMiddleware wraps the MCP handler with authentication.
type AuthMiddleware func(http.Handler) http.Handler

// NewHTTPHandler returns the MCP HTTP handler: the given auth middleware wrapping a
// stateless Streamable-HTTP MCP server exposing the log_meal tool.
func NewHTTPHandler(meals mealLogger, auth AuthMiddleware) http.Handler {
	srv := NewServer(meals)
	streamable := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	return auth(streamable)
}
