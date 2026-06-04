# Multi-Provider Nutrition MCP — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the single-provider `usda-mcp` Lambda with a new `nutrition-mcp` Lambda that exposes barcode lookup and name search to the Bedrock agent, routes deterministically across USDA / Open Food Facts / FatSecret, and normalizes responses into one schema.

**Architecture:** One new Go Lambda (`server/cmd/nutrition-mcp`) wraps three provider clients (`server/internal/nutrition/providers/{usda,off,fatsecret}`) behind a router (`server/internal/nutrition/router.go`) that picks an ordered chain of providers per (tool, hint), falls through on low-confidence results, and caches successful responses in a new DynamoDB table. The main `bedrock_processor` Lambda picks the Bedrock action group ARN + OpenAPI schema based on a single env var (`MCP_LAMBDA_ARN`) so cutover and rollback are one-variable changes.

**Tech Stack:** Go 1.25, `aws-sdk-go-v2` (DynamoDB, Secrets Manager, Bedrock agent runtime), `aws-lambda-go`, stdlib `net/http` + `httptest` for clients and tests, `slog` for logging, AWS Lambda `provided.al2` runtime.

**Spec:** [`docs/superpowers/specs/2026-06-04-multi-provider-nutrition-mcp-design.md`](../specs/2026-06-04-multi-provider-nutrition-mcp-design.md)

---

## Conventions for every task

- Working directory is `server/` unless stated otherwise. All Go commands run from there.
- Each task ends with a single `git commit`. Never `git add -A` — name files explicitly.
- Test commands assume the worktree's `nutrition-providers` branch.
- `slog.Logger` is plumbed through every function as a parameter, not pulled from a global. `context.Context` is the first parameter on every function that does I/O.
- HTTP clients are created with explicit `Timeout` set; do not use `http.DefaultClient`.

## File structure

Files this plan creates or modifies:

| Path | Responsibility |
|---|---|
| `server/internal/nutrition/schema.go` | `NormalizedFood`, response envelopes, confidence scoring |
| `server/internal/nutrition/schema_test.go` | Schema + confidence tests |
| `server/internal/nutrition/providers/usda/usda.go` | USDA client, response → `NormalizedFood` mapping |
| `server/internal/nutrition/providers/usda/usda_test.go` | USDA client unit tests with `httptest` |
| `server/internal/nutrition/providers/usda/testdata/*.json` | Captured USDA response fixtures |
| `server/internal/nutrition/providers/usda/integration_test.go` | Live USDA test (`-tags integrationTest`) |
| `server/internal/nutrition/providers/off/off.go` | Open Food Facts client (barcode + search) |
| `server/internal/nutrition/providers/off/off_test.go` | OFF client unit tests |
| `server/internal/nutrition/providers/off/testdata/*.json` | Captured OFF response fixtures |
| `server/internal/nutrition/providers/off/integration_test.go` | Live OFF test |
| `server/internal/nutrition/providers/fatsecret/fatsecret.go` | FatSecret client + OAuth token cache + IP-error detection |
| `server/internal/nutrition/providers/fatsecret/fatsecret_test.go` | FS client unit tests (incl. token refresh, IP error path) |
| `server/internal/nutrition/providers/fatsecret/testdata/*.json` | Captured FS response fixtures |
| `server/internal/nutrition/providers/fatsecret/integration_test.go` | Live FS test |
| `server/internal/nutrition/router.go` | Routing table, sequential-with-early-exit, timeouts, dedup |
| `server/internal/nutrition/router_test.go` | Router tests with mocked providers |
| `server/internal/nutrition/cache.go` | DynamoDB Get/Put with TTL, cache-write rule |
| `server/internal/nutrition/cache_test.go` | Cache tests with a faked DynamoDB client interface |
| `server/cmd/nutrition-mcp/main.go` | Lambda entry: Bedrock request decoding, tool dispatch, env wiring |
| `server/cmd/nutrition-mcp/main_test.go` | End-to-end handler tests with mocked providers |
| `server/internal/ai/schema.go` | Add `getNutritionMCPSchema()` for the new tool surface |
| `server/internal/ai/bedrock.go` | Replace hard-wired action-group with `MCP_LAMBDA_ARN`-driven selector |
| `server/internal/ai/bedrock_test.go` | Test the action-group selection logic |
| `.build.yml` | Add a build step + S3 upload + Lambda update for `nutrition-mcp` |
| `docs/superpowers/runbooks/2026-06-04-nutrition-mcp-rollout.md` | Operator runbook for the sibling-repo infra changes + pre-cutover checklist |

Files this plan removes (final task only):

| Path | Why |
|---|---|
| `server/cmd/usda-mcp/` | Replaced by `nutrition-mcp` after prod soak |

---

## Task 1: Capture API response fixtures into testdata

Live API responses captured into JSON files. Every provider unit test serves these via `httptest.Server` so tests don't depend on network.

**Files:**
- Create: `server/internal/nutrition/providers/usda/testdata/search_apple.json`
- Create: `server/internal/nutrition/providers/usda/testdata/food_apple_detail.json`
- Create: `server/internal/nutrition/providers/usda/testdata/search_empty.json`
- Create: `server/internal/nutrition/providers/usda/testdata/search_branded_cheerios.json`
- Create: `server/internal/nutrition/providers/usda/testdata/food_branded_cheerios_detail.json`
- Create: `server/internal/nutrition/providers/off/testdata/barcode_nutella.json`
- Create: `server/internal/nutrition/providers/off/testdata/barcode_notfound.json`
- Create: `server/internal/nutrition/providers/off/testdata/search_chicken.json`
- Create: `server/internal/nutrition/providers/fatsecret/testdata/oauth_token.json`
- Create: `server/internal/nutrition/providers/fatsecret/testdata/oauth_invalid_scope.json`
- Create: `server/internal/nutrition/providers/fatsecret/testdata/search_apple.json`
- Create: `server/internal/nutrition/providers/fatsecret/testdata/food_detail.json`
- Create: `server/internal/nutrition/providers/fatsecret/testdata/barcode_notfound.json`
- Create: `server/internal/nutrition/providers/fatsecret/testdata/error_invalid_ip.json`

- [ ] **Step 1: Make all testdata directories**

```bash
mkdir -p server/internal/nutrition/providers/usda/testdata
mkdir -p server/internal/nutrition/providers/off/testdata
mkdir -p server/internal/nutrition/providers/fatsecret/testdata
```

- [ ] **Step 2: Capture USDA search + detail for "apple" (generic FNDDS)**

```bash
USDA_KEY='<key>'  # operator pastes from pass

curl -sS -H "X-Api-Key: $USDA_KEY" \
  'https://api.nal.usda.gov/fdc/v1/foods/search?query=apple&pageSize=3' \
  > server/internal/nutrition/providers/usda/testdata/search_apple.json

# Extract the top fdcId from search_apple.json, then:
FDC_ID=$(jq '.foods[0].fdcId' server/internal/nutrition/providers/usda/testdata/search_apple.json)
curl -sS -H "X-Api-Key: $USDA_KEY" \
  "https://api.nal.usda.gov/fdc/v1/food/$FDC_ID" \
  > server/internal/nutrition/providers/usda/testdata/food_apple_detail.json
```

Verify the file isn't empty and is valid JSON:
```bash
jq '.foods | length' server/internal/nutrition/providers/usda/testdata/search_apple.json    # → 3 (or more)
jq '.fdcId' server/internal/nutrition/providers/usda/testdata/food_apple_detail.json        # → number
```

- [ ] **Step 3: Capture USDA empty-result fixture**

```bash
curl -sS -H "X-Api-Key: $USDA_KEY" \
  'https://api.nal.usda.gov/fdc/v1/foods/search?query=zzzzzznonexistentfood&pageSize=3' \
  > server/internal/nutrition/providers/usda/testdata/search_empty.json
```

Verify:
```bash
jq '.foods | length' server/internal/nutrition/providers/usda/testdata/search_empty.json    # → 0
```

- [ ] **Step 4: Capture USDA branded search + detail (Cheerios)**

```bash
curl -sS -H "X-Api-Key: $USDA_KEY" \
  'https://api.nal.usda.gov/fdc/v1/foods/search?query=cheerios&pageSize=3&dataType=Branded' \
  > server/internal/nutrition/providers/usda/testdata/search_branded_cheerios.json

FDC_ID=$(jq '.foods[0].fdcId' server/internal/nutrition/providers/usda/testdata/search_branded_cheerios.json)
curl -sS -H "X-Api-Key: $USDA_KEY" \
  "https://api.nal.usda.gov/fdc/v1/food/$FDC_ID" \
  > server/internal/nutrition/providers/usda/testdata/food_branded_cheerios_detail.json
```

- [ ] **Step 5: Capture OFF barcode (Nutella, has data) and not-found**

```bash
curl -sS 'https://world.openfoodfacts.org/api/v2/product/3017620422003.json' \
  > server/internal/nutrition/providers/off/testdata/barcode_nutella.json

curl -sS 'https://world.openfoodfacts.org/api/v2/product/000000000000.json' \
  > server/internal/nutrition/providers/off/testdata/barcode_notfound.json
```

Verify:
```bash
jq '.status' server/internal/nutrition/providers/off/testdata/barcode_nutella.json     # → 1
jq '.status' server/internal/nutrition/providers/off/testdata/barcode_notfound.json    # → 0
```

- [ ] **Step 6: Capture OFF search**

```bash
curl -sS 'https://search.openfoodfacts.org/search?q=chicken+breast&page_size=3' \
  > server/internal/nutrition/providers/off/testdata/search_chicken.json
```

- [ ] **Step 7: Capture FatSecret OAuth token responses**

(IP must be allowlisted in the FatSecret developer console first.)

```bash
FS_CLIENT='<client_id>'  # operator pastes from pass
FS_SECRET='<client_secret>'

# Success case
curl -sS -X POST 'https://oauth.fatsecret.com/connect/token' \
  -u "$FS_CLIENT:$FS_SECRET" \
  -d 'grant_type=client_credentials&scope=basic' \
  > server/internal/nutrition/providers/fatsecret/testdata/oauth_token.json

# Invalid-scope error case (for negative path testing)
curl -sS -X POST 'https://oauth.fatsecret.com/connect/token' \
  -u "$FS_CLIENT:$FS_SECRET" \
  -d 'grant_type=client_credentials&scope=barcode' \
  > server/internal/nutrition/providers/fatsecret/testdata/oauth_invalid_scope.json
```

Verify:
```bash
jq '.access_token | length' server/internal/nutrition/providers/fatsecret/testdata/oauth_token.json   # → > 0
jq '.error' server/internal/nutrition/providers/fatsecret/testdata/oauth_invalid_scope.json           # → "invalid_scope"
```

- [ ] **Step 8: Capture FatSecret search + detail + barcode-not-found**

```bash
FS_TOKEN=$(jq -r '.access_token' server/internal/nutrition/providers/fatsecret/testdata/oauth_token.json)

curl -sS -H "Authorization: Bearer $FS_TOKEN" \
  'https://platform.fatsecret.com/rest/server.api?method=foods.search&search_expression=apple&format=json&max_results=3' \
  > server/internal/nutrition/providers/fatsecret/testdata/search_apple.json

# Pull a food_id from search and fetch detail
FOOD_ID=$(jq -r '.foods.food[0].food_id' server/internal/nutrition/providers/fatsecret/testdata/search_apple.json)
curl -sS -H "Authorization: Bearer $FS_TOKEN" \
  "https://platform.fatsecret.com/rest/server.api?method=food.get.v4&food_id=$FOOD_ID&format=json" \
  > server/internal/nutrition/providers/fatsecret/testdata/food_detail.json

# Barcode that won't match anything
curl -sS -H "Authorization: Bearer $FS_TOKEN" \
  'https://platform.fatsecret.com/rest/server.api?method=food.find_id_for_barcode&barcode=0000000000000&format=json' \
  > server/internal/nutrition/providers/fatsecret/testdata/barcode_notfound.json
```

- [ ] **Step 9: Hand-craft the FatSecret invalid-IP error fixture**

This response cannot be re-captured at will (it requires hitting from a non-allowlisted IP). The known shape from the brainstorming session is recorded directly:

Create `server/internal/nutrition/providers/fatsecret/testdata/error_invalid_ip.json`:

```json
{
  "error": {
    "code": 21,
    "message": "Invalid IP address detected:  '203.0.113.42'"
  }
}
```

- [ ] **Step 10: Redact tokens and verify no credentials leaked into fixtures**

The captured `oauth_token.json` contains a real (short-lived) `access_token`. The tests don't care about its value — they only assert the client passes it through as a Bearer header. Redact it before commit:

```bash
sed -i 's/"access_token":"[^"]*"/"access_token":"test-token-redacted"/' \
  server/internal/nutrition/providers/fatsecret/testdata/oauth_token.json
jq '.access_token' server/internal/nutrition/providers/fatsecret/testdata/oauth_token.json
# → "test-token-redacted"
```

Then scan for any remaining long hex/base64 blob that could be a credential:

```bash
grep -REn '[A-Za-z0-9_-]{30,}' server/internal/nutrition/providers/*/testdata/ \
  | grep -v test-token-redacted \
  || echo "clean"
```

Expected: lines reported are either OFF/USDA product descriptions or `code` ints, NOT opaque hex/base64 strings. If anything looks credential-shaped, rotate the credentials and recapture.

- [ ] **Step 11: Commit**

```bash
git add server/internal/nutrition/providers/usda/testdata \
        server/internal/nutrition/providers/off/testdata \
        server/internal/nutrition/providers/fatsecret/testdata
git commit -m "test: capture nutrition API response fixtures"
```

---

## Task 2: NormalizedFood schema and response envelopes

The shared types every provider maps into.

**Files:**
- Create: `server/internal/nutrition/schema.go`
- Create: `server/internal/nutrition/schema_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/nutrition/schema_test.go`:

