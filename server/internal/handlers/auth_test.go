package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	_ "github.com/lib/pq"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

func TestInviteCodeMatches(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
		ok   bool
	}{
		{"exact", "secret", "secret", true},
		{"trailing space", "secret ", "secret", true},
		{"leading space", " secret", "secret", true},
		{"tabs and newline", "\tsecret\n", "secret", true},
		{"padded env value", "secret", " secret ", true},
		{"wrong code", "nope", "secret", false},
		{"case differs", "Secret", "secret", false},
		{"inner space", "sec ret", "secret", false},
		{"prefix only", "secre", "secret", false},
		{"empty", "", "secret", false},
		{"whitespace only", "   ", "secret", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inviteCodeMatches(tt.got, tt.want); got != tt.ok {
				t.Errorf("inviteCodeMatches(%q, %q) = %v, want %v", tt.got, tt.want, got, tt.ok)
			}
		})
	}
}

// TestRegister_InviteCode drives the Register handler. The users store is
// backed by a closed *sql.DB, so a request that passes the invite check fails
// at the existing-user lookup with 500 instead of 403, without touching a
// real database.
func TestRegister_InviteCode(t *testing.T) {
	t.Setenv("INVITE_CODE", "secret")

	sqlDB, err := sql.Open("postgres", "host=127.0.0.1 dbname=unused sslmode=disable")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	h := NewAuthHandler(db.NewUsersStore(sqlDB))

	tests := []struct {
		name       string
		inviteCode string
		wantStatus int
	}{
		{"trailing space accepted", "secret ", http.StatusInternalServerError},
		{"leading space accepted", " secret", http.StatusInternalServerError},
		{"wrong code rejected", "wrong", http.StatusForbidden},
		{"padded wrong code rejected", " wrong ", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{
				"email":       "new@example.com",
				"password":    "Passw0rdOK",
				"invite_code": tt.inviteCode,
			})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(string(body)))
			rec := httptest.NewRecorder()

			h.Register(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus != http.StatusForbidden && strings.Contains(rec.Body.String(), "Invalid invite code") {
				t.Fatalf("valid padded code was rejected: %s", rec.Body.String())
			}
		})
	}
}
