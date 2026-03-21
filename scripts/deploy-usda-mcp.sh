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