```go
package nutrition_test

import (
	"encoding/json"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

func TestNormalizedFood_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	in := nutrition.NormalizedFood{
		Source:    nutrition.SourceUSDA,
		SourceID:  "171688",
		Name:      "Apple, raw",
		FoodType:  nutrition.FoodTypeGeneric,
		Nutrition: nutrition.Nutrients{Kcal: ptr(52.0), ProteinG: ptr(0.26), CarbsG: ptr(13.8), FatG: ptr(0.17)},
		Confidence: nutrition.ConfidenceMedium,
		MatchScore: 0.85,
	}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var out nutrition.NormalizedFood
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.SourceID != in.SourceID || *out.Nutrition.Kcal != 52.0 {
		t.Fatalf("round-trip mismatch: got %+v", out)
	}
}

func ptr[T any](v T) *T { return &v }
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/nutrition/...
```

Expected: FAIL with `undefined: nutrition.NormalizedFood` (or similar).

- [ ] **Step 3: Write minimal schema**

Create `server/internal/nutrition/schema.go`:

```go
// Package nutrition defines the normalized data types and routing logic
// for multi-provider nutrition lookups.
package nutrition

// Source identifies which upstream provider produced a result.
type Source string

const (
	SourceUSDA      Source = "usda"
	SourceOFF       Source = "off"
	SourceFatSecret Source = "fatsecret"
)

// FoodType classifies the kind of food a result represents.
type FoodType string

const (
	FoodTypeGeneric    FoodType = "generic"
	FoodTypeBranded    FoodType = "branded"
	FoodTypeRestaurant FoodType = "restaurant"
	FoodTypeUnknown    FoodType = "unknown"
)

// Confidence is the router's quality grade for a single result.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// Hint steers the router for searchByName when the agent has context.
type Hint string

const (
	HintNone       Hint = ""
	HintGeneric    Hint = "generic"
	HintBranded    Hint = "branded"
	HintRestaurant Hint = "restaurant"
)

// Nutrients holds the seven confidence-affecting fields plus optional saturated fat,
// all in per-100g units when used inside NormalizedFood.Nutrition or in serving units
// when used inside Serving.Nutrition.
type Nutrients struct {
	Kcal           *float64 `json:"kcal"`
	ProteinG       *float64 `json:"protein_g"`
	CarbsG         *float64 `json:"carbs_g"`
	FatG           *float64 `json:"fat_g"`
	FiberG         *float64 `json:"fiber_g"`
	SugarsG        *float64 `json:"sugars_g"`
	SodiumMg       *float64 `json:"sodium_mg"`
	SaturatedFatG  *float64 `json:"saturated_fat_g"`
}

// Serving represents an "as packaged" or natural-unit serving.
type Serving struct {
	Description string    `json:"description"`
	Grams       *float64  `json:"grams"`
	Nutrition   Nutrients `json:"nutrition"`
}

// NormalizedFood is the unified shape every provider's response is mapped into.
type NormalizedFood struct {
	Source     Source     `json:"source"`
	SourceID   string     `json:"source_id"`
	Name       string     `json:"name"`
	Brand      string     `json:"brand,omitempty"`
	FoodType   FoodType   `json:"food_type"`
	Barcode    string     `json:"barcode,omitempty"`
	Nutrition  Nutrients  `json:"nutrition_per_100g"`
	Serving    *Serving   `json:"serving"`
	Confidence Confidence `json:"confidence"`
	MatchScore float64    `json:"match_score"`
}

// BarcodeResponse is the lookupByBarcode tool envelope.
type BarcodeResponse struct {
	Food            *NormalizedFood `json:"food"`
	ProvidersTried  []Source        `json:"providers_tried"`
	Degraded        bool            `json:"degraded"`
}

// SearchResponse is the searchByName tool envelope.
type SearchResponse struct {
	Foods       []NormalizedFood `json:"foods"`
	ProviderMix map[Source]int   `json:"provider_mix"`
	Degraded    bool             `json:"degraded"`
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/nutrition/...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/schema.go server/internal/nutrition/schema_test.go
git commit -m "feat(nutrition): normalized schema and response envelopes"
```

---

## Task 3: Confidence scoring

Pure function over a `NormalizedFood`'s populated fields.

**Files:**
- Modify: `server/internal/nutrition/schema.go` (add `ScoreConfidence`)
- Modify: `server/internal/nutrition/schema_test.go` (add cases)

- [ ] **Step 1: Write failing tests**

Append to `server/internal/nutrition/schema_test.go`:

```go
func TestScoreConfidence(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		n    nutrition.Nutrients
		want nutrition.Confidence
	}{
		{
			name: "all four macros plus two micros → high",
			n: nutrition.Nutrients{
				Kcal: ptr(50.0), ProteinG: ptr(1.0), CarbsG: ptr(10.0), FatG: ptr(0.5),
				FiberG: ptr(2.0), SugarsG: ptr(8.0),
			},
			want: nutrition.ConfidenceHigh,
		},
		{
			name: "all four macros, only one micro → medium",
			n: nutrition.Nutrients{
				Kcal: ptr(50.0), ProteinG: ptr(1.0), CarbsG: ptr(10.0), FatG: ptr(0.5),
				FiberG: ptr(2.0),
			},
			want: nutrition.ConfidenceMedium,
		},
		{
			name: "two macros only → medium",
			n: nutrition.Nutrients{
				Kcal: ptr(50.0), ProteinG: ptr(1.0),
			},
			want: nutrition.ConfidenceMedium,
		},
		{
			name: "one macro → low",
			n:    nutrition.Nutrients{Kcal: ptr(50.0)},
			want: nutrition.ConfidenceLow,
		},
		{
			name: "nothing → low",
			n:    nutrition.Nutrients{},
			want: nutrition.ConfidenceLow,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := nutrition.ScoreConfidence(tc.n)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/nutrition/...
```

Expected: FAIL with `undefined: nutrition.ScoreConfidence`.

- [ ] **Step 3: Implement**

Append to `server/internal/nutrition/schema.go`:

```go
// ScoreConfidence grades a Nutrients struct using the spec rules:
//   high:   all 4 macros populated AND ≥2 of {fiber, sugars, sodium}
//   medium: ≥2 of the 4 macros populated
//   low:    fewer
func ScoreConfidence(n Nutrients) Confidence {
	macros := 0
	for _, v := range []*float64{n.Kcal, n.ProteinG, n.CarbsG, n.FatG} {
		if v != nil {
			macros++
		}
	}
	micros := 0
	for _, v := range []*float64{n.FiberG, n.SugarsG, n.SodiumMg} {
		if v != nil {
			micros++
		}
	}
	switch {
	case macros == 4 && micros >= 2:
		return ConfidenceHigh
	case macros >= 2:
		return ConfidenceMedium
	default:
		return ConfidenceLow
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/nutrition/...
```

Expected: PASS (all cases).

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/schema.go server/internal/nutrition/schema_test.go
git commit -m "feat(nutrition): confidence scoring"
```

---

## Task 4: USDA provider client

Ports the existing `cmd/usda-mcp/main.go` search+detail logic into a library package, normalizes the result into `NormalizedFood`, and gets unit-test coverage via captured fixtures.

**Files:**
- Create: `server/internal/nutrition/providers/usda/usda.go`
- Create: `server/internal/nutrition/providers/usda/usda_test.go`

- [ ] **Step 1: Write the failing tests**

Create `server/internal/nutrition/providers/usda/usda_test.go`:

```go
package usda_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/usda"
)

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return s
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestSearch_GenericApple(t *testing.T) {
	t.Parallel()

	search := mustRead(t, "testdata/search_apple.json")
	detail := mustRead(t, "testdata/food_apple_detail.json")

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/foods/search"):
			if r.Header.Get("X-Api-Key") != "test-key" {
				t.Errorf("missing X-Api-Key header")
			}
			_, _ = w.Write(search)
		case strings.HasPrefix(r.URL.Path, "/food/"):
			_, _ = w.Write(detail)
		default:
			http.NotFound(w, r)
		}
	})

	c := usda.NewClient(usda.Config{
		BaseURL: srv.URL,
		APIKey:  "test-key",
		Timeout: 2 * time.Second,
	})

	results, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result")
	}
	top := results[0]
	if top.Source != nutrition.SourceUSDA {
		t.Errorf("Source=%q want usda", top.Source)
	}
	if top.Name == "" {
		t.Error("empty Name")
	}
	if top.Nutrition.Kcal == nil || *top.Nutrition.Kcal <= 0 {
		t.Errorf("expected populated Kcal, got %v", top.Nutrition.Kcal)
	}
	if top.Nutrition.ProteinG == nil {
		t.Error("expected populated ProteinG")
	}
}

func TestSearch_Empty(t *testing.T) {
	t.Parallel()
	empty := mustRead(t, "testdata/search_empty.json")
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(empty)
	})
	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	results, err := c.Search(context.Background(), quietLogger(), "zzz", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results, got %d", len(results))
	}
}

