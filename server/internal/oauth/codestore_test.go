package oauth

import (
	"strconv"
	"testing"
	"time"
)

func TestCodeExpired(t *testing.T) {
	if !codeExpired("not-a-number") {
		t.Fatal("unparseable ttl must fail closed (treated as expired)")
	}
	if !codeExpired("1") { // unix epoch 1 is far in the past
		t.Fatal("past ttl should be expired")
	}
	future := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	if codeExpired(future) {
		t.Fatal("future ttl should not be expired")
	}
}
