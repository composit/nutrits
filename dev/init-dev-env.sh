#!/usr/bin/env bash
# Initialize the local development environment

set -e  # Exit on error

echo "=========================================="
echo "Nutrits Local Development Setup"
echo "=========================================="
echo ""

# Check prerequisites
echo "Checking prerequisites..."

if ! command -v docker &> /dev/null; then
    echo "❌ Docker is not installed. Please install Docker first."
    exit 1
fi
echo "✓ Docker is installed"

if ! command -v docker-compose &> /dev/null; then
    echo "❌ Docker Compose is not installed. Please install Docker Compose first."
    exit 1
fi
echo "✓ Docker Compose is installed"

if ! command -v node &> /dev/null; then
    echo "⚠️  Node.js is not installed. You'll need it to run the frontend."
    echo "   Install it from https://nodejs.org/"
else
    NODE_VERSION=$(node --version)
    echo "✓ Node.js is installed ($NODE_VERSION)"
fi

if ! command -v go &> /dev/null; then
    echo "⚠️  Go is not installed. You'll need it for the hash-password utility."
    echo "   Install it from https://go.dev/"
else
    GO_VERSION=$(go version)
    echo "✓ Go is installed ($GO_VERSION)"
fi

echo ""
echo "=========================================="
echo "Starting Services"
echo "=========================================="
echo ""

# Navigate to project root
cd "$(dirname "$0")/.."

# Start services
echo "Starting Docker containers..."
docker-compose up -d

echo ""
echo "Waiting for services to be healthy..."
sleep 10

# Check service health
echo ""
echo "Checking service health..."

if curl -sf http://localhost:8080/health > /dev/null 2>&1; then
    echo "✓ API Server is healthy (http://localhost:8080)"
else
    echo "❌ API Server is not responding"
fi

if curl -sf http://localhost:8081/health > /dev/null 2>&1; then
    echo "✓ Mock AI is healthy (http://localhost:8081)"
else
    echo "❌ Mock AI is not responding"
fi

if curl -sf http://localhost:8082/health > /dev/null 2>&1; then
    echo "✓ Mock USDA is healthy (http://localhost:8082)"
else
    echo "❌ Mock USDA is not responding"
fi

# Test database connection
if docker-compose exec -T postgres pg_isready -U nutrits_user > /dev/null 2>&1; then
    echo "✓ PostgreSQL is healthy (localhost:5432)"
else
    echo "❌ PostgreSQL is not responding"
fi

echo ""
echo "=========================================="
echo "Creating Test User"
echo "=========================================="
echo ""

# Check if hash-password tool exists
if [ -f "server/cmd/hash-password/main.go" ]; then
    echo "Generating password hash for test user..."
    cd server/cmd/hash-password
    HASH=$(go run . "testpassword123" 2>/dev/null | grep -v "Password hash:" | tail -1)
    cd ../../..

    echo "Creating test user (test@example.com / testpassword123)..."
    docker-compose exec -T postgres psql -U nutrits_user -d nutrits <<-EOSQL > /dev/null 2>&1
		INSERT INTO users (email, password_hash, first_name, last_name)
		VALUES ('test@example.com', '$HASH', 'Test', 'User')
		ON CONFLICT (email) DO NOTHING;
	EOSQL
    echo "✓ Test user created"
else
    echo "⚠️  Could not find hash-password utility. You'll need to create a user manually."
fi

echo ""
echo "=========================================="
echo "Frontend Setup"
echo "=========================================="
echo ""

if [ -d "ui" ]; then
    echo "Installing frontend dependencies..."
    cd ui
    if command -v npm &> /dev/null; then
        npm install
        echo "✓ Frontend dependencies installed"

        # Update API URL in frontend config if needed
        if [ -f "src/services/api.js" ]; then
            if grep -q "localhost:8080" src/services/api.js; then
                echo "✓ Frontend is already configured for local development"
            else
                echo "⚠️  You may need to update the API URL in ui/src/services/api.js"
                echo "   Change BASE_URL to 'http://localhost:8080'"
            fi
        fi
    else
        echo "⚠️  npm not found. Skipping frontend setup."
    fi
    cd ..
else
    echo "⚠️  ui directory not found. Skipping frontend setup."
fi

echo ""
echo "=========================================="
echo "Setup Complete!"
echo "=========================================="
echo ""
echo "Your local development environment is ready!"
echo ""
echo "📍 Service URLs:"
echo "   - API Server:   http://localhost:8080"
echo "   - Mock AI:      http://localhost:8081"
echo "   - Mock USDA:    http://localhost:8082"
echo "   - PostgreSQL:   localhost:5432"
echo ""
echo "🔑 Test Account:"
echo "   Email:    test@example.com"
echo "   Password: testpassword123"
echo ""
echo "🚀 Next Steps:"
echo ""
echo "   1. Start the frontend dev server:"
echo "      cd ui && npm run dev"
echo ""
echo "   2. Open your browser to:"
echo "      http://localhost:5173"
echo ""
echo "   3. Log in with the test account and start developing!"
echo ""
echo "📚 Useful Commands:"
echo "   - View logs:           docker-compose logs -f"
echo "   - Stop services:       docker-compose down"
echo "   - Restart services:    docker-compose restart"
echo "   - Connect to DB:       docker-compose exec postgres psql -U nutrits_user -d nutrits"
echo "   - Rebuild API:         docker-compose build api-server && docker-compose restart api-server"
echo ""
echo "📖 See dev/README.md for more information"
echo ""