func TestSearch_BrandedScaledToPer100g(t *testing.T) {
	t.Parallel()
	search := mustRead(t, "testdata/search_branded_cheerios.json")
	detail := mustRead(t, "testdata/food_branded_cheerios_detail.json")
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/foods/search") {
			_, _ = w.Write(search)
			return
		}
		_, _ = w.Write(detail)
	})
	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	results, err := c.Search(context.Background(), quietLogger(), "cheerios", nutrition.HintBranded, 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected branded result")
	}
	top := results[0]
	if top.Serving == nil {
		t.Fatal("expected branded result to carry a Serving")
	}
	if top.Nutrition.Kcal == nil {
		t.Fatal("expected per-100g kcal to be populated by scaling")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/nutrition/providers/usda/...
```

Expected: FAIL with `undefined: usda.Client` or similar.

- [ ] **Step 3: Implement the USDA client**

Create `server/internal/nutrition/providers/usda/usda.go`:

```go
// Package usda is a USDA Food Data Central client that returns NormalizedFood values.
package usda

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

// DefaultBaseURL is the public USDA FDC API.
const DefaultBaseURL = "https://api.nal.usda.gov/fdc/v1"

// Config controls a Client.
type Config struct {
	BaseURL string
	APIKey  string
	Timeout time.Duration
}

// Client talks to the USDA FDC API.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient builds a Client. Timeout defaults to 1.5s if zero.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

type rawSearchResp struct {
	Foods []struct {
		FdcID       int    `json:"fdcId"`
		Description string `json:"description"`
		DataType    string `json:"dataType"`
		BrandOwner  string `json:"brandOwner"`
		GTINUPC     string `json:"gtinUpc"`
	} `json:"foods"`
}

type rawFoodDetail struct {
	FdcID                    int     `json:"fdcId"`
	Description              string  `json:"description"`
	DataType                 string  `json:"dataType"`
	BrandOwner               string  `json:"brandOwner"`
	GTINUPC                  string  `json:"gtinUpc"`
	ServingSize              float64 `json:"servingSize"`
	ServingSizeUnit          string  `json:"servingSizeUnit"`
	HouseholdServingFullText string  `json:"householdServingFullText"`
	FoodNutrients            []struct {
		Nutrient struct {
			Name     string `json:"name"`
			UnitName string `json:"unitName"`
		} `json:"nutrient"`
		Amount float64 `json:"amount"`
	} `json:"foodNutrients"`
	LabelNutrients map[string]struct {
		Value float64 `json:"value"`
	} `json:"labelNutrients"`
}

// Source identifies this provider so Search/LookupBarcode together satisfy nutrition.Provider.
func (c *Client) Source() nutrition.Source { return nutrition.SourceUSDA }

// Search hits /foods/search, fetches details for each hit, and returns NormalizedFood values.
// hint biases the dataType filter (HintBranded narrows to Branded subset).
func (c *Client) Search(ctx context.Context, logger *slog.Logger, query string, hint nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	if max <= 0 {
		max = 3
	}
	u, _ := url.Parse(c.cfg.BaseURL + "/foods/search")
	q := u.Query()
	q.Set("query", query)
	q.Set("pageSize", strconv.Itoa(max))
	if hint == nutrition.HintBranded {
		q.Set("dataType", "Branded")
	}
	u.RawQuery = q.Encode()

	var sr rawSearchResp
	if err := c.do(ctx, logger, "GET", u.String(), &sr); err != nil {
		return nil, err
	}
	out := make([]nutrition.NormalizedFood, 0, len(sr.Foods))
	for _, f := range sr.Foods {
		detail, err := c.getDetail(ctx, logger, f.FdcID)
		if err != nil {
			logger.Warn("usda: detail fetch failed; skipping", "fdcId", f.FdcID, "error", err)
			continue
		}
		out = append(out, normalize(*detail))
	}
	return out, nil
}

func (c *Client) getDetail(ctx context.Context, logger *slog.Logger, fdcID int) (*rawFoodDetail, error) {
	u := fmt.Sprintf("%s/food/%d", c.cfg.BaseURL, fdcID)
	var d rawFoodDetail
	if err := c.do(ctx, logger, "GET", u, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) do(ctx context.Context, logger *slog.Logger, method, fullURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, fullURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", c.cfg.APIKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("usda: status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// normalize converts a rawFoodDetail into a NormalizedFood.
//
// USDA Survey (FNDDS), Foundation and SR Legacy carry per-100g values directly
// in FoodNutrients[].Amount. USDA Branded carries per-serving values in
// LabelNutrients plus a ServingSize in ServingSizeUnit; we scale to per-100g
// and preserve the original serving in NormalizedFood.Serving.
func normalize(d rawFoodDetail) nutrition.NormalizedFood {
	nf := nutrition.NormalizedFood{
		Source:   nutrition.SourceUSDA,
		SourceID: strconv.Itoa(d.FdcID),
		Name:     d.Description,
		Brand:    d.BrandOwner,
		Barcode:  d.GTINUPC,
		FoodType: foodTypeFromDataType(d.DataType),
	}

	if d.DataType == "Branded" && len(d.LabelNutrients) > 0 && d.ServingSize > 0 {
		nf.Nutrition = scaleLabelToPer100g(d.LabelNutrients, d.ServingSize, d.ServingSizeUnit)
		nf.Serving = &nutrition.Serving{
			Description: d.HouseholdServingFullText,
			Grams:       servingGrams(d.ServingSize, d.ServingSizeUnit),
			Nutrition:   labelToNutrients(d.LabelNutrients),
		}
	} else {
		nf.Nutrition = nutrientsFromFNDDS(d.FoodNutrients)
	}

	nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
	nf.MatchScore = matchScore(d.Description, nf.Nutrition)
	return nf
}

func foodTypeFromDataType(dt string) nutrition.FoodType {
	switch dt {
	case "Branded":
		return nutrition.FoodTypeBranded
	case "Survey (FNDDS)", "Foundation", "SR Legacy":
		return nutrition.FoodTypeGeneric
	default:
		return nutrition.FoodTypeUnknown
	}
}

func nutrientsFromFNDDS(fns []struct {
	Nutrient struct {
		Name     string `json:"name"`
		UnitName string `json:"unitName"`
	} `json:"nutrient"`
	Amount float64 `json:"amount"`
}) nutrition.Nutrients {
	var n nutrition.Nutrients
	for _, fn := range fns {
		name := strings.ToLower(fn.Nutrient.Name)
		unit := strings.ToLower(fn.Nutrient.UnitName)
		amt := fn.Amount
		switch {
		case strings.Contains(name, "energy") && unit == "kcal" && n.Kcal == nil:
			v := amt
			n.Kcal = &v
		case name == "protein":
			v := amt
			n.ProteinG = &v
		case strings.Contains(name, "carbohydrate, by difference"):
			v := amt
			n.CarbsG = &v
		case name == "total lipid (fat)":
			v := amt
			n.FatG = &v
		case strings.Contains(name, "fiber"):
			v := amt
			n.FiberG = &v
		case strings.Contains(name, "sugars, total"):
			v := amt
			n.SugarsG = &v
		case name == "sodium, na" && unit == "mg":
			v := amt
			n.SodiumMg = &v
		case strings.Contains(name, "fatty acids, total saturated"):
			v := amt
			n.SaturatedFatG = &v
		}
	}
	return n
}

func labelToNutrients(label map[string]struct {
	Value float64 `json:"value"`
}) nutrition.Nutrients {
	var n nutrition.Nutrients
	for k, v := range label {
		val := v.Value
		switch k {
		case "calories":
			n.Kcal = &val
		case "protein":
			n.ProteinG = &val
		case "carbohydrates":
			n.CarbsG = &val
		case "fat":
			n.FatG = &val
		case "fiber":
			n.FiberG = &val
		case "sugars":
			n.SugarsG = &val
		case "sodium":
			n.SodiumMg = &val
		case "saturatedFat":
			n.SaturatedFatG = &val
		}
	}
	return n
}

func scaleLabelToPer100g(label map[string]struct {
	Value float64 `json:"value"`
}, servingSize float64, servingUnit string) nutrition.Nutrients {
	g := servingGrams(servingSize, servingUnit)
	if g == nil || *g == 0 {
		return labelToNutrients(label)
	}
	factor := 100.0 / *g
	n := labelToNutrients(label)
	scale := func(p **float64) {
		if *p != nil {
			v := **p * factor
			*p = &v
		}
	}
	scale(&n.Kcal)
	scale(&n.ProteinG)
	scale(&n.CarbsG)
	scale(&n.FatG)
	scale(&n.FiberG)
	scale(&n.SugarsG)
	scale(&n.SodiumMg)
	scale(&n.SaturatedFatG)
	return n
}

// servingGrams converts a (size, unit) into grams. ml is treated as g (spec §2 edge case).
func servingGrams(size float64, unit string) *float64 {
	switch strings.ToLower(unit) {
	case "g", "ml":
		v := size
		return &v
	case "kg":
		v := size * 1000
		return &v
	}
	return nil
}

func matchScore(name string, n nutrition.Nutrients) float64 {
	// Cheap proxy: macro completeness (4-macros = 1.0). String similarity is
	// added by the router across providers once it knows the query.
	count := 0
	for _, p := range []*float64{n.Kcal, n.ProteinG, n.CarbsG, n.FatG} {
		if p != nil {
			count++
		}
	}
	_ = name
	return float64(count) / 4.0
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/nutrition/providers/usda/...
```

Expected: PASS for all three tests.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/providers/usda
git commit -m "feat(nutrition): USDA provider client"
```

---

## Task 5: Open Food Facts provider client

Two endpoints: barcode lookup at `world.openfoodfacts.org/api/v2/product/{barcode}.json` (no auth) and text search at `search.openfoodfacts.org/search`.

**Files:**
- Create: `server/internal/nutrition/providers/off/off.go`
- Create: `server/internal/nutrition/providers/off/off_test.go`

- [ ] **Step 1: Write failing tests**

Create `server/internal/nutrition/providers/off/off_test.go`:

```go
package off_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/off"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return b
}

func TestBarcode_Hit(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/barcode_nutella.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v2/product/") {
			http.NotFound(w, r)
			return
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "nutrits-nutrition-mcp/") {
			t.Errorf("missing polite User-Agent: %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	c := off.NewClient(off.Config{ProductBaseURL: srv.URL, Timeout: 2 * time.Second})
	got, err := c.LookupBarcode(context.Background(), quietLogger(), "3017620422003")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got == nil {
		t.Fatal("expected hit")
	}
	if got.Source != nutrition.SourceOFF {
		t.Errorf("Source=%q want off", got.Source)
	}
	if got.Barcode != "3017620422003" {
		t.Errorf("Barcode=%q", got.Barcode)
	}
	if got.Nutrition.Kcal == nil || *got.Nutrition.Kcal == 0 {
		t.Fatal("expected populated kcal")
	}
}

func TestBarcode_NotFound(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/barcode_notfound.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := off.NewClient(off.Config{ProductBaseURL: srv.URL, Timeout: time.Second})
	got, err := c.LookupBarcode(context.Background(), quietLogger(), "000000000000")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil for not-found, got %+v", got)
	}
}

func TestSearch_Hit(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/search_chicken.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := off.NewClient(off.Config{SearchBaseURL: srv.URL, Timeout: time.Second})
	got, err := c.Search(context.Background(), quietLogger(), "chicken breast", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected results")
	}
	if got[0].Source != nutrition.SourceOFF {
		t.Errorf("source=%q", got[0].Source)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/nutrition/providers/off/...
```

Expected: FAIL with `undefined: off.Client`.

- [ ] **Step 3: Implement the OFF client**

Create `server/internal/nutrition/providers/off/off.go`:

```go
// Package off is an Open Food Facts client returning NormalizedFood values.
package off

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

const (
	// DefaultProductBaseURL serves the read-only barcode product lookup.
	DefaultProductBaseURL = "https://world.openfoodfacts.org"
	// DefaultSearchBaseURL is the modern text-search endpoint.
	DefaultSearchBaseURL = "https://search.openfoodfacts.org"
	// UserAgent identifies us politely per OFF guidelines.
	UserAgent = "nutrits-nutrition-mcp/1"
)

// Config controls a Client.
type Config struct {
	ProductBaseURL string
	SearchBaseURL  string
	Timeout        time.Duration
}

// Client talks to OFF.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient builds a Client. Timeouts and base URLs default if zero.
func NewClient(cfg Config) *Client {
	if cfg.ProductBaseURL == "" {
		cfg.ProductBaseURL = DefaultProductBaseURL
	}
	if cfg.SearchBaseURL == "" {
		cfg.SearchBaseURL = DefaultSearchBaseURL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

type rawProductResp struct {
	Status  int        `json:"status"`
	Product rawProduct `json:"product"`
}

type rawProduct struct {
	Code            string                 `json:"code"`
	ProductName     string                 `json:"product_name"`
	ProductNameEN   string                 `json:"product_name_en"`
	Brands          string                 `json:"brands"`
	Quantity        string                 `json:"quantity"`
	ProductQuantity string                 `json:"product_quantity"`
	Nutriments      map[string]interface{} `json:"nutriments"`
}

type rawSearchResp struct {
	Count int          `json:"count"`
	Hits  []rawProduct `json:"hits"`
}

// LookupBarcode returns nil, nil when the barcode is unknown (status != 1).
func (c *Client) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	u := fmt.Sprintf("%s/api/v2/product/%s.json", c.cfg.ProductBaseURL, url.PathEscape(barcode))
	var r rawProductResp
	if err := c.do(ctx, logger, u, &r); err != nil {
		return nil, err
	}
	if r.Status != 1 {
		return nil, nil
	}
	nf := normalize(r.Product)
	nf.Barcode = barcode
	return &nf, nil
}

// Source identifies this provider so Search/LookupBarcode together satisfy nutrition.Provider.
func (c *Client) Source() nutrition.Source { return nutrition.SourceOFF }

// Search returns top-N hits by relevance (OFF's default ranking). The hint is
// accepted for interface compatibility and currently ignored.
func (c *Client) Search(ctx context.Context, logger *slog.Logger, query string, _ nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	if max <= 0 {
		max = 3
	}
	u, _ := url.Parse(c.cfg.SearchBaseURL + "/search")
	q := u.Query()
	q.Set("q", query)
	q.Set("page_size", strconv.Itoa(max))
	u.RawQuery = q.Encode()

	var r rawSearchResp
	if err := c.do(ctx, logger, u.String(), &r); err != nil {
		return nil, err
	}
	out := make([]nutrition.NormalizedFood, 0, len(r.Hits))
	for _, p := range r.Hits {
		out = append(out, normalize(p))
	}
	return out, nil
}

func (c *Client) do(ctx context.Context, logger *slog.Logger, fullURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("off: status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func normalize(p rawProduct) nutrition.NormalizedFood {
	name := p.ProductName
	if name == "" {
		name = p.ProductNameEN
	}
	nf := nutrition.NormalizedFood{
		Source:   nutrition.SourceOFF,
		SourceID: p.Code,
		Name:     name,
		Brand:    p.Brands,
		FoodType: nutrition.FoodTypeBranded, // OFF is primarily a branded-product DB
		Barcode:  p.Code,
		Nutrition: nutrition.Nutrients{
			Kcal:          floatFrom(p.Nutriments["energy-kcal_100g"]),
			ProteinG:      floatFrom(p.Nutriments["proteins_100g"]),
			CarbsG:        floatFrom(p.Nutriments["carbohydrates_100g"]),
			FatG:          floatFrom(p.Nutriments["fat_100g"]),
			FiberG:        floatFrom(p.Nutriments["fiber_100g"]),
			SugarsG:       floatFrom(p.Nutriments["sugars_100g"]),
			SodiumMg:      sodiumMgFrom(p.Nutriments),
			SaturatedFatG: floatFrom(p.Nutriments["saturated-fat_100g"]),
		},
	}
	nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
	nf.MatchScore = macroCompleteness(nf.Nutrition)
	return nf
}

func floatFrom(v interface{}) *float64 {
	switch x := v.(type) {
	case float64:
		f := x
		return &f
	case string:
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return &f
		}
	}
	return nil
}

func sodiumMgFrom(nutr map[string]interface{}) *float64 {
	// OFF stores sodium_100g in grams; convert to mg.
	if v := floatFrom(nutr["sodium_100g"]); v != nil {
		mg := *v * 1000
		return &mg
	}
	return nil
}

func macroCompleteness(n nutrition.Nutrients) float64 {
	c := 0
	for _, p := range []*float64{n.Kcal, n.ProteinG, n.CarbsG, n.FatG} {
		if p != nil {
			c++
		}
	}
	return float64(c) / 4.0
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/nutrition/providers/off/...
```

Expected: PASS for all three tests.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/providers/off
git commit -m "feat(nutrition): Open Food Facts provider client"
```

---

## Task 6: FatSecret provider client (with OAuth + IP-error detection)

The trickiest provider: OAuth 2.0 client_credentials with an in-memory token cache, IP-allowlist error must be surfaced loudly per spec §6.

**Files:**
- Create: `server/internal/nutrition/providers/fatsecret/fatsecret.go`
- Create: `server/internal/nutrition/providers/fatsecret/fatsecret_test.go`

- [ ] **Step 1: Write failing tests for token cache and search happy path**

Create `server/internal/nutrition/providers/fatsecret/fatsecret_test.go`:

```go
package fatsecret_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/fatsecret"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return b
}

// helpers to set up a fake FS server that serves OAuth + API on one host.
type fakeFS struct {
	oauth    []byte
	search   []byte
	detail   []byte
	tokenHit int32
}

func newFakeFS(t *testing.T) (*fakeFS, *httptest.Server) {
	ff := &fakeFS{
		oauth:  mustRead(t, "testdata/oauth_token.json"),
		search: mustRead(t, "testdata/search_apple.json"),
		detail: mustRead(t, "testdata/food_detail.json"),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			atomic.AddInt32(&ff.tokenHit, 1)
			_, _ = w.Write(ff.oauth)
		case r.URL.Query().Get("method") == "foods.search":
			_, _ = w.Write(ff.search)
		case r.URL.Query().Get("method") == "food.get.v4":
			_, _ = w.Write(ff.detail)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return ff, srv
}

func TestSearch_HappyPath(t *testing.T) {
	t.Parallel()
	ff, srv := newFakeFS(t)
	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})
	got, err := c.Search(context.Background(), quietLogger(), "apple", 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("no results")
	}
	if got[0].Source != nutrition.SourceFatSecret {
		t.Errorf("source=%q", got[0].Source)
	}
	if atomic.LoadInt32(&ff.tokenHit) != 1 {
		t.Errorf("expected 1 oauth hit, got %d", ff.tokenHit)
	}
	// Second call should reuse the cached token.
	_, _ = c.Search(context.Background(), quietLogger(), "apple", 3)
	if atomic.LoadInt32(&ff.tokenHit) != 1 {
		t.Errorf("expected token cache reuse, got %d hits", ff.tokenHit)
	}
}

func TestInvalidIPError_IsSurfacedDistinctly(t *testing.T) {
	t.Parallel()
	oauth := mustRead(t, "testdata/oauth_token.json")
	ipErr := mustRead(t, "testdata/error_invalid_ip.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/connect/token") {
			_, _ = w.Write(oauth)
			return
		}
		_, _ = w.Write(ipErr)
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      time.Second,
	})
	_, err := c.Search(context.Background(), quietLogger(), "apple", 1)
	if err == nil {
		t.Fatal("expected error for invalid IP")
	}
	if !errors.Is(err, fatsecret.ErrIPNotAllowlisted) {
		t.Fatalf("expected ErrIPNotAllowlisted, got %v", err)
	}
}

func TestBarcode_NotFound(t *testing.T) {
	t.Parallel()
	oauth := mustRead(t, "testdata/oauth_token.json")
	body := mustRead(t, "testdata/barcode_notfound.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/connect/token") {
			_, _ = w.Write(oauth)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      time.Second,
	})
	got, err := c.LookupBarcode(context.Background(), quietLogger(), "0000000000000")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/nutrition/providers/fatsecret/...
