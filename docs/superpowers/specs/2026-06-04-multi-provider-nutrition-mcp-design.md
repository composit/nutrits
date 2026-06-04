# Multi-Provider Nutrition MCP — Design

**Status:** approved (brainstorm)
**Authored:** 2026-06-04
**Supersedes:** the single-provider USDA MCP (`server/cmd/usda-mcp`)

## Motivation

The existing Bedrock agent has a single nutrition tool backed by USDA Food Data Central. Two gaps drive this change:

1. **Barcode lookup.** USDA's `foods/search` does not reliably resolve UPCs against its Branded subset. An empirical sweep across three known UPCs returned zero matches.
2. **Branded / restaurant coverage fallback.** USDA's strength is generic foods (Survey/FNDDS, SR Legacy, Foundation). When the user describes a packaged product or restaurant item, USDA either misses or returns a low-confidence entry.

Adding Open Food Facts (OFF) and FatSecret (FS) as alternative resources, with deterministic routing based on query type, addresses both gaps.

## Empirical evidence

A 10-query test set was run live against USDA and OFF in this brainstorming session. FatSecret was blocked on IP-allowlist propagation in its developer console and is characterized from documentation + known properties. The full test set: generic whole food, generic prepared, NL portion phrase, branded-by-name, restaurant chain item, three UPCs (US, EU, snack), uncommon non-Western food, and a typo.

Findings used as design drivers:

