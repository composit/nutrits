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
