# Administration recipes for nutrits (deploy + smoke test).
# Inlined from the former scripts/ directory. Each recipe takes the target
# environment as an argument: `just deploy-server staging`.
#
# These read the same env vars the CI pipeline sets (PROJECT, ARTIFACT_BUCKET,
# AWS_DEFAULT_REGION), falling back to sensible defaults when run by hand.

_default:
    @just --list

# Reuses the nutrits-ci-deploy IAM grants (S3 PutObject on nutrits-artifacts,
# ssm:SendCommand to the bastion, ssm:GetCommandInvocation, ssm:GetParameter
# on /shared/*). The bastion reads the DB-admin secret and reaches Aurora.

# Build+bundle the migrate tool, upload to S3, run it against the env's Aurora schema via SSM.
deploy-migrate env:
    #!/usr/bin/env bash
    set -euo pipefail

    PROJECT="${PROJECT:-nutrits}"
    ARTIFACT_BUCKET="${ARTIFACT_BUCKET:-nutrits-artifacts}"
    AWS_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
    REPO_ROOT="{{ justfile_directory() }}"

    # validate_env <token>: 0 if staging|prod, else 1 with a message on stderr.
    validate_env() {
      case "${1:-}" in
        staging|prod) return 0 ;;
        *) echo "Usage: just deploy-migrate <staging|prod>" >&2; return 1 ;;
      esac
    }

    # schema_for_env <token>: prints the DB schema name, or rc 1 for unknown env.
    schema_for_env() {
      case "${1:-}" in
        prod)    echo "production" ;;
        staging) echo "staging" ;;
        *) echo "schema_for_env: unknown env '${1:-}'" >&2; return 1 ;;
      esac
    }

    env="{{ env }}"
    validate_env "$env" || exit 1
    schema="$(schema_for_env "$env")"

    version="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
    build_dir="$REPO_ROOT/build/migrate"
    rm -rf "$build_dir"
    mkdir -p "$build_dir"

    echo "Building migrate tool (linux/amd64)..."
    ( cd "$REPO_ROOT/server" &&
      GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$build_dir/migrate" ./cmd/migrate )

    echo "Bundling migrations..."
    cp -r "$REPO_ROOT/server/migrations" "$build_dir/migrations"
    ( cd "$build_dir" && tar czf migrate.tgz migrate migrations )

    s3_key="migrate/$version/migrate.tgz"
    echo "Uploading s3://$ARTIFACT_BUCKET/$s3_key ..."
    aws s3 cp "$build_dir/migrate.tgz" "s3://$ARTIFACT_BUCKET/$s3_key" \
      --region "$AWS_REGION" --quiet

    echo "Resolving bastion instance id and DB secret id..."
    instance_id="$(aws ssm get-parameter --region "$AWS_REGION" \
      --name /shared/bastion-instance-id --query 'Parameter.Value' --output text)"
    secret_id="$(aws ssm get-parameter --region "$AWS_REGION" \
      --name /shared/db-secret-id --query 'Parameter.Value' --output text)"

    # Remote script executed on the bastion. Placeholders are substituted below.
    remote="$(cat <<'REMOTE'
    set -euo pipefail
    WORK="$(mktemp -d)"
    trap 'rm -rf "$WORK"' EXIT
    cd "$WORK"
    aws s3 cp "s3://__BUCKET__/__S3_KEY__" migrate.tgz --region __REGION__
    tar xzf migrate.tgz
    CONFIG="$(aws secretsmanager get-secret-value --secret-id __SECRET_ID__ \
      --query SecretString --output text --region __REGION__)"
    DB_HOST="$(echo "$CONFIG" | jq -r '.host')"
    DB_PORT="$(echo "$CONFIG" | jq -r '.port')"
    DB_USER="$(echo "$CONFIG" | jq -r '.username')"
    DB_PASSWORD="$(echo "$CONFIG" | jq -r '.password')"
    export DB_HOST DB_PORT DB_USER DB_PASSWORD
    export DB_NAME="nutritsdb"
    export DB_SCHEMA="__SCHEMA__"
    export DB_SSLMODE="require"
    chmod +x ./migrate
    echo "Applying migrations to schema __SCHEMA__ ..."
    ./migrate -dir migrations
    REMOTE
    )"
    remote="${remote//__BUCKET__/$ARTIFACT_BUCKET}"
    remote="${remote//__S3_KEY__/$s3_key}"
    remote="${remote//__REGION__/$AWS_REGION}"
    remote="${remote//__SECRET_ID__/$secret_id}"
    remote="${remote//__SCHEMA__/$schema}"

    params="$(jq -n --arg s "$remote" '{commands: [$s]}')"

    echo "Dispatching migration to bastion ($instance_id), schema=$schema ..."
    cmd_id="$(aws ssm send-command --region "$AWS_REGION" \
      --instance-ids "$instance_id" \
      --document-name "AWS-RunShellScript" \
      --timeout-seconds 300 \
      --comment "nutrits migrate ($env/$schema $version)" \
      --parameters "$params" \
      --query 'Command.CommandId' --output text)"
    echo "SSM command: $cmd_id"

    status=""
    for i in $(seq 1 75); do
      status="$(aws ssm get-command-invocation --region "$AWS_REGION" \
        --command-id "$cmd_id" --instance-id "$instance_id" \
        --query 'Status' --output text 2>/dev/null || true)"
      case "$status" in
        Success)
          echo "Migration succeeded. Output:"
          aws ssm get-command-invocation --region "$AWS_REGION" \
            --command-id "$cmd_id" --instance-id "$instance_id" \
            --query 'StandardOutputContent' --output text || true
          exit 0
          ;;
        Failed|TimedOut|Cancelled)
          echo "Migration FAILED ($status). Output:" >&2
          aws ssm get-command-invocation --region "$AWS_REGION" \
            --command-id "$cmd_id" --instance-id "$instance_id" \
            --query 'StandardOutputContent' --output text >&2 || true
          aws ssm get-command-invocation --region "$AWS_REGION" \
            --command-id "$cmd_id" --instance-id "$instance_id" \
            --query 'StandardErrorContent' --output text >&2 || true
          exit 1
          ;;
        InProgress|Pending|"") ;;
        *) echo "Unexpected status: $status" >&2 ;;
      esac
      sleep 4
    done
    echo "Error: timed out waiting for migration (last status: $status)" >&2
    exit 1