```

Expected: FAIL with `undefined: fatsecret.Client`.

- [ ] **Step 3: Implement the FatSecret client**

Create `server/internal/nutrition/providers/fatsecret/fatsecret.go`:

```go
// Package fatsecret is a FatSecret Platform API client returning NormalizedFood values.
// It handles OAuth 2.0 client_credentials token caching and detects the
// IP-allowlist error code so callers can surface it loudly.
package fatsecret

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

const (
	// DefaultAPIBaseURL is the FatSecret REST API root.
	DefaultAPIBaseURL = "https://platform.fatsecret.com"
	// DefaultOAuthBaseURL is the OAuth 2.0 token endpoint host.
	DefaultOAuthBaseURL = "https://oauth.fatsecret.com"
	// invalidIPErrorCode is FatSecret error code 21 ("Invalid IP address detected").
	invalidIPErrorCode = 21
	// tokenRefreshLeadTime is how early to refresh the OAuth token before its real expiry.
	tokenRefreshLeadTime = 5 * time.Minute
)

// ErrIPNotAllowlisted indicates the caller's egress IP is not on the FatSecret allowlist.
// Operator must add the NAT EIP in the FatSecret developer console.
var ErrIPNotAllowlisted = errors.New("fatsecret: caller IP not allowlisted")

// Config controls a Client.
type Config struct {
	APIBaseURL   string
	OAuthBaseURL string
	ClientID     string
	ClientSecret string
	Timeout      time.Duration
}

// Client talks to FatSecret with an in-memory OAuth token cache.
type Client struct {
	cfg  Config
	http *http.Client

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

// NewClient builds a Client.
func NewClient(cfg Config) *Client {
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = DefaultAPIBaseURL
	}
	if cfg.OAuthBaseURL == "" {
		cfg.OAuthBaseURL = DefaultOAuthBaseURL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

type tokenResp struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (c *Client) getToken(ctx context.Context, logger *slog.Logger) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Add(tokenRefreshLeadTime).Before(c.expiresAt) {
		return c.token, nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(c.cfg.ClientID + ":" + c.cfg.ClientSecret))
	body := strings.NewReader("grant_type=client_credentials&scope=basic")
	req, err := http.NewRequestWithContext(ctx, "POST", c.cfg.OAuthBaseURL+"/connect/token", body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Basic "+auth)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("fatsecret oauth: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fatsecret oauth: status %d", resp.StatusCode)
	}
	var tr tokenResp
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("fatsecret oauth decode: %w", err)
	}
	if tr.AccessToken == "" {
		return "", errors.New("fatsecret oauth: empty access_token")
	}
	c.token = tr.AccessToken
	c.expiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	logger.Info("fatsecret: oauth token refreshed", "expires_in_s", tr.ExpiresIn)
	return c.token, nil
}

// errorEnvelope decodes the leading bytes of any FS response to detect provider errors.
type errorEnvelope struct {
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeWithErrorCheck(b []byte, out any, logger *slog.Logger) error {
	var env errorEnvelope
	if err := json.Unmarshal(b, &env); err == nil && env.Error != nil {
		if env.Error.Code == invalidIPErrorCode {
			logger.Error("fatsecret: IP not allowlisted — operator must update FatSecret developer console", "code", env.Error.Code, "message", env.Error.Message)
			return ErrIPNotAllowlisted
		}
		return fmt.Errorf("fatsecret error %d: %s", env.Error.Code, env.Error.Message)
	}
	return json.Unmarshal(b, out)
}

// Source identifies this provider so Search/LookupBarcode together satisfy nutrition.Provider.
func (c *Client) Source() nutrition.Source { return nutrition.SourceFatSecret }

// Search hits /rest/server.api?method=foods.search and fetches details for top hits.
// The hint is accepted for interface compatibility and currently ignored.
func (c *Client) Search(ctx context.Context, logger *slog.Logger, query string, _ nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	if max <= 0 {
		max = 3
	}
	body, err := c.getJSON(ctx, logger, c.cfg.APIBaseURL+"/rest/server.api", url.Values{
		"method":            {"foods.search"},
		"search_expression": {query},
		"format":            {"json"},
		"max_results":       {strconv.Itoa(max)},
	})
	if err != nil {
		return nil, err
	}
	var sr struct {
		Foods struct {
			Food json.RawMessage `json:"food"`
		} `json:"foods"`
	}
	if err := decodeWithErrorCheck(body, &sr, logger); err != nil {
		return nil, err
	}
	foods, err := parseFoodList(sr.Foods.Food)
	if err != nil {
		return nil, err
	}
	out := make([]nutrition.NormalizedFood, 0, len(foods))
	for _, f := range foods {
		detail, err := c.fetchDetail(ctx, logger, f.FoodID)
		if err != nil {
			logger.Warn("fatsecret: detail fetch failed; skipping", "food_id", f.FoodID, "error", err)
			continue
		}
		out = append(out, normalize(*detail))
	}
	return out, nil
}

// LookupBarcode resolves a GTIN/UPC. Returns nil, nil when not found.
func (c *Client) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	// FatSecret expects GTIN-13; pad UPC-12 with a leading zero.
	gtin13 := barcode
	if len(barcode) == 12 {
		gtin13 = "0" + barcode
	}
	body, err := c.getJSON(ctx, logger, c.cfg.APIBaseURL+"/rest/server.api", url.Values{
		"method":  {"food.find_id_for_barcode"},
		"barcode": {gtin13},
		"format":  {"json"},
	})
	if err != nil {
		return nil, err
	}
	var br struct {
		FoodID struct {
			Value string `json:"value"`
		} `json:"food_id"`
	}
	if err := decodeWithErrorCheck(body, &br, logger); err != nil {
		return nil, err
	}
	id := br.FoodID.Value
	if id == "" || id == "0" {
		return nil, nil
	}
	detail, err := c.fetchDetail(ctx, logger, id)
	if err != nil {
		return nil, err
	}
	nf := normalize(*detail)
	nf.Barcode = barcode
	return &nf, nil
}

func (c *Client) fetchDetail(ctx context.Context, logger *slog.Logger, foodID string) (*foodDetail, error) {
	body, err := c.getJSON(ctx, logger, c.cfg.APIBaseURL+"/rest/server.api", url.Values{
		"method":  {"food.get.v4"},
		"food_id": {foodID},
		"format":  {"json"},
	})
	if err != nil {
		return nil, err
	}
	var d struct {
		Food foodDetail `json:"food"`
	}
	if err := decodeWithErrorCheck(body, &d, logger); err != nil {
		return nil, err
	}
	return &d.Food, nil
}

func (c *Client) getJSON(ctx context.Context, logger *slog.Logger, base string, params url.Values) ([]byte, error) {
	token, err := c.getToken(ctx, logger)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(base)
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fatsecret: status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// --- raw FatSecret shapes -----------------------------------------------------

type searchFood struct {
	FoodID   string `json:"food_id"`
	FoodName string `json:"food_name"`
}

func parseFoodList(raw json.RawMessage) ([]searchFood, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	// `food` may be either a single object or an array; try array first.
	var arr []searchFood
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, nil
	}
	var one searchFood
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, err
	}
	return []searchFood{one}, nil
}

type foodDetail struct {
	FoodID    string `json:"food_id"`
	FoodName  string `json:"food_name"`
	BrandName string `json:"brand_name"`
	FoodType  string `json:"food_type"`
	Servings  struct {
		Serving json.RawMessage `json:"serving"`
	} `json:"servings"`
}

type serving struct {
	ServingDescription string `json:"serving_description"`
	MetricServingAmt   string `json:"metric_serving_amount"`
	MetricServingUnit  string `json:"metric_serving_unit"`
	Calories           string `json:"calories"`
	Protein            string `json:"protein"`
	Carbohydrate       string `json:"carbohydrate"`
	Fat                string `json:"fat"`
	Fiber              string `json:"fiber"`
	Sugar              string `json:"sugar"`
	Sodium             string `json:"sodium"`
	SaturatedFat       string `json:"saturated_fat"`
}

func firstServing(raw json.RawMessage) (*serving, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var arr []serving
	if err := json.Unmarshal(raw, &arr); err == nil {
		if len(arr) == 0 {
			return nil, nil
		}
		s := arr[0]
		return &s, nil
	}
	var one serving
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, err
	}
	return &one, nil
}

