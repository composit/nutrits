#!/bin/bash
# Load secrets from pass password manager into .env file
# Usage: ./scripts/load-secrets.sh

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/.env"

echo "Loading secrets from pass into .env..."

# Check if pass is installed
if ! command -v pass &> /dev/null; then
    echo "Error: pass password manager is not installed"
    echo "Install it with: sudo apt install pass"
    exit 1
fi

# Check if .env file exists
if [ ! -f "$ENV_FILE" ]; then
    echo "Error: .env file not found at $ENV_FILE"
    echo "Please create it from .env.example first"
    exit 1
fi

# Get USDA API key from pass
# Adjust the pass path to match where you store the key
echo -n "Enter the pass path for USDA API key (e.g., 'nutrits/usda-api-key'): "
read PASS_PATH

if [ -z "$PASS_PATH" ]; then
    echo "Error: No pass path provided"
    exit 1
fi

echo "Retrieving USDA API key from pass..."
USDA_KEY=$(pass show "$PASS_PATH" 2>/dev/null)

if [ -z "$USDA_KEY" ]; then
    echo "Error: Failed to retrieve key from pass at path: $PASS_PATH"
    echo "Make sure the key exists in pass"
    exit 1
fi

# Update .env file
echo "Updating .env file..."
if grep -q "^REAL_USDA_API_KEY=" "$ENV_FILE"; then
    # Replace existing line
    sed -i "s|^REAL_USDA_API_KEY=.*|REAL_USDA_API_KEY=$USDA_KEY|" "$ENV_FILE"
else
    # Add new line
    echo "REAL_USDA_API_KEY=$USDA_KEY" >> "$ENV_FILE"
fi

echo "✓ USDA API key loaded successfully!"
echo ""
echo "To use the real USDA API instead of the mock:"
echo "  1. Make sure the mock-usda service is configured to use REAL_USDA_API_KEY"
echo "  2. Restart docker containers: docker compose up -d"
