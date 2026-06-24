package mcp

import (
	"log/slog"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewHTTPHandler returns the full MCP HTTP handler: Bearer-token auth wrapping a stateless
// Streamable-HTTP MCP server that exposes the log_meal tool. The same server instance is
// reused across requests; per-request identity flows through the request context.
func NewHTTPHandler(meals mealLogger, tokens tokenResolver, logger *slog.Logger) http.Handler {
	srv := NewServer(meals)
	streamable := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	return TokenAuth(tokens, logger)(streamable)
}