func parseFloatPtr(s string) *float64 {
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

func normalize(d foodDetail) nutrition.NormalizedFood {
	nf := nutrition.NormalizedFood{
		Source:   nutrition.SourceFatSecret,
		SourceID: d.FoodID,
		Name:     d.FoodName,
		Brand:    d.BrandName,
		FoodType: nutrition.FoodTypeBranded,
	}
	if d.FoodType == "Generic" {
		nf.FoodType = nutrition.FoodTypeGeneric
	}
	s, _ := firstServing(d.Servings.Serving)
	if s == nil {
		nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
		return nf
	}
	servingG := parseFloatPtr(s.MetricServingAmt) // treat ml as g per spec §2
	servingNut := nutrition.Nutrients{
		Kcal:          parseFloatPtr(s.Calories),
		ProteinG:      parseFloatPtr(s.Protein),
		CarbsG:        parseFloatPtr(s.Carbohydrate),
		FatG:          parseFloatPtr(s.Fat),
		FiberG:        parseFloatPtr(s.Fiber),
		SugarsG:       parseFloatPtr(s.Sugar),
		SodiumMg:      parseFloatPtr(s.Sodium),
		SaturatedFatG: parseFloatPtr(s.SaturatedFat),
	}
	nf.Serving = &nutrition.Serving{
		Description: s.ServingDescription,
		Grams:       servingG,
		Nutrition:   servingNut,
	}
	if servingG != nil && *servingG > 0 {
		nf.Nutrition = scalePer100g(servingNut, *servingG)
	} else {
		nf.Nutrition = servingNut
	}
	nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
	return nf
}

func scalePer100g(n nutrition.Nutrients, grams float64) nutrition.Nutrients {
	factor := 100.0 / grams
	scale := func(p **float64) {
		if *p != nil {
			v := **p * factor
			*p = &v
		}
	}
	out := n
	scale(&out.Kcal)
	scale(&out.ProteinG)
	scale(&out.CarbsG)
	scale(&out.FatG)
	scale(&out.FiberG)
	scale(&out.SugarsG)
	scale(&out.SodiumMg)
	scale(&out.SaturatedFatG)
	return out
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/nutrition/providers/fatsecret/...
```

Expected: PASS for all three tests including the IP-error sentinel.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/providers/fatsecret
git commit -m "feat(nutrition): FatSecret provider with OAuth cache and IP-error detection"
```

---

## Task 7: Router with routing table, sequential early-exit, timeouts

The brain of the new Lambda. Defines the `Router` struct and the routing table from spec §3.

**Files:**
- Create: `server/internal/nutrition/router.go`
- Create: `server/internal/nutrition/router_test.go`

- [ ] **Step 1: Write failing tests**

Create `server/internal/nutrition/router_test.go`:

```go
package nutrition_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

func ql() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeProvider struct {
	name             nutrition.Source
	searchResp       []nutrition.NormalizedFood
	searchErr        error
	barcodeResp      *nutrition.NormalizedFood
	barcodeErr       error
	searchCallCount  int
	barcodeCallCount int
	delay            time.Duration
}

func (f *fakeProvider) Source() nutrition.Source { return f.name }

func (f *fakeProvider) Search(ctx context.Context, logger *slog.Logger, query string, hint nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	f.searchCallCount++
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.searchResp, f.searchErr
}

func (f *fakeProvider) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	f.barcodeCallCount++
	return f.barcodeResp, f.barcodeErr
}

func ptr[T any](v T) *T { return &v }

func highFood(src nutrition.Source) nutrition.NormalizedFood {
	return nutrition.NormalizedFood{
		Source: src, Name: "Apple, raw",
		Nutrition: nutrition.Nutrients{
			Kcal: ptr(52.0), ProteinG: ptr(0.26), CarbsG: ptr(13.8), FatG: ptr(0.17),
			FiberG: ptr(2.4), SugarsG: ptr(10.4),
		},
		Confidence: nutrition.ConfidenceHigh,
	}
}

func lowFood(src nutrition.Source) nutrition.NormalizedFood {
	return nutrition.NormalizedFood{
		Source: src, Name: "x",
		Nutrition:  nutrition.Nutrients{},
		Confidence: nutrition.ConfidenceLow,
	}
}

func TestSearchByName_NoHint_USDAReturnsHigh_SkipsFallbacks(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceOFF)}}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("SearchByName: %v", err)
	}
	if len(resp.Foods) != 1 || resp.Foods[0].Source != nutrition.SourceUSDA {
		t.Fatalf("expected single USDA result, got %+v", resp.Foods)
	}
	if usda.searchCallCount != 1 {
		t.Errorf("usda calls=%d", usda.searchCallCount)
	}
	if fs.searchCallCount != 0 || off.searchCallCount != 0 {
		t.Errorf("expected no fallback calls, got fs=%d off=%d", fs.searchCallCount, off.searchCallCount)
	}
}

func TestSearchByName_LowPrimary_FallsThroughToSecondary(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(resp.Foods) != 1 || resp.Foods[0].Source != nutrition.SourceFatSecret {
		t.Fatalf("expected FS fallback, got %+v", resp.Foods)
	}
	if off.searchCallCount != 0 {
		t.Errorf("OFF should not be called after FS returns high")
	}
}

func TestSearchByName_BrandedHint_FlipsOrderToFSFirst(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "cheerios", nutrition.HintBranded, 1)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Foods[0].Source != nutrition.SourceFatSecret {
		t.Errorf("hint=branded should pick FS, got %q", resp.Foods[0].Source)
	}
	if usda.searchCallCount != 0 {
		t.Errorf("usda should not be called when FS hits high")
	}
}

func TestSearchByName_RestaurantHint_SkipsOFF(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceOFF)}}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "big mac", nutrition.HintRestaurant, 1)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if off.searchCallCount != 0 {
		t.Errorf("OFF must be skipped for restaurant hint")
	}
	if !resp.Degraded {
		t.Errorf("with FS+USDA only returning low, expected degraded=true; got %+v", resp)
	}
}

func TestLookupByBarcode_OFFFirstStopsOnHit(t *testing.T) {
	t.Parallel()
	off := &fakeProvider{name: nutrition.SourceOFF, barcodeResp: ptrFood(highFood(nutrition.SourceOFF))}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, barcodeResp: ptrFood(highFood(nutrition.SourceFatSecret))}
	usda := &fakeProvider{name: nutrition.SourceUSDA}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.LookupByBarcode(context.Background(), ql(), "3017620422003")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Food == nil || resp.Food.Source != nutrition.SourceOFF {
		t.Fatalf("expected OFF hit, got %+v", resp.Food)
	}
	if fs.barcodeCallCount != 0 {
		t.Errorf("FS must not be called after OFF returns high")
	}
}

func TestProviderError_FallsThrough(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchErr: errors.New("boom")}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("router should not propagate provider errors; got %v", err)
	}
	if resp.Foods[0].Source != nutrition.SourceFatSecret {
		t.Fatalf("expected fallback to FS, got %+v", resp.Foods)
	}
}

func TestOverallBudget_ReturnsDegradedBestEffort(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, delay: 200 * time.Millisecond, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, delay: 200 * time.Millisecond, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF, delay: 200 * time.Millisecond, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceOFF)}}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 250 * time.Millisecond})

	resp, _ := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if !resp.Degraded {
		t.Errorf("expected degraded=true after overall budget")
	}
}

func ptrFood(f nutrition.NormalizedFood) *nutrition.NormalizedFood { return &f }
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/nutrition/...
```

Expected: FAIL with `undefined: nutrition.NewRouter` (and friends).

- [ ] **Step 3: Implement the router**

Create `server/internal/nutrition/router.go`:

```go
package nutrition

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"
)

// Provider is the per-source capability the router consumes.
type Provider interface {
	Source() Source
	Search(ctx context.Context, logger *slog.Logger, query string, hint Hint, max int) ([]NormalizedFood, error)
	LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*NormalizedFood, error)
}

// RouterConfig holds the three provider clients and timeout knobs.
type RouterConfig struct {
	USDA, FS, OFF       Provider
	PerProviderTimeout  time.Duration
	OverallBudget       time.Duration
}

// Router executes the routing tables in spec §3.
type Router struct {
	cfg RouterConfig
}

// NewRouter returns a new Router. Defaults: per-provider 1.5s, overall 3.5s.
func NewRouter(cfg RouterConfig) *Router {
	if cfg.PerProviderTimeout == 0 {
		cfg.PerProviderTimeout = 1500 * time.Millisecond
	}
	if cfg.OverallBudget == 0 {
		cfg.OverallBudget = 3500 * time.Millisecond
	}
	return &Router{cfg: cfg}
}

func (r *Router) providersFor(hint Hint) []Provider {
	switch hint {
	case HintBranded:
		return []Provider{r.cfg.FS, r.cfg.OFF, r.cfg.USDA}
	case HintRestaurant:
		return []Provider{r.cfg.FS, r.cfg.USDA} // skip OFF per spec
	default:
		return []Provider{r.cfg.USDA, r.cfg.FS, r.cfg.OFF}
	}
}

// SearchByName runs the routing chain for hint, falling through low-confidence results.
func (r *Router) SearchByName(ctx context.Context, logger *slog.Logger, query string, hint Hint, max int) (SearchResponse, error) {
	if max <= 0 {
		max = 3
	}
	ctx, cancel := context.WithTimeout(ctx, r.cfg.OverallBudget)
	defer cancel()

	chain := r.providersFor(hint)
	var best []NormalizedFood
	bestSrc := Source("")
	mix := map[Source]int{}
	for _, p := range chain {
		if p == nil {
			continue
		}
		results, err := r.callSearch(ctx, logger, p, query, hint, max)
		if err != nil {
			logger.Warn("nutrition: provider error in search; falling through", "provider", p.Source(), "error", err)
			continue
		}
		rankByQuery(query, results)
		// Are any results high-confidence?
		highCount := 0
		for _, f := range results {
			if f.Confidence == ConfidenceHigh {
				highCount++
			}
		}
		if highCount >= max {
			mix[p.Source()] = len(results)
			return SearchResponse{
				Foods:       trim(results, max),
				ProviderMix: mix,
				Degraded:    false,
			}, nil
		}
		if best == nil || betterResults(results, best) {
			best = results
			bestSrc = p.Source()
		}
		if ctx.Err() != nil {
			break
		}
	}
	if bestSrc != "" {
		mix[bestSrc] = len(best)
	}
	return SearchResponse{
		Foods:       trim(best, max),
		ProviderMix: mix,
		Degraded:    len(best) == 0 || !allHigh(best),
	}, nil
}

// LookupByBarcode walks OFF → FS → USDA, returning the first high-confidence hit.
func (r *Router) LookupByBarcode(ctx context.Context, logger *slog.Logger, barcode string) (BarcodeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, r.cfg.OverallBudget)
	defer cancel()

	tried := []Source{}
	var best *NormalizedFood
	for _, p := range []Provider{r.cfg.OFF, r.cfg.FS, r.cfg.USDA} {
		if p == nil {
			continue
		}
		tried = append(tried, p.Source())
		result, err := r.callBarcode(ctx, logger, p, barcode)
		if err != nil {
			logger.Warn("nutrition: provider error in barcode; falling through", "provider", p.Source(), "error", err)
			continue
		}
		if result == nil {
			continue
		}
		if result.Confidence == ConfidenceHigh {
			return BarcodeResponse{Food: result, ProvidersTried: tried, Degraded: false}, nil
		}
		if best == nil || scoreFor(*result) > scoreFor(*best) {
			best = result
		}
		if ctx.Err() != nil {
			break
		}
	}
	return BarcodeResponse{Food: best, ProvidersTried: tried, Degraded: best == nil || best.Confidence != ConfidenceHigh}, nil
}

func (r *Router) callSearch(ctx context.Context, logger *slog.Logger, p Provider, query string, hint Hint, max int) ([]NormalizedFood, error) {
	cctx, cancel := context.WithTimeout(ctx, r.cfg.PerProviderTimeout)
	defer cancel()
	return p.Search(cctx, logger, query, hint, max)
}

func (r *Router) callBarcode(ctx context.Context, logger *slog.Logger, p Provider, barcode string) (*NormalizedFood, error) {
	cctx, cancel := context.WithTimeout(ctx, r.cfg.PerProviderTimeout)
	defer cancel()
	return p.LookupBarcode(cctx, logger, barcode)
}

// rankByQuery applies a simple string-similarity boost to each result's MatchScore
// so that, given two providers, the better name match wins ties.
func rankByQuery(query string, results []NormalizedFood) {
	q := strings.ToLower(query)
	for i := range results {
		nameSim := 0.0
		name := strings.ToLower(results[i].Name)
		if strings.Contains(name, q) {
			nameSim = 1.0
		} else if anyTokenOverlap(name, q) {
			nameSim = 0.5
		}
		results[i].MatchScore = (results[i].MatchScore + nameSim) / 2
	}
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].MatchScore > results[j].MatchScore
	})
}

func anyTokenOverlap(a, b string) bool {
	at := strings.Fields(a)
	bt := strings.Fields(b)
	set := map[string]struct{}{}
	for _, t := range at {
		set[t] = struct{}{}
	}
	for _, t := range bt {
		if _, ok := set[t]; ok {
			return true
		}
	}
	return false
}

func scoreFor(f NormalizedFood) float64 {
	switch f.Confidence {
	case ConfidenceHigh:
		return 2 + f.MatchScore
	case ConfidenceMedium:
		return 1 + f.MatchScore
	default:
		return f.MatchScore
	}
}

func betterResults(a, b []NormalizedFood) bool {
	if len(a) == 0 {
		return false
	}
	if len(b) == 0 {
		return true
	}
	return scoreFor(a[0]) > scoreFor(b[0])
}

func allHigh(rs []NormalizedFood) bool {
	for _, r := range rs {
		if r.Confidence != ConfidenceHigh {
			return false
		}
	}
	return len(rs) > 0
}

func trim(rs []NormalizedFood, max int) []NormalizedFood {
	if len(rs) > max {
		return rs[:max]
	}
	return rs
}

// ErrAllProvidersFailed is reserved for the future case where we want to
// distinguish "no hit anywhere" from a routing-internal error; currently the
// router never returns it (callers see {nil, []} for "no hit").
var ErrAllProvidersFailed = errors.New("nutrition: all providers failed")
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/nutrition/...
```

Expected: PASS for all router tests and existing schema tests.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/router.go server/internal/nutrition/router_test.go
git commit -m "feat(nutrition): router with fallback chains and budget timeouts"
```

---

## Task 8: DynamoDB cache

Get/Put with TTL. A small interface (`dynamoAPI`) defined locally so tests don't need localstack.

**Files:**
- Create: `server/internal/nutrition/cache.go`
- Create: `server/internal/nutrition/cache_test.go`

- [ ] **Step 1: Write failing tests**

Create `server/internal/nutrition/cache_test.go`:

```go
package nutrition_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamotypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

type fakeDDB struct {
	store    map[string]string
	getErr   error
	putErr   error
	getCalls int
	putCalls int
}

func (f *fakeDDB) GetItem(ctx context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	pk := in.Key["cache_key"].(*dynamotypes.AttributeValueMemberS).Value
	v, ok := f.store[pk]
	if !ok {
		return &dynamodb.GetItemOutput{}, nil
	}
	return &dynamodb.GetItemOutput{
		Item: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: pk},
			"result":    &dynamotypes.AttributeValueMemberS{Value: v},
			"ttl":       &dynamotypes.AttributeValueMemberN{Value: "9999999999"},
		},
	}, nil
}

func (f *fakeDDB) PutItem(ctx context.Context, in *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	f.putCalls++
	if f.putErr != nil {
		return nil, f.putErr
	}
	if f.store == nil {
		f.store = map[string]string{}
	}
	pk := in.Item["cache_key"].(*dynamotypes.AttributeValueMemberS).Value
	res := in.Item["result"].(*dynamotypes.AttributeValueMemberS).Value
	f.store[pk] = res
	return &dynamodb.PutItemOutput{}, nil
}

func qlc() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestCache_BarcodeKey_RoundTrip(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl-test")
	resp := nutrition.BarcodeResponse{
		Food: &nutrition.NormalizedFood{Source: nutrition.SourceOFF, Name: "x", Confidence: nutrition.ConfidenceHigh},
	}
	if err := c.PutBarcode(context.Background(), qlc(), "12345", resp, time.Hour); err != nil {
		t.Fatalf("PutBarcode: %v", err)
	}
	if ddb.putCalls != 1 {
		t.Errorf("put calls=%d", ddb.putCalls)
	}
	got, ok, err := c.GetBarcode(context.Background(), qlc(), "12345")
	if err != nil || !ok {
		t.Fatalf("GetBarcode ok=%v err=%v", ok, err)
	}
	if got.Food.Name != "x" {
		t.Errorf("round-trip lost data")
	}
}

func TestCache_SearchKey_NormalizesQueryAndHint(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl")
	resp := nutrition.SearchResponse{Foods: []nutrition.NormalizedFood{{Source: nutrition.SourceUSDA, Confidence: nutrition.ConfidenceHigh}}}

	if err := c.PutSearch(context.Background(), qlc(), "  Apple, Raw  ", nutrition.HintNone, resp, time.Hour); err != nil {
		t.Fatalf("PutSearch: %v", err)
	}
	got, ok, err := c.GetSearch(context.Background(), qlc(), "apple, raw", nutrition.HintNone)
	if err != nil || !ok {
		t.Fatalf("GetSearch ok=%v err=%v", ok, err)
	}
	if len(got.Foods) != 1 {
		t.Errorf("expected 1 food, got %d", len(got.Foods))
	}
}

func TestCache_RefusesToWriteLowConfidenceOrDegraded(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl")

	// Degraded
	if err := c.PutBarcode(context.Background(), qlc(), "1", nutrition.BarcodeResponse{Degraded: true}, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}
	// Low confidence
	low := nutrition.BarcodeResponse{Food: &nutrition.NormalizedFood{Confidence: nutrition.ConfidenceLow}}
	if err := c.PutBarcode(context.Background(), qlc(), "2", low, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}
	if ddb.putCalls != 0 {
		t.Errorf("expected 0 puts; got %d", ddb.putCalls)
	}
}

func TestCache_PropagatesGetItemError(t *testing.T) {
	t.Parallel()
	want := errors.New("ddb down")
	ddb := &fakeDDB{getErr: want}
	c := nutrition.NewCache(ddb, "tbl")
	_, _, err := c.GetBarcode(context.Background(), qlc(), "1")
	if !errors.Is(err, want) {
		t.Fatalf("expected wrapped %v, got %v", want, err)
	}
}

```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/nutrition/...
```

Expected: FAIL with `undefined: nutrition.NewCache`.

- [ ] **Step 3: Implement the cache**

Create `server/internal/nutrition/cache.go`:

