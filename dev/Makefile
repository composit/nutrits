# Makefile for local development environment

.PHONY: help up down restart logs clean rebuild test seed

help: ## Show this help message
	@echo "Nutrits Local Development Environment"
	@echo ""
	@echo "Available commands:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

up: ## Start all services
	@echo "Starting services..."
	cd .. && docker-compose up -d
	@echo "Waiting for services to be healthy..."
	@sleep 5
	@echo ""
	@echo "Services started! Access points:"
	@echo "  - API Server:   http://localhost:8080"
	@echo "  - Mock AI:      http://localhost:8081"
	@echo "  - Mock USDA:    http://localhost:8082"
	@echo "  - PostgreSQL:   localhost:5432"
	@echo ""
	@echo "Run 'make logs' to view logs"
	@echo "Run 'make status' to check service health"

down: ## Stop all services
	@echo "Stopping services..."
	cd .. && docker-compose down

restart: ## Restart all services
	@echo "Restarting services..."
	cd .. && docker-compose restart

logs: ## View logs from all services
	cd .. && docker-compose logs -f

logs-api: ## View API server logs only
	cd .. && docker-compose logs -f api-server

logs-db: ## View database logs only
	cd .. && docker-compose logs -f postgres

status: ## Check service status
	cd .. && docker-compose ps

clean: ## Stop services and remove volumes (deletes all data!)
	@echo "WARNING: This will delete all database data!"
	@read -p "Are you sure? [y/N] " -n 1 -r; \
	echo; \
	if [[ $$REPLY =~ ^[Yy]$$ ]]; then \
		cd .. && docker-compose down -v; \
		echo "Services stopped and volumes removed"; \
	else \
		echo "Cancelled"; \
	fi

rebuild: ## Rebuild all containers
	@echo "Rebuilding containers..."
	cd .. && docker-compose build
	@echo "Rebuild complete. Run 'make up' to start services"

rebuild-api: ## Rebuild only the API server
	@echo "Rebuilding API server..."
	cd .. && docker-compose build api-server
	cd .. && docker-compose restart api-server
	@echo "API server rebuilt and restarted"

rebuild-mocks: ## Rebuild mock services
	@echo "Rebuilding mock services..."
	cd .. && docker-compose build mock-ai mock-usda
	cd .. && docker-compose restart mock-ai mock-usda
	@echo "Mock services rebuilt and restarted"

test-api: ## Test API server health
	@echo "Testing API server..."
	@curl -f http://localhost:8080/health || (echo "API server is not healthy" && exit 1)
	@echo "API server is healthy!"

test-mocks: ## Test mock services health
	@echo "Testing mock AI service..."
	@curl -f http://localhost:8081/health || (echo "Mock AI is not healthy" && exit 1)
	@echo "Mock AI is healthy!"
	@echo "Testing mock USDA service..."
	@curl -f http://localhost:8082/health || (echo "Mock USDA is not healthy" && exit 1)
	@echo "Mock USDA is healthy!"

test: test-api test-mocks ## Test all services

psql: ## Connect to PostgreSQL database
	cd .. && docker-compose exec postgres psql -U nutrits_user -d nutrits

seed: ## Create a test user in the database
	@echo "Creating test user..."
	@echo "You'll need to provide a password hash. Generate one with:"
	@echo "  cd server/cmd/hash-password && go run . yourpassword"
	@echo ""
	@read -p "Enter password hash: " hash; \
	cd .. && docker-compose exec -T postgres psql -U nutrits_user -d nutrits <<-EOSQL
		INSERT INTO users (email, password_hash, first_name, last_name)
		VALUES ('test@example.com', '$$hash', 'Test', 'User')
		ON CONFLICT (email) DO NOTHING;
	EOSQL
	@echo "Test user created (or already exists)"

shell-api: ## Open shell in API server container
	cd .. && docker-compose exec api-server sh

shell-db: ## Open shell in PostgreSQL container
	cd .. && docker-compose exec postgres sh

tail: ## Tail logs from all services (alias for logs)
	$(MAKE) logs
