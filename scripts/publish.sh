#!/usr/bin/env bash

# Publish build artifacts to S3 artifact repository
# Usage: ./scripts/publish.sh [--version VERSION] [--bucket BUCKET] [server|mcp|ui|all]
#
# Defaults:
#   VERSION = current git SHA (short)
#   BUCKET  = nutrits-artifacts
#
# Artifacts are uploaded to:
#   s3://BUCKET/server/VERSION/function.zip
#   s3://BUCKET/usda-mcp/VERSION/usda-mcp-function.zip
#   s3://BUCKET/ui/VERSION/ui-dist.tar.gz
#
# After upload, prints a manifest suitable for the deploy repo.

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD_DIR="$REPO_ROOT/build"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

BUCKET="nutrits-artifacts"
VERSION=""

# Parse flags
COMPONENTS=()
while [ $# -gt 0 ]; do
    case "$1" in
        --version)  VERSION="$2"; shift 2 ;;
        --bucket)   BUCKET="$2"; shift 2 ;;
        server|mcp|ui|all) COMPONENTS+=("$1"); shift ;;
        *)
            echo "Usage: $0 [--version VERSION] [--bucket BUCKET] [server|mcp|ui|all]"
            exit 1
            ;;
    esac
done

if [ ${#COMPONENTS[@]} -eq 0 ]; then
    COMPONENTS=(all)
fi

# Default version to git SHA
if [ -z "$VERSION" ]; then
    VERSION="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
fi

PUBLISH_SERVER=false
PUBLISH_MCP=false
PUBLISH_UI=false

for c in "${COMPONENTS[@]}"; do
    case "$c" in
        server) PUBLISH_SERVER=true ;;
        mcp)    PUBLISH_MCP=true ;;
        ui)     PUBLISH_UI=true ;;
        all)    PUBLISH_SERVER=true; PUBLISH_MCP=true; PUBLISH_UI=true ;;
    esac
done

echo -e "${BLUE}Publishing artifacts${NC}"
echo -e "  Bucket:  ${GREEN}$BUCKET${NC}"
echo -e "  Version: ${GREEN}$VERSION${NC}"
echo ""

upload() {
    local file="$1"
    local key="$2"

    if [ ! -f "$file" ]; then
        echo -e "${RED}Error: $file not found. Run scripts/build.sh first.${NC}"
        exit 1
    fi

    echo -e "${YELLOW}Uploading $key...${NC}"
    aws s3 cp "$file" "s3://$BUCKET/$key" --quiet
    echo -e "${GREEN}  -> s3://$BUCKET/$key${NC}"
}

hash_file() {
    openssl dgst -sha256 -binary "$1" | openssl enc -base64
}

# Upload artifacts
MANIFEST=""

if $PUBLISH_SERVER; then
    upload "$BUILD_DIR/function.zip" "server/$VERSION/function.zip"
    HASH=$(hash_file "$BUILD_DIR/function.zip")
    MANIFEST+="server_version  = \"$VERSION\"\n"
    MANIFEST+="server_hash     = \"$HASH\"\n"
fi

if $PUBLISH_MCP; then
    upload "$BUILD_DIR/usda-mcp-function.zip" "usda-mcp/$VERSION/usda-mcp-function.zip"
    HASH=$(hash_file "$BUILD_DIR/usda-mcp-function.zip")
    MANIFEST+="usda_mcp_version = \"$VERSION\"\n"
    MANIFEST+="usda_mcp_hash    = \"$HASH\"\n"
fi

if $PUBLISH_UI; then
    upload "$BUILD_DIR/ui-dist.tar.gz" "ui/$VERSION/ui-dist.tar.gz"
    MANIFEST+="ui_version       = \"$VERSION\"\n"
fi

# Also tag "latest"
if $PUBLISH_SERVER; then
    aws s3 cp "s3://$BUCKET/server/$VERSION/function.zip" "s3://$BUCKET/server/latest/function.zip" --quiet
fi
if $PUBLISH_MCP; then
    aws s3 cp "s3://$BUCKET/usda-mcp/$VERSION/usda-mcp-function.zip" "s3://$BUCKET/usda-mcp/latest/usda-mcp-function.zip" --quiet
fi
if $PUBLISH_UI; then
    aws s3 cp "s3://$BUCKET/ui/$VERSION/ui-dist.tar.gz" "s3://$BUCKET/ui/latest/ui-dist.tar.gz" --quiet
fi

echo ""
echo -e "${GREEN}Published successfully.${NC}"
echo ""
echo -e "${BLUE}Deploy repo values (for terraform.tfvars or -var flags):${NC}"
echo "---"
echo -e "$MANIFEST"
echo "artifact_bucket  = \"$BUCKET\""
echo "---"
