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
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o "$build_dir/nutrition-mcp-bootstrap" main.go
cd "$build_dir" && zip -qj nutrition-mcp-function.zip nutrition-mcp-bootstrap && rm nutrition-mcp-bootstrap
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
