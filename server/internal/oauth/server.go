package oauth

import (
	"context"
	"log/slog"
	"strings"
)

// PasswordVerifier resolves an email+password to a user id. Implemented in
// handler.go by an adapter over db.UsersStore + middleware.CheckPasswordHash.
type PasswordVerifier interface {
	VerifyPassword(ctx context.Context, email, password string) (userID int, err error)
}

// clientRepository is the subset of ClientStore the handlers use.
type clientRepository interface {
	Create(ctx context.Context, c Client) error
	Get(ctx context.Context, id string) (Client, error)
}

// grantRepository is the subset of GrantStore the handlers use.
type grantRepository interface {
	Create(ctx context.Context, in GrantInput) error
	ResolveAccess(ctx context.Context, accessHash string) (int, error)
	TakeRefresh(ctx context.Context, refreshHash string) (Grant, error)
}

// codeRepository is the subset of CodeStore the handlers use.
type codeRepository interface {
	Put(ctx context.Context, codeHash string, c AuthCode) error
	Take(ctx context.Context, codeHash string) (AuthCode, bool, error)
}

// Config holds the AS configuration.
type Config struct {
	Issuer string // full stage base URL, e.g. https://<id>.execute-api.us-east-1.amazonaws.com/prod
}

func (c Config) base() string                  { return strings.TrimRight(c.Issuer, "/") }
func (c Config) authorizationEndpoint() string { return c.base() + "/oauth/authorize" }
func (c Config) tokenEndpoint() string         { return c.base() + "/oauth/token" }
func (c Config) registrationEndpoint() string  { return c.base() + "/oauth/register" }
func (c Config) resource() string              { return c.base() + "/mcp" }

// Server wires config, stores, and the password verifier into HTTP handlers.
type Server struct {
	cfg        Config
	clientRepo clientRepository
	grantRepo  grantRepository
	codeRepo   codeRepository
	passwords  PasswordVerifier
	logger     *slog.Logger
}

// NewServer constructs a Server. The concrete stores satisfy the repository interfaces.
func NewServer(cfg Config, clients *ClientStore, grants *GrantStore, codes *CodeStore, passwords PasswordVerifier, logger *slog.Logger) *Server {
	return &Server{cfg: cfg, clientRepo: clients, grantRepo: grants, codeRepo: codes, passwords: passwords, logger: logger}
}
