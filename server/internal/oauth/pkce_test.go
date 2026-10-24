package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func challengeFor(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestVerifyS256(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	if !VerifyS256(verifier, challengeFor(verifier)) {
		t.Fatal("expected matching verifier/challenge to verify")
	}
	if VerifyS256(verifier, challengeFor("different")) {
		t.Fatal("expected mismatched challenge to fail")
	}
	if VerifyS256("", "") {
		t.Fatal("expected empty verifier to fail")
	}
}
