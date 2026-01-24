.PHONY: help dev dev-up dev-down dev-restart dev-logs dev-logs-api dev-status dev-clean \
        dev-rebuild dev-rebuild-api build server-build mcp-build ui-build ui-dev \
        test server-test lint server-lint ui-lint fmt deploy tf-plan tf-apply \
        install-deps check-tools psql clean \
        migrate migrate-dry-run migrate-new migrate-build migrate-mark-deployed

# Default target
help:
	@echo "Nutrits Development"
	@echo ""
	@echo "Local Development:"
	@echo "  dev            - Start all local services (db, api, mock-ai)"
	@echo "  dev-down       - Stop all local services"
	@echo "  dev-restart    - Restart all local services"
	@echo "  dev-logs       - View logs from all services"
	@echo "  dev-logs-api   - View logs from API server only"
	@echo "  dev-status     - Check service health"
	@echo "  dev-clean      - Stop services and remove volumes (deletes data!)"
	@echo "  dev-rebuild    - Rebuild all containers"
	@echo "  dev-rebuild-api - Rebuild and restart API server only"
	@echo "  psql           - Connect to PostgreSQL database"
	@echo ""
	@echo "Build:"
	@echo "  build          - Build all components (server, MCP, UI)"
	@echo "  server-build   - Build main Lambda function"
	@echo "  mcp-build      - Build USDA MCP Lambda"
	@echo "  ui-build       - Build frontend"
	@echo "  ui-dev         - Start UI development server"
	@echo ""
	@echo "Test & Lint:"
	@echo "  test           - Run all tests"
	@echo "  server-test    - Run Go tests"
	@echo "  lint           - Run all linters"
	@echo "  server-lint    - Lint Go code"
	@echo "  ui-lint        - Lint frontend code"
	@echo "  fmt            - Format Go code"
	@echo ""
	@echo "Deploy:"
	@echo "  deploy         - Deploy to AWS"
	@echo "  tf-plan        - Preview Terraform changes"
	@echo "  tf-apply       - Apply Terraform changes"
	@echo ""
	@echo "Database:"
	@echo "  migrate            - Run pending database migrations (local)"
	@echo "  migrate-dry-run    - Preview migrations without applying"
	@echo "  migrate-new        - Create a new migration file (NAME=description)"
	@echo "  migrate-mark-deployed - Mark migrations as deployed (ENV=prod|staging)"
	@echo ""
	@echo "Setup:"
	@echo "  install-deps   - Install all dependencies"
	@echo "  check-tools    - Verify required tools are installed"
	@echo "  clean          - Remove all build artifacts"

# =============================================================================
# Local Development
# =============================================================================

dev: dev-up ## Start local development environment
	@echo ""
	@echo "Local dev environment ready!"
	@echo "  API:      http://localhost:8080"
	@echo "  Database: localhost:5432"
	@echo ""
	@echo "Test user: test@example.com / password123"
	@echo ""
	@echo "Run 'make ui-dev' in another terminal to start the frontend"

dev-up:
	@echo "Starting services..."
	docker compose up -d
	@echo "Waiting for services to be healthy..."
	@sleep 3
	@docker compose ps

dev-down:
	@echo "Stopping services..."
	docker compose down

dev-restart:
	@echo "Restarting services..."
	docker compose restart

dev-logs:
	docker compose logs -f

dev-logs-api:
	docker compose logs -f api-server

dev-status:
	docker compose ps
	@echo ""
	@echo "Health checks:"
	@curl -sf http://localhost:8080/health > /dev/null && echo "  API:     healthy" || echo "  API:     unhealthy"
	@curl -sf http://localhost:8081/health > /dev/null && echo "  Mock AI: healthy" || echo "  Mock AI: unhealthy"

dev-clean:
	@echo "WARNING: This will delete all database data!"
	@read -p "Are you sure? [y/N] " -n 1 -r; \
	echo; \
	if [[ $$REPLY =~ ^[Yy]$$ ]]; then \
		docker compose down -v; \
		echo "Services stopped and volumes removed"; \
	else \
		echo "Cancelled"; \
	fi

dev-rebuild:
	@echo "Rebuilding containers..."
	docker compose build
	@echo "Rebuild complete. Run 'make dev' to start services"