# Build the bedrock-processor (server) lambda, publish to S3, update the function.
deploy-server env:
    #!/usr/bin/env bash
    set -euo pipefail

    PROJECT="nutrits"
    ARTIFACT_BUCKET="nutrits-artifacts"
    REPO_ROOT="{{ justfile_directory() }}"

    env="{{ env }}"
    if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
      echo "Usage: just deploy-server <staging|prod>"
      exit 1
    fi

    version="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
    build_dir="$REPO_ROOT/build"
    mkdir -p "$build_dir"

    echo "Building server lambda..."
    cd "$REPO_ROOT/server"
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$build_dir/bootstrap" .
    cd "$build_dir" && zip -qj function.zip bootstrap && rm bootstrap
    echo "OK: build/function.zip"

    echo "Deploying to $env..."
    aws s3 cp "$build_dir/function.zip" "s3://$ARTIFACT_BUCKET/server/$version/function.zip" --quiet

    fn="${PROJECT}-${env}-bedrock-processor"
    echo "  Updating $fn..."
    aws lambda update-function-code \
      --function-name "$fn" \
      --s3-bucket "$ARTIFACT_BUCKET" \
      --s3-key "server/$version/function.zip" \
      --output text --query 'FunctionArn'

    echo ""
    echo "Deploy complete: server → $env ($version)"