```go
package nutrition

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamotypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// DynamoAPI is the subset of the DynamoDB client we use; defined to allow fake
// implementations in tests without spinning up localstack.
type DynamoAPI interface {
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(ctx context.Context, in *dynamodb.PutItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
}

// Cache stores BarcodeResponse / SearchResponse JSON keyed by query kind.
type Cache struct {
	ddb       DynamoAPI
	tableName string
}

// NewCache builds a Cache. tableName is the DynamoDB table name.
func NewCache(ddb DynamoAPI, tableName string) *Cache {
	return &Cache{ddb: ddb, tableName: tableName}
}

// keys ---------------------------------------------------------------

func barcodeKey(barcode string) string {
	return "barcode:" + strings.TrimSpace(barcode)
}

func searchKey(query string, hint Hint) string {
	q := strings.ToLower(strings.TrimSpace(query))
	return "search:" + q + ":" + string(hint)
}

// shouldWrite encodes the spec §4 cache-write rule.
func shouldWriteBarcode(b BarcodeResponse) bool {
	if b.Degraded || b.Food == nil {
		return false
	}
	return b.Food.Confidence == ConfidenceHigh
}

func shouldWriteSearch(s SearchResponse) bool {
	if s.Degraded || len(s.Foods) == 0 {
		return false
	}
	return s.Foods[0].Confidence == ConfidenceHigh
}

// GetBarcode --------------------------------------------------------

// GetBarcode returns the cached response if present.
func (c *Cache) GetBarcode(ctx context.Context, logger *slog.Logger, barcode string) (BarcodeResponse, bool, error) {
	var out BarcodeResponse
	raw, ok, err := c.getRaw(ctx, logger, barcodeKey(barcode))
	if err != nil || !ok {
		return out, ok, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, false, fmt.Errorf("cache decode: %w", err)
	}
	return out, true, nil
}

// PutBarcode writes the response if the cache-write rule allows it.
func (c *Cache) PutBarcode(ctx context.Context, logger *slog.Logger, barcode string, b BarcodeResponse, ttl time.Duration) error {
	if !shouldWriteBarcode(b) {
		return nil
	}
	return c.putRaw(ctx, logger, barcodeKey(barcode), b, ttl)
}

// GetSearch / PutSearch ---------------------------------------------

func (c *Cache) GetSearch(ctx context.Context, logger *slog.Logger, query string, hint Hint) (SearchResponse, bool, error) {
	var out SearchResponse
	raw, ok, err := c.getRaw(ctx, logger, searchKey(query, hint))
	if err != nil || !ok {
		return out, ok, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, false, fmt.Errorf("cache decode: %w", err)
	}
	return out, true, nil
}

func (c *Cache) PutSearch(ctx context.Context, logger *slog.Logger, query string, hint Hint, s SearchResponse, ttl time.Duration) error {
	if !shouldWriteSearch(s) {
		return nil
	}
	return c.putRaw(ctx, logger, searchKey(query, hint), s, ttl)
}

// raw helpers -------------------------------------------------------

func (c *Cache) getRaw(ctx context.Context, logger *slog.Logger, key string) (string, bool, error) {
	resp, err := c.ddb.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(c.tableName),
		Key: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: key},
		},
	})
	if err != nil {
		return "", false, fmt.Errorf("cache get: %w", err)
	}
	if len(resp.Item) == 0 {
		return "", false, nil
	}
	v, ok := resp.Item["result"].(*dynamotypes.AttributeValueMemberS)
	if !ok {
		return "", false, nil
	}
	return v.Value, true, nil
}

func (c *Cache) putRaw(ctx context.Context, logger *slog.Logger, key string, value any, ttl time.Duration) error {
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache encode: %w", err)
	}
	ttlEpoch := time.Now().Add(ttl).Unix()
	_, err = c.ddb.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(c.tableName),
		Item: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: key},
			"result":    &dynamotypes.AttributeValueMemberS{Value: string(b)},
			"ttl":       &dynamotypes.AttributeValueMemberN{Value: strconv.FormatInt(ttlEpoch, 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("cache put: %w", err)
	}
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/nutrition/...
```

Expected: PASS for cache tests and existing tests.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrition/cache.go server/internal/nutrition/cache_test.go
git commit -m "feat(nutrition): DynamoDB cache with TTL and confidence-gated writes"
```

---

## Task 9: Lambda entry point

The `cmd/nutrition-mcp/main.go` Lambda binary: parses Bedrock action-group events, dispatches to router, writes/reads cache, returns shaped responses.

**Files:**
- Create: `server/cmd/nutrition-mcp/main.go`
- Create: `server/cmd/nutrition-mcp/main_test.go`

- [ ] **Step 1: Write failing tests**

Create `server/cmd/nutrition-mcp/main_test.go`:

```go
package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

type stubProvider struct {
	src        nutrition.Source
	barcodeRsp *nutrition.NormalizedFood
	searchRsp  []nutrition.NormalizedFood
}

func (s *stubProvider) Source() nutrition.Source { return s.src }
func (s *stubProvider) Search(_ context.Context, _ *slog.Logger, _ string, _ nutrition.Hint, _ int) ([]nutrition.NormalizedFood, error) {
	return s.searchRsp, nil
}
func (s *stubProvider) LookupBarcode(_ context.Context, _ *slog.Logger, _ string) (*nutrition.NormalizedFood, error) {
	return s.barcodeRsp, nil
}

func ql() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func ptr[T any](v T) *T { return &v }

func highApple(src nutrition.Source) *nutrition.NormalizedFood {
	return &nutrition.NormalizedFood{
		Source: src, Name: "Apple, raw",
		Nutrition: nutrition.Nutrients{
			Kcal: ptr(52.0), ProteinG: ptr(0.26), CarbsG: ptr(13.8), FatG: ptr(0.17),
			FiberG: ptr(2.4), SugarsG: ptr(10.4),
		},
		Confidence: nutrition.ConfidenceHigh,
	}
}

func TestHandleRequest_BarcodeOK(t *testing.T) {
	t.Parallel()
	off := &stubProvider{src: nutrition.SourceOFF, barcodeRsp: highApple(nutrition.SourceOFF)}
	router := nutrition.NewRouter(nutrition.RouterConfig{OFF: off})
	h := &handler{router: router, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/barcode",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"application/json": {"properties": []any{map[string]any{"name": "barcode", "value": "3017620422003"}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
	if !strings.Contains(resp.Response.ResponseBody["application/json"].Body, `"source":"off"`) {
		t.Errorf("expected off source in body: %s", resp.Response.ResponseBody["application/json"].Body)
	}
}

func TestHandleRequest_SearchOK(t *testing.T) {
	t.Parallel()
	usda := &stubProvider{src: nutrition.SourceUSDA, searchRsp: []nutrition.NormalizedFood{*highApple(nutrition.SourceUSDA)}}
	router := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda})
	h := &handler{router: router, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/search",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"application/json": {"properties": []any{
				map[string]any{"name": "query", "value": "apple"},
				map[string]any{"name": "hint", "value": ""},
				map[string]any{"name": "maxResults", "value": float64(1)},
			}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
}

