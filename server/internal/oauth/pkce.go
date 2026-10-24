// Package oauth implements a self-hosted OAuth 2.1 authorization server used to
// authenticate MCP clients (e.g. claude.ai) to the /mcp endpoint.
package oauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// VerifyS256 reports whether codeVerifier hashes to codeChallenge under the PKCE
// S256 method (RFC 7636): BASE64URL(SHA256(verifier)) == challenge. Empty inputs
// never verify. Comparison is constant-time.
func VerifyS256(codeVerifier, codeChallenge string) bool {
	if codeVerifier == "" || codeChallenge == "" {
		return false
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(expected), []byte(codeChallenge)) == 1
}