# Build the multi-provider nutrition MCP lambda, publish to S3, update the function.
deploy-nutrition-mcp env:
    #!/usr/bin/env bash
    set -euo pipefail

    PROJECT="nutrits"
    ARTIFACT_BUCKET="nutrits-artifacts"
    REPO_ROOT="{{ justfile_directory() }}"

    env="{{ env }}"
    if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
      echo "Usage: just deploy-nutrition-mcp <staging|prod>"
      exit 1
    fi

    version="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
    build_dir="$REPO_ROOT/build"
    mkdir -p "$build_dir"

    echo "Building Nutrition MCP lambda..."
    cd "$REPO_ROOT/server/cmd/nutrition-mcp"
    # The provided.al2023 runtime execs a file named exactly "bootstrap" at the
    # zip root (the Lambda `handler` setting is ignored for custom runtimes).
    # Build to a per-lambda subdir so the "bootstrap" name can't collide with
    # other lambda builds sharing $build_dir.
    mcp_build="$build_dir/nutrition-mcp"
    mkdir -p "$mcp_build"
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o "$mcp_build/bootstrap" main.go
    (cd "$mcp_build" && zip -qj "$build_dir/nutrition-mcp-function.zip" bootstrap) && rm -rf "$mcp_build"
    echo "OK: build/nutrition-mcp-function.zip"

    echo "Publishing to S3..."
    aws s3 cp "$build_dir/nutrition-mcp-function.zip" "s3://$ARTIFACT_BUCKET/nutrition-mcp/$version/nutrition-mcp-function.zip" --quiet

    fn="${PROJECT}-${env}-nutrition-mcp"
    if ! aws lambda get-function --function-name "$fn" >/dev/null 2>&1; then
      echo "  Skipping $fn (function does not exist yet — infra not deployed)"
      exit 0
    fi
    echo "  Updating $fn..."
    aws lambda update-function-code \
      --function-name "$fn" \
      --s3-bucket "$ARTIFACT_BUCKET" \
      --s3-key "nutrition-mcp/$version/nutrition-mcp-function.zip" \
      --output text --query 'FunctionArn'

    echo ""
    echo "Deploy complete: nutrition-mcp → $env ($version)"

# Build the USDA MCP lambda, publish to S3, update the function.
deploy-usda-mcp env:
    #!/usr/bin/env bash
    set -euo pipefail

    PROJECT="nutrits"
    ARTIFACT_BUCKET="nutrits-artifacts"
    REPO_ROOT="{{ justfile_directory() }}"

    env="{{ env }}"
    if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
      echo "Usage: just deploy-usda-mcp <staging|prod>"
      exit 1
    fi

    version="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
    build_dir="$REPO_ROOT/build"
    mkdir -p "$build_dir"

    echo "Building USDA MCP lambda..."
    cd "$REPO_ROOT/server/cmd/usda-mcp"
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o "$build_dir/mcp-bootstrap" main.go
    cd "$build_dir" && zip -qj usda-mcp-function.zip mcp-bootstrap && rm mcp-bootstrap
    echo "OK: build/usda-mcp-function.zip"

    echo "Deploying to $env..."
    aws s3 cp "$build_dir/usda-mcp-function.zip" "s3://$ARTIFACT_BUCKET/usda-mcp/$version/usda-mcp-function.zip" --quiet

    fn="${PROJECT}-${env}-usda-nutrition-mcp"
    echo "  Updating $fn..."
    aws lambda update-function-code \
      --function-name "$fn" \
      --s3-bucket "$ARTIFACT_BUCKET" \
      --s3-key "usda-mcp/$version/usda-mcp-function.zip" \
      --output text --query 'FunctionArn'

    echo ""
    echo "Deploy complete: usda-mcp → $env ($version)"

