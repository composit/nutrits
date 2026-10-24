package oauth

import (
	"strings"
	"testing"
)

func TestNewSecretAndHash(t *testing.T) {
	tok, err := newSecret("nutrits_at_")
	if err != nil {
		t.Fatalf("newSecret: %v", err)
	}
	if !strings.HasPrefix(tok, "nutrits_at_") {
		t.Fatalf("missing prefix: %q", tok)
	}
	tok2, _ := newSecret("nutrits_at_")
	if tok == tok2 {
		t.Fatal("expected unique tokens")
	}
	h := hashSecret(tok)
	if h == tok || len(h) != 64 {
		t.Fatalf("expected 64-char hex hash distinct from token, got %q", h)
	}
	if hashSecret(tok) != h {
		t.Fatal("hash must be deterministic")
	}
}
