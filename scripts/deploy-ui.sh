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
export VITE_API_URL="$(aws ssm get-parameter \
  --name "/${PROJECT}/${env}/api-gateway-url" \
  --query 'Parameter.Value' --output text)"
echo "  VITE_API_URL=$VITE_API_URL"

echo "Building UI..."
cd "$REPO_ROOT/ui"
npm ci
npm run build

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
