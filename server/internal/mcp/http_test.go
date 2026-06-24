package mcp

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// bearerRoundTripper injects a fixed Bearer token on every outgoing request.
type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (b *bearerRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(r)
}

func bearerClient(token string) *http.Client {
	return &http.Client{Transport: &bearerRoundTripper{token: token, base: http.DefaultTransport}}
}

func TestEndToEnd_LogMealOverHTTP(t *testing.T) {
	fake := &fakeMealLogger{mealID: 7}
	handler := NewHTTPHandler(fake, &fakeResolver{userID: 3}, slog.Default())
	ts := httptest.NewServer(handler)
	defer ts.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             ts.URL,
		HTTPClient:           bearerClient("nutrits_pat_test"),
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "log_meal",
		Arguments: validInput(),
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool returned error result: %+v", res.Content)
	}
	if !fake.called {
		t.Fatal("expected InsertCompleted to be called")
	}
	if fake.gotUserID != 3 {
		t.Fatalf("want meal logged as user 3, got %d", fake.gotUserID)
	}
	if fake.gotDescription != "oatmeal" {
		t.Fatalf("want description oatmeal, got %q", fake.gotDescription)
	}
}

func TestEndToEnd_Unauthorized(t *testing.T) {
	handler := NewHTTPHandler(&fakeMealLogger{}, &fakeResolver{}, slog.Default())
	ts := httptest.NewServer(handler)
	defer ts.Close()

	// No Authorization header -> the auth middleware should 401 before MCP.
	resp, err := http.Post(ts.URL, "application/json", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", resp.StatusCode)
	}
}

func TestEndToEnd_MissingNutrientRejected(t *testing.T) {
	fake := &fakeMealLogger{mealID: 1}
	handler := NewHTTPHandler(fake, &fakeResolver{userID: 3}, slog.Default())
	ts := httptest.NewServer(handler)
	defer ts.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             ts.URL,
		HTTPClient:           bearerClient("nutrits_pat_test"),
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	// potassium_mg is intentionally omitted — a required field per the inferred schema.
	args := map[string]any{
		"description": "oatmeal", "calories": 300.0, "protein_g": 10.0, "carbohydrates_g": 50.0,
		"fat_g": 5.0, "fiber_g": 8.0, "sugar_g": 1.0, "saturated_fat_g": 1.0, "sodium_mg": 0.0,
		"cholesterol_mg": 0.0, "vitamin_a_mcg": 0.0, "vitamin_c_mg": 0.0, "vitamin_d_mcg": 0.0,
		"calcium_mg": 20.0, "iron_mg": 2.0,
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "log_meal", Arguments: args})
	// SDK schema validation should reject the call before the handler runs: either CallTool
	// returns an error, or it returns a result flagged IsError.
	if err == nil && (res == nil || !res.IsError) {
		t.Fatalf("expected missing required nutrient to be rejected; err=%v res=%+v", err, res)
	}
	if fake.called {
		t.Fatal("InsertCompleted must not be called when a required field is missing")
	}
}
