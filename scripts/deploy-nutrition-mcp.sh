#!/usr/bin/env bash
set -euo pipefail

PROJECT="nutrits"
ARTIFACT_BUCKET="nutrits-artifacts"
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"

env="${1:-}"
if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
  echo "Usage: $0 <staging|prod>"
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