# Fetch the API URL from SSM, build the Vue SPA, sync to S3, invalidate CloudFront.
deploy-ui env:
    #!/usr/bin/env bash
    set -euo pipefail

    PROJECT="nutrits"
    REPO_ROOT="{{ justfile_directory() }}"

    env="{{ env }}"
    if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
      echo "Usage: just deploy-ui <staging|prod>"
      exit 1
    fi

    build_dir="$REPO_ROOT/build"
    mkdir -p "$build_dir"

    # Resolve the CloudFront distribution BEFORE touching the bucket. `s3 sync
    # --delete` removes the old hashed assets, so if we can't invalidate
    # afterwards, cached index.html keeps pointing at deleted files (unstyled /
    # blank SPA until the 1h TTL expires). Needs cloudfront:ListDistributions.
    bucket="${PROJECT}-frontend-${env}"
    dist_id="$(aws cloudfront list-distributions \
      --query "DistributionList.Items[?Origins.Items[?Id=='S3-${bucket}']].Id | [0]" \
      --output text)"
    if [ -z "$dist_id" ] || [ "$dist_id" = "None" ]; then
      echo "ERROR: no CloudFront distribution found with origin S3-${bucket}." >&2
      echo "       Refusing to sync without being able to invalidate the cache." >&2
      exit 1
    fi
    echo "  CloudFront distribution: $dist_id"

    echo "Fetching API URL from SSM..."
    # NB: assign on its own line. `export VAR="$(cmd)"` would mask a failing/empty
    # command substitution from `set -e` (export itself exits 0), letting an empty
    # VITE_API_URL silently fall back to the placeholder baked into the bundle.
    ssm_param="/${PROJECT}/${env}/api-gateway-url"
    api_url="$(aws ssm get-parameter \
      --name "$ssm_param" \
      --query 'Parameter.Value' --output text)"

    if [ -z "$api_url" ] || [ "$api_url" = "None" ]; then
      echo "ERROR: SSM parameter $ssm_param is empty or missing." >&2
      echo "       Refusing to build the UI without a real API URL (would ship a dead placeholder)." >&2
      exit 1
    fi
    case "$api_url" in
      https://*) ;;
      *)
        echo "ERROR: VITE_API_URL '$api_url' does not look like an https URL." >&2
        exit 1
        ;;
    esac
    export VITE_API_URL="$api_url"
    echo "  VITE_API_URL=$VITE_API_URL"

    echo "Building UI..."
    cd "$REPO_ROOT/ui"
    npm ci
    npm run build

    # Guard: never deploy a bundle that still contains the dead placeholder URL.
    # This catches any future regression where the env var fails to reach the build.
    if grep -rq "your-api-gateway-url.amazonaws.com" dist; then
      echo "ERROR: built bundle still contains the placeholder API URL." >&2
      echo "       VITE_API_URL did not reach the Vite build — aborting deploy." >&2
      exit 1
    fi

    echo "Deploying UI to s3://$bucket..."
    aws s3 sync dist "s3://$bucket" --delete --quiet

    aws cloudfront create-invalidation \
      --distribution-id "$dist_id" \
      --paths "/*" \
      --output text --query 'Invalidation.Id'
    echo "OK: CloudFront invalidation created for $dist_id"

    echo ""
    echo "Deploy complete: ui → $env"

# Tests the Lambda in isolation. Does NOT exercise:
#   - bedrock_processor's MCP_LAMBDA_ARN routing (Phase F)
#   - the inline agent end-to-end
# For those, hit the API directly from a browser or curl with a real JWT.

# Smoke-test the nutrition-mcp Lambda with three Bedrock-shaped payloads.
smoke-test-nutrition-mcp env="staging":
    #!/usr/bin/env bash
    set -euo pipefail

    PROJECT="nutrits"
    env="{{ env }}"
    if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
      echo "Usage: just smoke-test-nutrition-mcp <staging|prod>"
      exit 1
    fi

    fn="${PROJECT}-${env}-nutrition-mcp"
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT

    failed=0

    # ----------------------------------------------------------------------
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

    # ----------------------------------------------------------------------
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

    # ----------------------------------------------------------------------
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

    # ----------------------------------------------------------------------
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

    # ----------------------------------------------------------------------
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

    # ----------------------------------------------------------------------
    echo ""
    if [ $failed -eq 0 ]; then
      echo "All probes passed."
      exit 0
    else
      echo "One or more probes failed."
      exit 1
    fi
