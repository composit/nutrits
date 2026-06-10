#!/usr/bin/env bash
set -euo pipefail

PROJECT="nutrits"
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"

env="${1:-}"
if [ "$env" != "staging" ] && [ "$env" != "prod" ]; then
  echo "Usage: $0 <staging|prod>"
  exit 1
fi

build_dir="$REPO_ROOT/build"
mkdir -p "$build_dir"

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

bucket="${PROJECT}-frontend-${env}"
echo "Deploying UI to s3://$bucket..."
aws s3 sync dist "s3://$bucket" --delete --quiet

dist_id="$(aws cloudfront list-distributions \
  --query "DistributionList.Items[?Origins.Items[?Id=='S3-${bucket}']].Id | [0]" \
  --output text)"
if [ -n "$dist_id" ] && [ "$dist_id" != "None" ]; then
  aws cloudfront create-invalidation \
    --distribution-id "$dist_id" \
    --paths "/*" \
    --output text --query 'Invalidation.Id'
  echo "OK: CloudFront invalidation created for $dist_id"
else
  echo "Warning: could not find CloudFront distribution for $bucket"
fi

echo ""
echo "Deploy complete: ui → $env"