dev-rebuild-api:
	@echo "Rebuilding API server..."
	docker compose build api-server
	docker compose restart api-server

psql:
	docker compose exec postgres psql -U nutrits_user -d nutrits

# =============================================================================
# Build
# =============================================================================

build: server-build mcp-build ui-build
	@echo "All components built successfully"

server-build:
	@echo "Building main Lambda function..."
	cd server && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bootstrap .
	cd server && zip function.zip bootstrap

mcp-build:
	@echo "Building USDA MCP Lambda..."
	cd server/cmd/usda-mcp && \
		GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o bootstrap main.go && \
		zip -q ../../usda-mcp-function.zip bootstrap && \
		rm bootstrap

ui-build:
	@echo "Building frontend..."
	cd ui && npm run build

ui-dev:
	@echo "Starting UI development server..."
	cd ui && npm run dev

# =============================================================================
# Test & Lint
# =============================================================================

test: server-test
	@echo "All tests passed"

server-test:
	@echo "Running Go tests..."
	cd server && go test -v -race -coverprofile=coverage.out ./...

lint: server-lint ui-lint
	@echo "All linting passed"

server-lint:
	@echo "Linting Go code..."
	cd server && golangci-lint run ./...

ui-lint:
	@echo "Linting frontend code..."
	cd ui && npm run lint

fmt:
	@echo "Formatting Go code..."
	cd server && gofumpt -l -w .

# =============================================================================
# Deploy
# =============================================================================

deploy:
	@echo "Deploying to AWS..."
	@echo "Run: ./deploy.sh [shared|prod|staging]"
	@echo "Example: ./deploy.sh staging"

tf-plan:
	@echo "Planning Terraform changes..."
	cd tf && terraform plan

tf-apply:
	@echo "Applying Terraform changes..."
	cd tf && terraform apply

# =============================================================================
# Database Migrations
# =============================================================================

migrate-build:
	@echo "Building migrate tool..."
	cd server && go build -o migrate ./cmd/migrate

migrate: migrate-build
	@echo "Running database migrations..."
	cd server && ./migrate -dir migrations

migrate-dry-run: migrate-build
	@echo "Previewing pending migrations..."
	cd server && ./migrate -dir migrations -dry-run

migrate-new:
ifndef NAME
	$(error NAME is required. Usage: make migrate-new NAME=add_user_settings)
endif
	$(eval VERSION := $(shell printf "%04d" $$(($$(ls -1 server/migrations/*.sql 2>/dev/null | wc -l) + 1))))
	@echo "Creating migration $(VERSION)_$(NAME).sql"
	@echo "-- Migration: $(VERSION)_$(NAME)" > server/migrations/$(VERSION)_$(NAME).sql
	@echo "-- Description: TODO - Add description" >> server/migrations/$(VERSION)_$(NAME).sql
	@echo "" >> server/migrations/$(VERSION)_$(NAME).sql
	@echo "Created: server/migrations/$(VERSION)_$(NAME).sql"

migrate-mark-deployed:
ifndef ENV
	$(error ENV is required. Usage: make migrate-mark-deployed ENV=prod)
endif
	@echo "Marking migrations as deployed for $(ENV)..."
	git tag -f "deployed-migrations-$(ENV)" HEAD
	@echo "Tagged HEAD as deployed-migrations-$(ENV)"

# =============================================================================
# Setup
# =============================================================================

install-deps:
	@echo "Installing Go dependencies..."
	cd server && go mod download
	@echo "Installing UI dependencies..."
	cd ui && npm install
	@echo "Dependencies installed"

check-tools:
	@echo "Checking for required tools..."
	@command -v go >/dev/null 2>&1 || { echo "go is not installed"; exit 1; }
	@command -v node >/dev/null 2>&1 || { echo "node is not installed"; exit 1; }
	@command -v docker >/dev/null 2>&1 || { echo "docker is not installed"; exit 1; }
	@echo "All required tools are installed"

clean:
	@echo "Cleaning build artifacts..."
	rm -f server/bootstrap server/function.zip
	rm -f server/cmd/usda-mcp/bootstrap
	rm -f server/usda-mcp-function.zip
	rm -f server/migrate
	rm -rf ui/dist
	@echo "Build artifacts cleaned"
