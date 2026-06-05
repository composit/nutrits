#!/usr/bin/env bash
# Smoke-test the nutrition-mcp Lambda by invoking it with three
# Bedrock-action-group-shaped payloads and checking the response shape.
#
# Tests the Lambda in isolation. Does NOT exercise:
#   - bedrock_processor's MCP_LAMBDA_ARN routing (Phase F)
#   - the inline agent end-to-end
# For those, hit the API directly from a browser or curl with a real JWT.

set -euo pipefail

PROJECT="nutrits"
env="${1:-staging}"
if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
  echo "Usage: $0 <staging|prod>"
  exit 1
fi

fn="${PROJECT}-${env}-nutrition-mcp"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

failed=0

# --------------------------------------------------------------------------
# Helper: invoke the Lambda with a Bedrock-shaped payload, return the
# response body (the JSON the agent would see).
invoke() {
  local payload_file="$1"
  local out="$2"
  local meta
  meta=$(aws lambda invoke \
    --function-name "$fn" \
    --cli-binary-format raw-in-base64-out \
    --payload "file://$payload_file" \
    "$out" \
    --output json --query '{StatusCode:StatusCode,FunctionError:FunctionError}' 2>&1) || {
    echo "  ✗ aws lambda invoke failed:" >&2
    echo "    $meta" >&2
    if [[ "$meta" == *"sso"* || "$meta" == *"Token"* ]]; then
      echo "    -> run 'aws sso login' and try again" >&2
    fi
    exit 1
  }
  local fn_err
  fn_err=$(echo "$meta" | jq -r '.FunctionError // ""')
  if [ -n "$fn_err" ]; then
    echo "  ✗ Lambda function error ($fn_err). Raw response:" >&2
    cat "$out" >&2
    echo >&2
    exit 1
  fi
  if [ ! -s "$out" ]; then
    echo "  ✗ Lambda returned no body (invoke exit code 0 but $out is empty)" >&2
    exit 1
  fi
  # Bedrock wraps the actual body under .response.responseBody["application/json"].body
  # which is itself a JSON string. Unwrap it. If the unwrap returns null, dump
  # the raw response so the operator can see what shape actually came back.
  local body
  body=$(jq -r '.response.responseBody["application/json"].body' "$out")
  if [ "$body" = "null" ]; then
    echo "  ✗ Could not find .response.responseBody[\"application/json\"].body in Lambda output." >&2
    echo "    Raw response:" >&2
    sed 's/^/      /' "$out" >&2
    exit 1
  fi
  echo "$body"
}

# --------------------------------------------------------------------------
# Helper: assert that a substring appears in $1 (case-insensitive), else fail
# this probe. Does not exit; accumulates failures.
assert_contains() {
  local body="$1"
  local needle="$2"
  local label="$3"
  if echo "$body" | grep -qi "$needle"; then
    echo "  ✓ $label"
  else
    echo "  ✗ $label — expected to find: $needle"
    echo "    body: $body" | head -c 600
    echo ""
    failed=1
  fi
}

# Helper: assert kcal is within tolerance of an expected value.
assert_kcal_near() {
  local body="$1"
  local expected="$2"
  local tolerance="$3"
  local label="$4"
  # foods[].nutrition_per_100g.kcal OR food.nutrition_per_100g.kcal
  local kcal
  kcal=$(echo "$body" | jq -r '[(.food // (.foods[]?)) | .nutrition_per_100g.kcal] | .[0] // empty')
  if [ -z "$kcal" ] || [ "$kcal" = "null" ]; then
    echo "  ✗ $label — no kcal field found"
    failed=1
    return
  fi
  if awk -v a="$kcal" -v e="$expected" -v t="$tolerance" 'BEGIN { d=a-e; if (d<0) d=-d; exit !(d <= t) }'; then
    echo "  ✓ $label (kcal=$kcal, expected≈$expected ±$tolerance)"
  else
    echo "  ✗ $label (kcal=$kcal, expected≈$expected ±$tolerance)"
    failed=1
  fi
}

# --------------------------------------------------------------------------
# Probe 1: searchByName for a generic food.
# Expected: USDA hit, "rice" in name, kcal in the 100–150 range per 100g.
echo "Probe 1: searchByName 'brown rice' (generic)"
cat > "$tmp/p1.json" <<'JSON'
{
  "messageVersion": "1.0",
  "actionGroup": "NutritionMCP",
  "apiPath": "/search",
  "httpMethod": "POST",
  "parameters": [],
  "requestBody": {
    "content": {
      "application/json": {
        "properties": [
          { "name": "query", "value": "1 cup cooked brown rice" },
          { "name": "hint", "value": "generic" },
          { "name": "maxResults", "value": 1 }
        ]
      }
    }
  }
}
JSON
body=$(invoke "$tmp/p1.json" "$tmp/p1.out")
assert_contains "$body" '"source":"usda"' "primary provider is USDA"
assert_contains "$body" "rice" "name contains 'rice'"
assert_kcal_near "$body" 125 35 "kcal in plausible range"

# --------------------------------------------------------------------------
# Probe 2: searchByName for a branded food.
# Expected: a hit named Cheerios from any provider, kcal in the 350–400 range.
echo ""
echo "Probe 2: searchByName 'Cheerios' (branded)"
cat > "$tmp/p2.json" <<'JSON'
{
  "messageVersion": "1.0",
  "actionGroup": "NutritionMCP",
  "apiPath": "/search",
  "httpMethod": "POST",
  "parameters": [],
  "requestBody": {
    "content": {
      "application/json": {
        "properties": [
          { "name": "query", "value": "Cheerios" },
          { "name": "hint", "value": "branded" },
          { "name": "maxResults", "value": 1 }
        ]
      }
    }
  }
}
JSON
body=$(invoke "$tmp/p2.json" "$tmp/p2.out")
assert_contains "$body" "cheerios" "name contains 'Cheerios'"
assert_kcal_near "$body" 375 50 "kcal in plausible range"

# --------------------------------------------------------------------------
# Probe 3: lookupByBarcode for Nutella.
# Expected: OFF hit, name contains Nutella, kcal ~539 per 100g.
echo ""
echo "Probe 3: lookupByBarcode 3017620422003 (Nutella)"
cat > "$tmp/p3.json" <<'JSON'
{
  "messageVersion": "1.0",
  "actionGroup": "NutritionMCP",
  "apiPath": "/barcode",
  "httpMethod": "POST",
  "parameters": [],
  "requestBody": {
    "content": {
      "application/json": {
        "properties": [
          { "name": "barcode", "value": "3017620422003" }
        ]
      }
    }
  }
}
JSON
body=$(invoke "$tmp/p3.json" "$tmp/p3.out")
assert_contains "$body" '"source":"off"' "primary provider is OFF"
assert_contains "$body" "nutella" "name contains 'Nutella'"
assert_kcal_near "$body" 539 30 "kcal in plausible range"

# --------------------------------------------------------------------------
echo ""
if [ $failed -eq 0 ]; then
  echo "All probes passed."
  exit 0
else
  echo "One or more probes failed."
  exit 1
fi
