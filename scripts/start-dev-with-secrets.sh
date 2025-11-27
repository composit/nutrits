#!/usr/bin/env bash
# Start development environment with secrets from pass
# This is a convenience script that loads secrets and starts docker-compose

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

echo "========================================"
echo "Starting Nutrits Development with Secrets"
echo "========================================"
echo ""

# Option 1: Load from .env file directly
if [ -f "$PROJECT_ROOT/.env" ]; then
    source "$PROJECT_ROOT/.env"

    # If USDA API key is not set, try to load it from pass
    if [ -z "$REAL_USDA_API_KEY" ]; then
        echo "USDA API key not found in .env"
        echo "Would you like to load it from pass? (y/n)"
        read -r response

        if [ "$response" = "y" ]; then
            PASS_PATH="api.data.gov/api-key"

            export REAL_USDA_API_KEY=$(pass show "$PASS_PATH" 2>/dev/null)
            if [ -n "$REAL_USDA_API_KEY" ]; then
                echo "✓ USDA API key loaded from pass"
            else
                echo "⚠ Failed to load API key from pass"
            fi
        fi
    else
        echo "✓ Using USDA API key from .env"
    fi
fi

echo ""
echo "Starting Docker containers..."
docker compose up -d

echo ""
echo "========================================"
echo "Development environment is ready!"
echo "========================================"
echo ""
echo "Services:"
echo "  - API Server:   http://localhost:8080"
echo "  - PostgreSQL:   localhost:5432"
echo "  - Mock AI:      http://localhost:8081"
echo "  - Mock USDA:    http://localhost:8082"
echo ""

if [ -n "$REAL_USDA_API_KEY" ]; then
    echo "✓ Using real USDA API (key is set)"
else
    echo "ℹ Using mock USDA API (no key set)"
fi