func TestHandleRequest_UnknownPath_404(t *testing.T) {
	t.Parallel()
	router := nutrition.NewRouter(nutrition.RouterConfig{})
	h := &handler{router: router, logger: ql()}
	req := bedrockRequest{APIPath: "/unknown", HTTPMethod: "POST"}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 404 {
		t.Errorf("status=%d", resp.Response.HTTPStatusCode)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./cmd/nutrition-mcp/...
```

Expected: FAIL with `undefined: handler` etc.

- [ ] **Step 3: Implement the Lambda entry point**

Create `server/cmd/nutrition-mcp/main.go`:

```go
// Package main is the nutrition-mcp Lambda: a Bedrock action group executor
// that exposes lookupByBarcode and searchByName tools backed by a multi-provider
// router with DynamoDB caching.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/fatsecret"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/off"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/usda"
)

// bedrockRequest is the shape Bedrock sends to action-group Lambdas.
type bedrockRequest struct {
	MessageVersion string                            `json:"messageVersion"`
	ActionGroup    string                            `json:"actionGroup"`
	APIPath        string                            `json:"apiPath"`
	HTTPMethod     string                            `json:"httpMethod"`
	Parameters     []bedrockParam                    `json:"parameters"`
	RequestBody    map[string]map[string]any         `json:"requestBody"`
	SessionID      string                            `json:"sessionId"`
}

type bedrockParam struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type bedrockResponse struct {
	MessageVersion string                  `json:"messageVersion"`
	Response       bedrockResponseDetails  `json:"response"`
}

type bedrockResponseDetails struct {
	ActionGroup    string                            `json:"actionGroup"`
	APIPath        string                            `json:"apiPath"`
	HTTPMethod     string                            `json:"httpMethod"`
	HTTPStatusCode int                               `json:"httpStatusCode"`
	ResponseBody   map[string]bedrockResponseContent `json:"responseBody"`
}

type bedrockResponseContent struct {
	Body string `json:"body"`
}

// handler holds the wired dependencies.
type handler struct {
	router *nutrition.Router
	cache  *nutrition.Cache
	logger *slog.Logger
}

func (h *handler) handle(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
	switch req.APIPath {
	case "/barcode":
		return h.barcode(ctx, req)
	case "/search":
		return h.search(ctx, req)
	default:
		return makeResp(req, http.StatusNotFound, `{"error":"not found"}`), nil
	}
}

func (h *handler) barcode(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
	barcode := extractStringParam(req, "barcode")
	if barcode == "" {
		return makeResp(req, http.StatusBadRequest, `{"error":"barcode required"}`), nil
	}
	if h.cache != nil {
		if cached, ok, err := h.cache.GetBarcode(ctx, h.logger, barcode); err == nil && ok {
			body, _ := json.Marshal(cached)
			return makeResp(req, http.StatusOK, string(body)), nil
		}
	}
	resp, err := h.router.LookupByBarcode(ctx, h.logger, barcode)
	if err != nil {
		h.logger.Error("nutrition: barcode router error", "error", err)
		return makeResp(req, http.StatusInternalServerError, `{"error":"internal"}`), nil
	}
	if h.cache != nil {
		_ = h.cache.PutBarcode(ctx, h.logger, barcode, resp, 30*24*time.Hour)
	}
	body, _ := json.Marshal(resp)
	return makeResp(req, http.StatusOK, string(body)), nil
}

func (h *handler) search(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
	query := extractStringParam(req, "query")
	if query == "" {
		return makeResp(req, http.StatusBadRequest, `{"error":"query required"}`), nil
	}
	hint := nutrition.Hint(extractStringParam(req, "hint"))
	max := extractIntParam(req, "maxResults", 3)
	if h.cache != nil {
		if cached, ok, err := h.cache.GetSearch(ctx, h.logger, query, hint); err == nil && ok {
			body, _ := json.Marshal(cached)
			return makeResp(req, http.StatusOK, string(body)), nil
		}
	}
	resp, err := h.router.SearchByName(ctx, h.logger, query, hint, max)
	if err != nil {
		h.logger.Error("nutrition: search router error", "error", err)
		return makeResp(req, http.StatusInternalServerError, `{"error":"internal"}`), nil
	}
	if h.cache != nil {
		_ = h.cache.PutSearch(ctx, h.logger, query, hint, resp, 7*24*time.Hour)
	}
	body, _ := json.Marshal(resp)
	return makeResp(req, http.StatusOK, string(body)), nil
}

func makeResp(req bedrockRequest, status int, body string) bedrockResponse {
	return bedrockResponse{
		MessageVersion: "1.0",
		Response: bedrockResponseDetails{
			ActionGroup:    req.ActionGroup,
			APIPath:        req.APIPath,
			HTTPMethod:     req.HTTPMethod,
			HTTPStatusCode: status,
			ResponseBody:   map[string]bedrockResponseContent{"application/json": {Body: body}},
		},
	}
}

// extractStringParam handles both Bedrock body shapes (properties array; named parameters list).
func extractStringParam(req bedrockRequest, name string) string {
	if v := propertyValue(req.RequestBody, name); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	for _, p := range req.Parameters {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

func extractIntParam(req bedrockRequest, name string, def int) int {
	if v := propertyValue(req.RequestBody, name); v != nil {
		switch x := v.(type) {
		case float64:
			return int(x)
		case int:
			return x
		}
	}
	for _, p := range req.Parameters {
		if p.Name == name {
			var i int
			if _, err := fmt.Sscanf(p.Value, "%d", &i); err == nil {
				return i
			}
		}
	}
	return def
}

func propertyValue(body map[string]map[string]any, name string) any {
	for _, content := range body {
		if props, ok := content["properties"].([]any); ok {
			for _, p := range props {
				if pm, ok := p.(map[string]any); ok {
					if n, _ := pm["name"].(string); n == name {
						return pm["value"]
					}
				}
			}
		}
	}
	return nil
}

// --- main / wiring ------------------------------------------------------------

func main() {
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	h, err := buildHandler(ctx, logger)
	if err != nil {
		logger.Error("nutrition-mcp: failed to initialize", "error", err)
		os.Exit(1)
	}
	lambda.Start(func(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
		return h.handle(ctx, req)
	})
}

func buildHandler(ctx context.Context, logger *slog.Logger) (*handler, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}

	usdaKey := os.Getenv("USDA_API_KEY")
	if usdaKey == "" {
		return nil, errors.New("USDA_API_KEY not set")
	}

	fsClientID, fsClientSecret, err := loadFSSecret(ctx, awsCfg, os.Getenv("FS_SECRET_ARN"))
	if err != nil {
		return nil, fmt.Errorf("fatsecret secret: %w", err)
	}

	apiBase := fatsecret.DefaultAPIBaseURL
	oauthBase := fatsecret.DefaultOAuthBaseURL
	if mock := os.Getenv("FS_MOCK_URL"); mock != "" {
		apiBase, oauthBase = mock, mock
	}

	router := nutrition.NewRouter(nutrition.RouterConfig{
		USDA: usda.NewClient(usda.Config{APIKey: usdaKey}),
		OFF:  off.NewClient(off.Config{}),
		FS:   fatsecret.NewClient(fatsecret.Config{ClientID: fsClientID, ClientSecret: fsClientSecret, APIBaseURL: apiBase, OAuthBaseURL: oauthBase}),
	})

	var cache *nutrition.Cache
	if tbl := os.Getenv("NUTRITION_CACHE_TABLE"); tbl != "" {
		cache = nutrition.NewCache(dynamodb.NewFromConfig(awsCfg), tbl)
	}

	return &handler{router: router, cache: cache, logger: logger}, nil
}

func loadFSSecret(ctx context.Context, awsCfg aws.Config, arn string) (string, string, error) {
	// allow plain env vars for local dev (and tests)
	if cid := os.Getenv("FS_CLIENT_ID"); cid != "" {
		return cid, os.Getenv("FS_CLIENT_SECRET"), nil
	}
	if arn == "" {
		return "", "", errors.New("FS_SECRET_ARN not set and no FS_CLIENT_ID env var")
	}
	sm := secretsmanager.NewFromConfig(awsCfg)
	out, err := sm.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: &arn})
	if err != nil {
		return "", "", err
	}
	if out.SecretString == nil {
		return "", "", errors.New("empty secret")
	}
	var s struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal([]byte(*out.SecretString), &s); err != nil {
		return "", "", err
	}
	return s.ClientID, s.ClientSecret, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./cmd/nutrition-mcp/...
```

Expected: PASS for all three handler tests. Build should succeed.

- [ ] **Step 5: Commit**

```bash
git add server/cmd/nutrition-mcp
git commit -m "feat(nutrition-mcp): Lambda entry point with router and cache wiring"
```

---

## Task 10: New OpenAPI schema for the Bedrock agent

The agent-facing OpenAPI for the new tool surface.

**Files:**
- Modify: `server/internal/ai/schema.go` (add `getNutritionMCPSchema`)
- Create: `server/internal/ai/schema_test.go` (verify the schema parses as valid OpenAPI 3.0)

- [ ] **Step 1: Write the failing test**

Create `server/internal/ai/schema_test.go`:

```go
package ai

import (
	"encoding/json"
	"testing"
)

func TestGetNutritionMCPSchema_IsValidOpenAPIWithBothPaths(t *testing.T) {
	t.Parallel()
	raw := getNutritionMCPSchema()
	var s struct {
		OpenAPI string                            `json:"openapi"`
		Paths   map[string]map[string]any         `json:"paths"`
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("schema not valid JSON: %v", err)
	}
	if s.OpenAPI != "3.0.0" {
		t.Errorf("openapi=%q want 3.0.0", s.OpenAPI)
	}
	for _, p := range []string{"/barcode", "/search"} {
		if _, ok := s.Paths[p]; !ok {
			t.Errorf("missing path %s", p)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/ai/...
```

Expected: FAIL with `undefined: getNutritionMCPSchema`.

- [ ] **Step 3: Implement the schema**

Append to `server/internal/ai/schema.go`:

```go
// getNutritionMCPSchema returns the OpenAPI schema for the multi-provider
// nutrition MCP. Two tools, both returning fully-populated nutrition data.
func getNutritionMCPSchema() string {
	return `{
  "openapi": "3.0.0",
  "info": {
    "title": "Nutrition MCP",
    "version": "1.0.0",
    "description": "Multi-provider nutrition lookup (USDA, Open Food Facts, FatSecret). Use lookupByBarcode for UPC scans; use searchByName for food descriptions. Both tools return normalized nutrition values per 100g and a serving-anchored breakdown when known."
  },
  "paths": {
    "/barcode": {
      "post": {
        "operationId": "lookupByBarcode",
        "summary": "Look up nutrition for a packaged food by its UPC/GTIN barcode",
        "description": "Returns the best single match across providers, or null if no provider recognizes the barcode.",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "properties": {
                  "barcode": {
                    "type": "string",
                    "description": "GTIN-13 or UPC-12 barcode (digits only)"
                  }
                },
                "required": ["barcode"]
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "Best match (or null) plus the providers that were tried.",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "properties": {
                    "food": {"$ref": "#/components/schemas/NormalizedFood", "nullable": true},
                    "providers_tried": {"type": "array", "items": {"type": "string"}},
                    "degraded": {"type": "boolean"}
                  }
                }
              }
            }
          }
        }
      }
    },
    "/search": {
      "post": {
        "operationId": "searchByName",
        "summary": "Search for a food by free-text name and get nutrition for the top matches",
        "description": "Returns up to maxResults normalized matches. Pass hint to steer routing when you have context (generic/branded/restaurant).",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "properties": {
                  "query": {"type": "string", "description": "Free-text food description, e.g. 'chicken breast, grilled'"},
                  "hint": {"type": "string", "enum": ["", "generic", "branded", "restaurant"], "description": "Optional routing hint."},
                  "maxResults": {"type": "integer", "default": 3, "minimum": 1, "maximum": 10}
                },
                "required": ["query"]
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "Top normalized matches plus a count of which providers contributed.",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "properties": {
                    "foods": {"type": "array", "items": {"$ref": "#/components/schemas/NormalizedFood"}},
                    "provider_mix": {"type": "object", "additionalProperties": {"type": "integer"}},
                    "degraded": {"type": "boolean"}
                  }
                }
              }
            }
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "NormalizedFood": {
        "type": "object",
        "properties": {
          "source": {"type": "string", "enum": ["usda", "off", "fatsecret"]},
          "source_id": {"type": "string"},
          "name": {"type": "string"},
          "brand": {"type": "string"},
          "food_type": {"type": "string", "enum": ["generic", "branded", "restaurant", "unknown"]},
          "barcode": {"type": "string"},
          "nutrition_per_100g": {"$ref": "#/components/schemas/Nutrients"},
          "serving": {
            "type": "object",
            "nullable": true,
            "properties": {
              "description": {"type": "string"},
              "grams": {"type": "number", "nullable": true},
              "nutrition": {"$ref": "#/components/schemas/Nutrients"}
            }
          },
          "confidence": {"type": "string", "enum": ["high", "medium", "low"]},
          "match_score": {"type": "number"}
        }
      },
      "Nutrients": {
        "type": "object",
        "properties": {
          "kcal": {"type": "number", "nullable": true},
          "protein_g": {"type": "number", "nullable": true},
          "carbs_g": {"type": "number", "nullable": true},
          "fat_g": {"type": "number", "nullable": true},
          "fiber_g": {"type": "number", "nullable": true},
          "sugars_g": {"type": "number", "nullable": true},
          "sodium_mg": {"type": "number", "nullable": true},
          "saturated_fat_g": {"type": "number", "nullable": true}
        }
      }
    }
  }
}`
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/ai/...
```

Expected: PASS for the new schema test (and the existing tests, if any).

- [ ] **Step 5: Commit**

```bash
git add server/internal/ai/schema.go server/internal/ai/schema_test.go
git commit -m "feat(ai): OpenAPI schema for nutrition MCP"
```

---

## Task 11: MCP_LAMBDA_ARN-driven action group selection in bedrock.go

Replace the hard-coded `usda-nutrition-mcp` action group with a single env var that drives both the executor ARN and the OpenAPI schema. This is the single-variable cutover/rollback mechanism in spec §7.

**Files:**
- Modify: `server/internal/ai/bedrock.go:48-59` (the `actionGroups` literal)
- Create: `server/internal/ai/bedrock_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/ai/bedrock_test.go`:

```go
package ai

import (
	"strings"
	"testing"
)

func TestSelectActionGroup_NutritionLambdaPicksNewSchema(t *testing.T) {
	t.Parallel()
	name, _, schema := selectActionGroup("arn:aws:lambda:us-east-1:111:function:nutrits-staging-nutrition-mcp")
	if !strings.Contains(name, "Nutrition") {
		t.Errorf("name=%q", name)
	}
	if !strings.Contains(schema, `"operationId": "lookupByBarcode"`) {
		t.Errorf("schema does not look like the nutrition schema")
	}
}

func TestSelectActionGroup_USDALambdaKeepsOldSchema(t *testing.T) {
	t.Parallel()
	name, _, schema := selectActionGroup("arn:aws:lambda:us-east-1:111:function:nutrits-prod-usda-nutrition-mcp")
	if !strings.Contains(name, "USDA") {
		t.Errorf("name=%q", name)
	}
	if !strings.Contains(schema, `"operationId": "searchFoods"`) {
		t.Errorf("schema does not look like the USDA schema")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/ai/...
```

Expected: FAIL with `undefined: selectActionGroup`.

- [ ] **Step 3: Add selectActionGroup and switch bedrock.go to use MCP_LAMBDA_ARN**

In `server/internal/ai/bedrock.go`, replace the existing `actionGroups` literal (lines 48-59):

```go
	// Define the action group for USDA nutrition lookup
	actionGroups := []types.AgentActionGroup{
		{
			ActionGroupName: stringPtr("USDANutritionTools"),
			Description:     stringPtr("Tools for accessing USDA Food Data Central nutrition data"),
			ActionGroupExecutor: &types.ActionGroupExecutorMemberLambda{
				Value: "arn:aws:lambda:" + os.Getenv("AWS_REGION") + ":" + os.Getenv("AWS_ACCOUNT_ID") + ":function:" + os.Getenv("PROJECT_NAME") + "-" + os.Getenv("ENVIRONMENT") + "-usda-nutrition-mcp",
			},
			ApiSchema: &types.APISchemaMemberPayload{
				Value: getUSDAActionSchema(),
			},
		},
	}
```

with:

```go
	// Pick the action group from MCP_LAMBDA_ARN. The env var carries the
	// executor ARN; the schema is selected by inspecting the function name in
	// the ARN. This lets staging/prod cut over (and roll back) by flipping a
	// single Lambda env var — no code redeploy.
	mcpARN := os.Getenv("MCP_LAMBDA_ARN")
	if mcpARN == "" {
		// Legacy default for environments that haven't been migrated yet.
		mcpARN = "arn:aws:lambda:" + os.Getenv("AWS_REGION") + ":" + os.Getenv("AWS_ACCOUNT_ID") + ":function:" + os.Getenv("PROJECT_NAME") + "-" + os.Getenv("ENVIRONMENT") + "-usda-nutrition-mcp"
	}
	groupName, description, schema := selectActionGroup(mcpARN)
	actionGroups := []types.AgentActionGroup{
		{
			ActionGroupName:     stringPtr(groupName),
			Description:         stringPtr(description),
			ActionGroupExecutor: &types.ActionGroupExecutorMemberLambda{Value: mcpARN},
			ApiSchema:           &types.APISchemaMemberPayload{Value: schema},
		},
	}
```

Append the helper at the bottom of the file:

```go
// selectActionGroup returns (group name, description, OpenAPI schema string)
// based on the Lambda function name embedded in the provided ARN.
//
// Adding a new MCP variant: add a case here that matches its function-name
// suffix and supplies the schema.
func selectActionGroup(lambdaARN string) (string, string, string) {
	if strings.HasSuffix(lambdaARN, "-nutrition-mcp") {
		return "NutritionMCP", "Multi-provider nutrition lookup (USDA, OFF, FatSecret) for the agent.", getNutritionMCPSchema()
	}
	return "USDANutritionTools", "Tools for accessing USDA Food Data Central nutrition data", getUSDAActionSchema()
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/ai/...
```

Expected: PASS for both `selectActionGroup` tests and the existing schema test.

- [ ] **Step 5: Build the whole module to verify no compile breakage**

```bash
go build ./...
```

Expected: clean build.

- [ ] **Step 6: Commit**

```bash
git add server/internal/ai/bedrock.go server/internal/ai/bedrock_test.go
git commit -m "feat(ai): MCP_LAMBDA_ARN-driven action group selection"
```

---

## Task 12: Live integration tests (gated by `-tags integrationTest`)

Hit real USDA / OFF / FatSecret APIs. CI doesn't run by default — operator invokes locally before release.

**Files:**
- Create: `server/internal/nutrition/providers/usda/integration_test.go`
- Create: `server/internal/nutrition/providers/off/integration_test.go`
- Create: `server/internal/nutrition/providers/fatsecret/integration_test.go`

- [ ] **Step 1: USDA live test**

Create `server/internal/nutrition/providers/usda/integration_test.go`:

```go
//go:build integrationTest

package usda_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/usda"
)

func TestLive_AppleSearch(t *testing.T) {
	key := os.Getenv("USDA_API_KEY")
	if key == "" {
		t.Skip("USDA_API_KEY not set; skipping")
	}
	c := usda.NewClient(usda.Config{APIKey: key, Timeout: 5 * time.Second})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	results, err := c.Search(context.Background(), logger, "apple, raw", "", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected ≥1 result for 'apple, raw'")
	}
	if results[0].Nutrition.Kcal == nil {
		t.Fatal("expected populated kcal")
	}
}
```

- [ ] **Step 2: OFF live test**

Create `server/internal/nutrition/providers/off/integration_test.go`:

```go
//go:build integrationTest

package off_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/off"
)

func TestLive_NutellaBarcode(t *testing.T) {
	c := off.NewClient(off.Config{Timeout: 5 * time.Second})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	got, err := c.LookupBarcode(context.Background(), logger, "3017620422003")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got == nil {
		t.Fatal("expected Nutella hit")
	}
	if got.Nutrition.Kcal == nil {
		t.Fatal("expected kcal populated")
	}
}
```

- [ ] **Step 3: FatSecret live test**

Create `server/internal/nutrition/providers/fatsecret/integration_test.go`:

```go
//go:build integrationTest

package fatsecret_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/fatsecret"
)

func TestLive_AppleSearch(t *testing.T) {
	id, secret := os.Getenv("FS_CLIENT_ID"), os.Getenv("FS_CLIENT_SECRET")
	if id == "" || secret == "" {
		t.Skip("FS_CLIENT_ID/FS_CLIENT_SECRET not set; skipping")
	}
	c := fatsecret.NewClient(fatsecret.Config{ClientID: id, ClientSecret: secret, Timeout: 5 * time.Second})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	results, err := c.Search(context.Background(), logger, "apple", 1)
	if err != nil {
		if errors.Is(err, fatsecret.ErrIPNotAllowlisted) {
			t.Fatalf("FatSecret IP not allowlisted — add this host's egress IP in the FatSecret developer console")
		}
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected ≥1 result")
	}
}
```

- [ ] **Step 4: Verify the build tag excludes them by default**

```bash
go test ./internal/nutrition/providers/...
```

Expected: PASS. The integration tests are not compiled or run because the `integrationTest` tag is absent.

- [ ] **Step 5: Verify they compile under the tag**

```bash
go vet -tags integrationTest ./internal/nutrition/providers/...
```

Expected: no errors.

- [ ] **Step 6: Commit**

```bash
git add server/internal/nutrition/providers/usda/integration_test.go \
        server/internal/nutrition/providers/off/integration_test.go \
        server/internal/nutrition/providers/fatsecret/integration_test.go
git commit -m "test: live API integration tests gated by integrationTest tag"
```

---

## Task 13: CI — build, upload, and (optionally) deploy `nutrition-mcp`

`.build.yml` already builds the existing `usda-mcp`. Add a parallel set of steps for the new Lambda so it lands in S3 with every server build and `lambda update-function-code` runs when (and only when) the nutrition Lambda exists in the target environment.

**Files:**
- Modify: `.build.yml` (build-lambdas + deploy-lambdas tasks)

- [ ] **Step 1: Update `build-lambdas` to also build `nutrition-mcp`**

Locate the `- build-lambdas:` block in `.build.yml`. Replace the body so it adds a `nutrition-mcp` build alongside `usda-mcp`. The new block:

```yaml
  - build-lambdas: |
      [ -f ~/.build-server ] || exit 0
      mkdir -p nutrits/build
      echo "Building server lambda..."
      cd nutrits/server
      GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o ../build/bootstrap .
      cd ../build && zip -qj function.zip bootstrap && rm bootstrap
      echo "OK: build/function.zip"
      echo "Building USDA MCP lambda..."
      cd ../server/cmd/usda-mcp
      GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o ../../../build/mcp-bootstrap main.go
      cd ../../../build && zip -qj usda-mcp-function.zip mcp-bootstrap && rm mcp-bootstrap
      echo "OK: build/usda-mcp-function.zip"
      echo "Building Nutrition MCP lambda..."
      cd ../server/cmd/nutrition-mcp
      GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o ../../../build/nutrition-mcp-bootstrap main.go
      cd ../../../build && zip -qj nutrition-mcp-function.zip nutrition-mcp-bootstrap && rm nutrition-mcp-bootstrap
      echo "OK: build/nutrition-mcp-function.zip"
```

- [ ] **Step 2: Update `deploy-lambdas` to upload and deploy `nutrition-mcp` when present**

Locate the `- deploy-lambdas:` block in `.build.yml`. Add a third pair entry and guard the `update-function-code` call so it no-ops cleanly when the target function doesn't yet exist (e.g. before the infra repo adds it). Updated body:

```yaml
  - deploy-lambdas: |
      [ -f ~/.build-server ] || exit 0
      cd nutrits
      env="$(cat ~/.deploy-env)"
      version="$(git rev-parse --short HEAD)"
      echo "Publishing and deploying lambdas to $env..."
      aws s3 cp build/function.zip "s3://$ARTIFACT_BUCKET/server/$version/function.zip" --quiet
      aws s3 cp build/usda-mcp-function.zip "s3://$ARTIFACT_BUCKET/usda-mcp/$version/usda-mcp-function.zip" --quiet
      aws s3 cp build/nutrition-mcp-function.zip "s3://$ARTIFACT_BUCKET/nutrition-mcp/$version/nutrition-mcp-function.zip" --quiet
      for pair in \
          "bedrock-processor:server/$version/function.zip" \
          "usda-nutrition-mcp:usda-mcp/$version/usda-mcp-function.zip" \
          "nutrition-mcp:nutrition-mcp/$version/nutrition-mcp-function.zip"; do
        name="${pair%%:*}"
        key="${pair#*:}"
        fn="${PROJECT}-${env}-${name}"
        if ! aws lambda get-function --function-name "$fn" >/dev/null 2>&1; then
          echo "  Skipping $fn (does not exist yet — infra not deployed)"
          continue
        fi
        echo "  Updating $fn..."
        aws lambda update-function-code \
          --function-name "$fn" \
          --s3-bucket "$ARTIFACT_BUCKET" \
          --s3-key "$key" \
          --output text --query 'FunctionArn'
      done
```

- [ ] **Step 3: Sanity-check the YAML parses**

Run a basic YAML check (the dev image has `python` available if needed; from the worktree root):

```bash
node -e 'const yaml = require("yaml"); yaml.parse(require("fs").readFileSync(".build.yml", "utf8")); console.log("ok");' 2>&1 \
  || echo "yaml lib not installed — visual review only"
```

If the yaml library isn't installed, re-read the file and confirm the indentation matches the surrounding tasks. A misindented step is the most common breakage.

- [ ] **Step 4: Commit**

```bash
git add .build.yml
git commit -m "ci: build + deploy nutrition-mcp lambda alongside usda-mcp"
```

---

## Task 14: Operator runbook for sibling-repo infra changes + cutover

The Terraform changes, Secrets Manager seeding, FatSecret allowlist, and local-dev mock all live outside this repo. Document them as a runbook the operator follows during rollout.

**Files:**
- Create: `docs/superpowers/runbooks/2026-06-04-nutrition-mcp-rollout.md`

- [ ] **Step 1: Write the runbook**

Create `docs/superpowers/runbooks/2026-06-04-nutrition-mcp-rollout.md`:

```markdown
# Nutrition MCP Rollout — Operator Runbook

This runbook covers the work that happens **outside the `nutrits` server repo** to deploy the new `nutrition-mcp` Lambda described in [the design spec](../specs/2026-06-04-multi-provider-nutrition-mcp-design.md). The server-side code changes were already implemented per [the implementation plan](../plans/2026-06-04-multi-provider-nutrition-mcp.md).

## Phase A — One-time per FatSecret app

1. Sign in to https://platform.fatsecret.com → your app → "Manage API → IP Restrictions".
2. Add the NAT Gateway EIP for **shared** (from `tf/shared`; one EIP serves both staging and prod). Find it with:

   ```bash
   cd ../infra
   terraform -chdir=tf/shared output nat_gateway_eip
   ```

3. Save. FatSecret may take up to 24 hours to propagate.
4. Confirm propagation: from a dev shell on the bastion, hit the FS OAuth endpoint. Success = `200` with an `access_token`; failure = `code 21 "Invalid IP address detected"`.

## Phase B — Seed FatSecret credentials in pass

```bash
pass insert nutrits/fatsecret/client_id        # paste id
pass insert nutrits/fatsecret/client_secret    # paste secret
```

## Phase C — Infra repo additions

In the sibling `../infra` repo, edit `tf/modules/nutrits/main.tf` to add:

1. **Secrets Manager secret** for FS credentials (separate from existing app secret):

   ```hcl
   resource "aws_secretsmanager_secret" "fatsecret" {
     name = "nutrits/${var.environment}/fatsecret"
   }
   resource "aws_secretsmanager_secret_version" "fatsecret" {
     secret_id     = aws_secretsmanager_secret.fatsecret.id
     secret_string = jsonencode({
       client_id     = var.fatsecret_client_id
       client_secret = var.fatsecret_client_secret
     })
   }
   ```

2. **DynamoDB cache table:**

   ```hcl
   resource "aws_dynamodb_table" "nutrition_cache" {
     name         = "nutrits-${var.environment}-nutrition-cache"
     billing_mode = "PAY_PER_REQUEST"
     hash_key     = "cache_key"
     attribute {
       name = "cache_key"
       type = "S"
     }
     ttl {
       attribute_name = "ttl"
       enabled        = true
     }
   }
   ```

3. **New Lambda function** (mirrors `aws_lambda_function.usda_mcp` config: same VPC subnets, same SGs, same runtime, same IAM role pattern):

   ```hcl
   resource "aws_lambda_function" "nutrition_mcp" {
     function_name = "nutrits-${var.environment}-nutrition-mcp"
     s3_bucket     = data.aws_s3_bucket.artifacts.bucket
     s3_key        = "nutrition-mcp/${var.version}/nutrition-mcp-function.zip"
     handler       = "bootstrap"
     runtime       = "provided.al2"
     architectures = ["x86_64"]
     role          = aws_iam_role.nutrition_mcp.arn
     timeout       = 10
     memory_size   = 256
     vpc_config {
       subnet_ids         = data.aws_subnets.private.ids
       security_group_ids = [aws_security_group.lambda_egress.id]
     }
     environment {
       variables = {
         USDA_API_KEY          = var.usda_api_key
         FS_SECRET_ARN         = aws_secretsmanager_secret.fatsecret.arn
         NUTRITION_CACHE_TABLE = aws_dynamodb_table.nutrition_cache.name
       }
     }
   }
   ```

4. **IAM role + policy** for the new Lambda — copy the `usda_mcp` role and add `secretsmanager:GetSecretValue` on `aws_secretsmanager_secret.fatsecret.arn`, plus `dynamodb:GetItem` and `dynamodb:PutItem` on `aws_dynamodb_table.nutrition_cache.arn`. Keep VPC permissions identical.

5. Add new TF variables to `tf/nutrits/{staging,prod}/main.tf`:

   ```hcl
   variable "fatsecret_client_id"     { type = string, sensitive = true }
   variable "fatsecret_client_secret" { type = string, sensitive = true }
   ```

6. Surface them at apply time from `pass` per existing convention. In `justfile`:

   ```bash
   export TF_VAR_fatsecret_client_id="$(pass show nutrits/fatsecret/client_id)"
   export TF_VAR_fatsecret_client_secret="$(pass show nutrits/fatsecret/client_secret)"
   ```

## Phase D — Apply staging

```bash
cd ../infra
just deploy-nutrits staging
```

Verify in the AWS console:
- `nutrits-staging-nutrition-mcp` Lambda exists, has the cache + secret env vars set, attached to private subnets.
- `nutrits-staging-nutrition-cache` DynamoDB table exists with TTL enabled.

## Phase E — First deploy of server code

Push the `nutrition-providers` branch (or merge to `staging` per project convention). CI builds and uploads `nutrition-mcp-function.zip`; the deploy step will detect the new Lambda and update its code.

## Phase F — Cut over staging Bedrock to nutrition-mcp

On `nutrits-staging-bedrock-processor`, set the env var:

```
MCP_LAMBDA_ARN = arn:aws:lambda:us-east-1:<acct>:function:nutrits-staging-nutrition-mcp
```

(Drop into the existing TF module's `environment.variables` block on the main Lambda.) Run `just deploy-nutrits staging`. The next `analyze-meal` call will use the new MCP.

## Phase G — Staging smoke test

From any dev shell with `aws lambda invoke`:

```bash
aws lambda invoke --function-name nutrits-staging-bedrock-processor \
  --payload "$(jq -nc '{httpMethod:"POST",path:"/analyze-meal",headers:{Authorization:"Bearer <token>"},body:"{\"description\":\"1 cup brown rice\"}"}')" \
  /tmp/out.json
```

Pass criteria for each probe:
- "1 cup brown rice" (generic) → response references ~124 kcal/100g and "Rice, brown".
- "Cheerios" (branded) → response references General Mills / Cheerios.
- A known Nutella UPC (`3017620422003`) → response references Nutella ~539 kcal/100g.

Rollback if any probe fails: set `MCP_LAMBDA_ARN` back to the USDA Lambda ARN and re-apply.

## Phase H — Soak ~1 week, then cut over prod

Watch Loki for:
- Any `ERROR`-level log with message containing `IP not allowlisted` (Phase A regression).
- Any `degraded: true` rate > a few percent of requests (router is exhausting providers; investigate before cutting over prod).

After ~1 week of clean logs, repeat Phases D–G against prod.

## Phase I — Decommission

Final PR removes:
- `server/cmd/usda-mcp/` (this repo)
- The corresponding `aws_lambda_function.usda_mcp` resource + IAM role in `../infra`
- The two `usda-mcp/...` lines in `.build.yml`

## Pre-cutover checklist (must be true before Phase F)

- [ ] NAT EIP allowlisted in FatSecret developer console
- [ ] `pass` contains `nutrits/fatsecret/client_id` and `client_secret`
- [ ] `nutrits-staging-nutrition-mcp` Lambda deployed with all env vars set
- [ ] `nutrits-staging-nutrition-cache` DynamoDB table exists
- [ ] Staging smoke-test script returns sensible nutrition for all three probe queries
```

- [ ] **Step 2: Commit**

```bash
git add docs/superpowers/runbooks/2026-06-04-nutrition-mcp-rollout.md
git commit -m "docs: nutrition-mcp rollout runbook for sibling infra repo"
```

---

## Task 15: Final test sweep + spec verification

End-to-end check before handing off.

- [ ] **Step 1: Lint and full unit test suite**

```bash
cd server
go vet ./...
go test ./...
```

Expected: `vet` clean; all tests pass.

- [ ] **Step 2: Verify integration tests still compile under the build tag**

```bash
go vet -tags integrationTest ./...
```

Expected: no errors.

- [ ] **Step 3: Confirm the worktree is clean and the branch is ready**

```bash
git status
git log --oneline main..HEAD
```

Expected: no uncommitted files. The commit log shows one commit per task in order.

- [ ] **Step 4: Re-read the spec and walk through each section**

Open `docs/superpowers/specs/2026-06-04-multi-provider-nutrition-mcp-design.md`. For each numbered section, point at the file(s) that implement it:

- §1 Tool surface → `server/internal/ai/schema.go` (`getNutritionMCPSchema`), `server/cmd/nutrition-mcp/main.go` (`/barcode` + `/search` dispatch)
- §2 Normalized schema → `server/internal/nutrition/schema.go`
- §3 Routing → `server/internal/nutrition/router.go`
- §4 Caching → `server/internal/nutrition/cache.go`, infra runbook §Phase C
- §5 Credentials / IP constraint → infra runbook §A,B,C; `cmd/nutrition-mcp/main.go` `buildHandler` + `FS_MOCK_URL`
- §6 Errors / testing → router fall-through code, `fatsecret.ErrIPNotAllowlisted` path, integration tests
- §7 Migration → `selectActionGroup` + `MCP_LAMBDA_ARN` + runbook §F–I + `.build.yml` skip-if-missing guard

If any section has no implementing file, that's a plan-coverage bug — open a follow-up task before merging.

---

## Self-review checklist

After writing all tasks, verified:

- [x] **Spec coverage** — each numbered section (§1 through §7) plus the pre-cutover checklist maps to a task.
- [x] **No placeholders** — every step contains either runnable code, a runnable shell command, or concrete YAML.
- [x] **Type consistency** — `nutrition.NormalizedFood`, `Nutrients`, `Source`, `Hint`, `Confidence`, `Router`, `Cache` are defined once and used identically in every later task. `selectActionGroup` is referenced consistently across `bedrock.go` and its test.
- [x] **File-path consistency** — `server/internal/nutrition/...` and `server/cmd/nutrition-mcp/...` paths match across tasks; `docs/superpowers/` paths follow the project's convention.

## Notes for the executor

- The brainstorming session ran live API calls and captured shape information. The fixture-capture step (Task 1) re-runs those calls against live APIs; if any provider response shape has drifted, adjust the corresponding normalize function and update the fixture.
- The runbook (Task 14) is purely descriptive — it describes work in the *sibling* `../infra` repo. Do not attempt to modify infra files from this repo; switch repos when executing Phase C.
- Do not delete `server/cmd/usda-mcp/` until after Phase H (prod soak) per the spec's side-by-side migration requirement. The final removal is a separate PR explicitly outside this plan.