- **USDA hit-rate** on generic-food queries: 8/8. Top match is consistently the right entry. Latency 300–600 ms.
- **OFF text search** (via the modern `search.openfoodfacts.org` endpoint, not the legacy `cgi/search.pl`): high recall (10 000-hit pages) but very noisy ranking. For "apple, raw" the top hit was a *chicken-brie-apple stuffed breast*. Sometimes returns matches with no `nutriments` block populated.
- **OFF barcode** (`api/v2/product/{barcode}`): clean, complete, no auth required. Matched 2 of 3 test UPCs; the third (a US Lay's product) wasn't in their database.
- **USDA UPC search**: 0 of 3 test UPCs matched.
- **FatSecret**: IP allowlist requirement is a real production constraint (covered in §5). Documentation claims >90 % UPC hit rate and strong restaurant coverage, which fills OFF's gaps.

## Architecture overview

Replace `cmd/usda-mcp` with a new `cmd/nutrition-mcp` Lambda that exposes a unified tool surface to the Bedrock agent. Internally the Lambda routes by query kind across three providers (USDA, OFF, FatSecret), normalizes their responses into a single schema, caches results in DynamoDB, and returns one answer per agent tool call.

Rejected alternatives:
- **Three separate Bedrock action groups** — pushes provider selection onto the agent, burning tokens and producing non-deterministic ordering.
- **In-app fallback only** (resolve barcode server-side before invoking Bedrock) — useful for the barcode UI path only, doesn't help mid-conversation lookups.

### Code organization

```
server/cmd/nutrition-mcp/
  main.go                      # Lambda entry, Bedrock event handling (ported from usda-mcp)
server/internal/nutrition/
  router.go                    # routes by query kind, runs fallbacks, normalizes
  schema.go                    # NormalizedFood + response envelope types
  cache.go                     # DynamoDB get/put
  providers/
    usda/usda.go               # USDA client (port of existing logic)
    off/off.go                 # Open Food Facts client (barcode + search)
    fatsecret/fatsecret.go     # FatSecret client + OAuth token cache
```

The Bedrock action-group OpenAPI schema in `server/internal/ai/schema.go` is rewritten to describe the new tool surface (§2).

The existing `cmd/usda-mcp` directory is removed at the final migration step (§7); during cutover the two Lambdas coexist.

## §1 — Tool surface (what the Bedrock agent sees)

Two tools, both returning fully-populated nutrition data in a single call. No separate "get details" tool: the existing two-step `search → food` pattern doubles agent latency on every food lookup.

### `lookupByBarcode`

```
POST /barcode
body: { "barcode": "016000275157" }
→ 200 {
    "food": NormalizedFood | null,
    "providers_tried": ["off", "fatsecret"],
    "degraded": false
  }
```

Single best match (or null). Internal routing is sequential: OFF → FS → USDA. See §3.

### `searchByName`

```
POST /search
body: {
  "query": "chicken breast, grilled",
  "hint": "generic" | "branded" | "restaurant" | null,
  "maxResults": 3
}
→ 200 {
    "foods": NormalizedFood[],
    "provider_mix": { "usda": 2, "fatsecret": 1 },
    "degraded": false
  }
```

Returns up to `maxResults` results, each fully populated with nutrition. The optional `hint` lets the agent steer routing when it has context (e.g. user said "I ate a Big Mac" → `hint: "restaurant"`).

### What is lost vs. the current MCP

The agent can no longer browse search results before committing to a single entry. In practice the empirical results show the top match is reliably correct for hint-routed queries; if disambiguation is needed, the lightweight `name` / `brand` / `food_type` fields in each `NormalizedFood` are sufficient without a separate details call.

## §2 — Normalized response schema

Every provider's raw response is mapped into one shape:

```jsonc
NormalizedFood {
  "source":      "usda" | "off" | "fatsecret",
  "source_id":   "string",          // fdcId / barcode / FS food_id
  "name":        "string",
  "brand":       "string | null",
  "food_type":   "generic" | "branded" | "restaurant" | "unknown",
  "barcode":     "string | null",   // populated when known

  "nutrition_per_100g": {
    "kcal":            "number | null",   // confidence-affecting
    "protein_g":       "number | null",   // confidence-affecting
    "carbs_g":         "number | null",   // confidence-affecting
    "fat_g":           "number | null",   // confidence-affecting
    "fiber_g":         "number | null",   // confidence-affecting
    "sugars_g":        "number | null",   // confidence-affecting
    "sodium_mg":       "number | null",   // confidence-affecting
    "saturated_fat_g": "number | null"    // optional, does not affect confidence
  },

  "serving": {
    "description": "string",          // "1 cup", "12 fl oz", "1 cookie"
    "grams":       "number | null",   // metric weight of one serving
    "nutrition":   { /* same shape as nutrition_per_100g */ }
  } | null,

  "confidence":  "high" | "medium" | "low",
  "match_score": "number"             // 0-1, internal: string sim × macro completeness
}
```

### Confidence scoring

- **high** — all 4 macros (`kcal`, `protein_g`, `carbs_g`, `fat_g`) populated AND ≥2 of {`fiber_g`, `sugars_g`, `sodium_mg`} populated.
- **medium** — ≥2 of the 4 macros populated.
- **low** — fewer than 2 macros populated.

### Normalization rules per provider

| Provider | Source shape | Mapping |
|---|---|---|
| USDA Survey (FNDDS), Foundation, SR Legacy | per-100g `foodNutrients[]` with `unitName` (case-insensitive) | copy nutrients to `nutrition_per_100g`; `serving = null` (data is reference, not per-package) |
| USDA Branded | `labelNutrients` per-serving + `servingSize`/`servingSizeUnit` | scale label values to per-100g; populate `serving` from label |
| Open Food Facts | `nutriments['energy-kcal_100g']` etc. already per-100g | direct copy; `serving` from `product_quantity` when single-serving, else null |
| FatSecret | per-serving with `metric_serving_amount` + `metric_serving_unit` | scale per-serving to per-100g; preserve original serving in `serving` block |

### Edge cases

- **Liquid in ml** (`metric_serving_unit: "ml"`): treat ml as g for normalization. ±5 % approximation for water-based liquids; simpler than a density table.
- **No metric serving info** (rare; e.g. FS "1 large apple" with no grams): set `serving.grams = null`, populate `serving.description` and `serving.nutrition`, skip per-100g scaling for that record.
- **All-null nutrition** (provider matched but has no nutriment data, e.g. OFF's "Cheerios" name-search hit): record gets `confidence: "low"` and the router falls through to the next provider.
- **No match / empty results**: HTTP 200 with `food: null` or `foods: []`. We never return 4xx for "nothing found" — the agent handles empty cleanly.

## §3 — Internal routing & fallback strategy

### Routing table

| Tool / hint | Provider order | Empirical / documentary justification |
|---|---|---|
| `lookupByBarcode` (any) | OFF → FS → USDA | OFF cleanly resolved 2/3 test UPCs; FS docs claim >90 % UPC hit rate; USDA UPC-as-query matched 0/3 |
| `searchByName`, hint = `generic` or unset | USDA → FS → OFF | USDA dominated 8/8 generic queries; FS reasonable backup; OFF text search ranking too noisy |
| `searchByName`, hint = `branded` | FS → OFF → USDA | FS's stated strength; OFF has broad branded coverage; USDA Branded subset is patchy |
| `searchByName`, hint = `restaurant` | FS → USDA → (stop, skip OFF) | FS specializes in restaurant items; USDA SR Legacy has chain data (Big Mac matched); OFF rarely useful |

### Sequential with confidence-based early exit

The router tries providers in order and stops as soon as it has a `confidence: high` result, instead of always running the full chain.

- **`high`** result from primary → return immediately.
- **`medium`** result from primary → keep it, also query the next provider; return whichever has the better `match_score`.
- **`low`** or no match → fall through to next provider.

For `searchByName` with `maxResults > 1`: if the primary returns ≥ `maxResults` high-confidence results, return those. If fewer, query the next provider and concatenate (de-duped by normalized name).

### Timeouts and budget

- Per-provider HTTP timeout: **1.5 s** (empirical p95 ≈ 900 ms).
- Overall router budget: **3.5 s** end-to-end.
- After the overall budget, return the best result so far with `degraded: true`. A timeout on one provider does not fail the request — the router falls through.

### Rejected alternatives

- **Parallel fan-out on every call**: 3× the API quota use, not justified given the primary provider for the majority case (unhinted and `hint=generic` queries, dominated by USDA in the empirical sweep) reaches `high` confidence on the first try. Worth revisiting if v1 metrics show frequent fallback.
- **Letting the agent retry by switching tools**: the router compares results by `match_score` and macro completeness; this is more reliable than asking the model to reason about it.

## §4 — Caching

A new DynamoDB table `nutrits-${env}-nutrition-cache`:

| Attribute | Purpose |
|---|---|
| `cache_key` (PK, string) | `barcode:<barcode>` or `search:<query_lower>:<hint>` |
| `result` (string) | JSON of the tool response envelope (`{ food, ... }` or `{ foods, ... }`) |
| `ttl` (number) | DynamoDB native TTL — eviction handled server-side |

- **Barcode TTL**: 30 days (nutrition labels rarely change).
- **Name-search TTL**: 7 days (databases grow; ranking shifts).
- **Cache-write rule**: only write when `degraded: false` AND the dominant result is `confidence: high`. Don't poison the cache with low-quality answers.
- **Cache-miss path**: run the router live, write back on a qualifying success.

The existing `jobs` DynamoDB table stays separate — different lifecycle and access pattern.

## §5 — Credentials and infra constraints

| Provider | Credential | Storage |
|---|---|---|
| USDA | `USDA_API_KEY` | env var (already plumbed) |
| Open Food Facts | none | n/a (polite `User-Agent` only) |
| FatSecret | `client_id` + `client_secret` | AWS Secrets Manager — new secret `nutrits/${env}/fatsecret` |

The FatSecret OAuth token (24 h lifetime) is cached in-memory inside the Lambda. Cold starts re-fetch. Lambda containers stay warm 5–30 min, so this is sufficient with no shared cache.

### Terraform additions (`tf/modules/nutrits/main.tf` in `../infra`)

- New `aws_secretsmanager_secret` for FS credentials.
- New `aws_dynamodb_table` for the cache (PK `cache_key`, TTL attribute `ttl`).
- New `aws_lambda_function` `nutrition_mcp` with env vars: `USDA_API_KEY`, `FS_SECRET_ARN`, `NUTRITION_CACHE_TABLE`, plus a passthrough for `FS_MOCK_URL` in dev.
- IAM policy on the new Lambda's role: `secretsmanager:GetSecretValue` on the FS secret ARN; `dynamodb:GetItem`/`PutItem` on the cache table.
- FS credentials surfaced via `TF_VAR_fatsecret_client_id` / `TF_VAR_fatsecret_client_secret`, fetched from `pass` at apply time per existing convention.

### NAT egress constraint (architectural sharp edge)

**FatSecret allowlists by IP.** Calls from a non-allowlisted IP return `code 21: "Invalid IP address detected"`. The Lambda must egress through a stable IP that is on the FatSecret allowlist, or every FS call fails.

The existing `tf/shared` provisions a NAT Gateway with an Elastic IP for the VPC's private subnets, and Lambdas already attach to those subnets. No new infra is required, but the NAT EIP must be allowlisted in the FatSecret developer console out-of-band — an operator step, not a deployment-time action. This is called out in the pre-cutover checklist (§7).

Staging and prod share the same NAT EIP from `tf/shared`, so a single allowlist entry covers both environments.

### Local development

The dockerized stack at `../infra/nutrits/dev` egresses from the developer's host IP, which will not be on the FS allowlist. The FS client supports a `FS_MOCK_URL` env var (paralleling the existing `BEDROCK_MOCK_URL` pattern): when set, FS calls go to the local mock server instead of `platform.fatsecret.com`. Local dev sets `FS_MOCK_URL` to a mock endpoint that returns canned responses for the existing mock-AI test queries.

### Operational signals

- Per-provider request logs via `slog`, with correlation ID threaded from the caller (a small upgrade — the existing USDA MCP does not propagate correlation IDs).
- Per-provider success / failure / latency emitted as JSON log lines flowing through the existing Loki pipeline. No CloudWatch custom metrics for v1.

## §6 — Error handling and testing

### Error handling

**Per-provider failures are silent fall-throughs.** HTTP non-2xx, timeout, JSON parse error, or OAuth failure → logged with provider name + correlation ID, router moves to next provider. The agent never sees a provider-specific error.

**The three states the agent sees:**

- Success — `food` or `foods[]` populated, `degraded: false`.
- Empty — `food: null` / `foods: []`, `degraded: false`. Not an error; the agent should respond accordingly.
- Degraded — `degraded: true`. The router exhausted its 3.5 s budget or all providers errored. The result (if any) is best-effort.

**Specific cases worth singling out:**

- **FatSecret "Invalid IP address detected"** is logged at `ERROR` level with a distinct message because it almost always indicates an operator action is required (NAT EIP changed; allowlist out of sync). Surfaced loudly in Loki, not buried as a generic provider failure.
- **FatSecret OAuth 401**: cached token is invalidated, one re-fetch + one retry. Persistent 401 → log + fall through.

**Unexpected errors** (panics, AWS SDK errors) → HTTP 500 with correlation ID. The only path that returns non-200 to the Bedrock agent.

### Testing

- **Unit tests** (no tags): per-provider clients tested against `httptest.Server` with response fixtures captured in `testdata/` during the empirical comparison; router tested with mocked providers exercising every routing decision and confidence outcome.
- **Integration tests** (`-tags integrationTest`): hit live USDA / OFF / FatSecret. `t.Skip` if `USDA_API_KEY` / `FS_CLIENT_ID` / `FS_CLIENT_SECRET` env vars are absent. Not run in CI by default — operator runs locally before promoting a release.
- **Local end-to-end**: extend `../infra/nutrits/dev/mock-ai-server.go` (or sibling) to respond to the new tool schemas. `FS_MOCK_URL` points the FS client at the existing mock so local dev does not depend on a live FS allowlist.
- **Bedrock smoke test (staging post-deploy)**: a fixed list of probe queries — one generic, one branded-by-name, one barcode — run against the live staging agent. Pass criteria: response references nutrition values, values within ±10 % of empirical observations. Shell script committed to the repo, run manually post-deploy.

## §7 — Migration and rollout

Side-by-side cutover, not in-place rename, so each step is reversible.

1. **Build.** `nutrition-mcp` Lambda binary and new OpenAPI schema land on `main`. TF additions create a *new* function resource (`${PROJECT}-${env}-nutrition-mcp`). Existing `usda-mcp` is untouched.
2. **Deploy to staging.** Terraform apply creates the new Lambda, the cache table, and the FS secret. The staging Bedrock agent still points at the old action group.
3. **Cut over staging.** Change the `MCP_LAMBDA_ARN` env var on `bedrock_processor` from the USDA Lambda ARN to the `nutrition-mcp` Lambda ARN. The main Lambda selects which OpenAPI schema to register with the inline agent at invoke-time based on this ARN (a small switch in `internal/ai/`), so flipping the env var also flips the schema. Run the smoke-test script. On regression, revert that one variable to roll back.
4. **Soak in staging** for ~1 week. Monitor Loki for `ERROR`-level provider failures and any spike in `degraded: true`.
5. **Cut over prod.** Same TF change applied to prod. Same one-variable rollback.
6. **Decommission.** After ~1 week of prod stability, a final PR removes `cmd/usda-mcp` and its TF resources.

### CI changes

`.build.yml` gains a step to build the `nutrition-mcp` binary alongside the existing two. The artifact upload step gains one more S3 object.

### Pre-cutover operator checklist

- [ ] NAT EIP allowlisted in FatSecret developer console for both staging and prod (24 h propagation per FS docs)
- [ ] FatSecret client credentials stored in `pass` and surfaced as `TF_VAR_fatsecret_client_id` / `TF_VAR_fatsecret_client_secret`
- [ ] Staging smoke test passes a barcode probe before promoting to prod
