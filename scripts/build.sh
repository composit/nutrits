#!/usr/bin/env bash

# Build all Lambda artifacts and UI for NutriTS
# Outputs go to build/ directory

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD_DIR="$REPO_ROOT/build"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# Parse arguments
BUILD_SERVER=false
BUILD_MCP=false
BUILD_UI=false
BUILD_ALL=false

if [ $# -eq 0 ]; then
    BUILD_ALL=true
fi

for arg in "$@"; do
    case "$arg" in
        server) BUILD_SERVER=true ;;
        mcp)    BUILD_MCP=true ;;
        ui)     BUILD_UI=true ;;
        all)    BUILD_ALL=true ;;
        *)
            echo "Usage: $0 [server|mcp|ui|all]"
            echo "  No arguments builds all."
            exit 1
            ;;
    esac
done

if $BUILD_ALL; then
    BUILD_SERVER=true
    BUILD_MCP=true
    BUILD_UI=true
fi

mkdir -p "$BUILD_DIR"

# --- Main Lambda ---
if $BUILD_SERVER; then
    echo -e "${YELLOW}Building main Lambda function...${NC}"
    (
        cd "$REPO_ROOT/server"
        GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$BUILD_DIR/bootstrap" .
    )
    (
        cd "$BUILD_DIR"
        zip -qj function.zip bootstrap
        rm bootstrap
    )
    echo -e "${GREEN}  -> build/function.zip${NC}"
fi

# --- USDA MCP Lambda ---
if $BUILD_MCP; then
    echo -e "${YELLOW}Building USDA MCP Lambda...${NC}"
    (
        cd "$REPO_ROOT/server/cmd/usda-mcp"
        GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o "$BUILD_DIR/bootstrap" main.go
    )
    (
        cd "$BUILD_DIR"
        zip -qj usda-mcp-function.zip bootstrap
        rm bootstrap
    )
    echo -e "${GREEN}  -> build/usda-mcp-function.zip${NC}"
fi

# --- UI ---
if $BUILD_UI; then
    echo -e "${YELLOW}Building UI...${NC}"
    (
        cd "$REPO_ROOT/ui"
        npm run build
    )
    tar -czf "$BUILD_DIR/ui-dist.tar.gz" -C "$REPO_ROOT/ui/dist" .
    echo -e "${GREEN}  -> build/ui-dist.tar.gz${NC}"
fi

echo ""
echo -e "${GREEN}Build complete.${NC} Artifacts in build/:"
ls -lh "$BUILD_DIR"/*.zip "$BUILD_DIR"/*.tar.gz 2>/dev/null || true
