# Nutrits Local Development Environment

This directory contains everything you need to run Nutrits locally using Docker Compose, without needing AWS infrastructure.

## Overview

The local development environment consists of:

1. **PostgreSQL Database** - Mimics AWS Aurora Serverless
2. **Mock AI Service** - Replaces AWS Bedrock for meal analysis
3. **Mock USDA Service** - Mocks or proxies USDA Food Data Central API
4. **API Server** - HTTP wrapper for Lambda handlers
5. **Frontend Dev Server** - Vite development server (run separately)

## Architecture Comparison

### Production (AWS)
```
Vue.js (CloudFront) → API Gateway → Lambda → Bedrock Agent → USDA MCP Lambda → USDA API
                                       ↓
                                    Aurora PostgreSQL
```

### Local Development
```
Vue.js (Vite) → Local API Server → Mock AI → Mock USDA
                      ↓
                  PostgreSQL (Docker)
```

## Quick Start

### Prerequisites

- Docker and Docker Compose installed
- Node.js 18+ (for frontend)
- Go 1.24+ (optional, for building outside Docker)

### 1. Start the Backend Services

From the project root:

```bash
# Start all services
docker-compose up -d

# Check service health
docker-compose ps

# View logs
docker-compose logs -f
```

This will start:
- PostgreSQL on `localhost:5432`
- Mock AI service on `localhost:8081`
- Mock USDA service on `localhost:8082`
- API Server on `localhost:8080`

### 2. Initialize the Database (First Time Only)

The database will be automatically initialized with the schema from `tf/init_db.sql`.

To create a test user:

```bash
# Connect to the database
docker-compose exec postgres psql -U nutrits_user -d nutrits

# In the psql shell, create a user
INSERT INTO users (email, password_hash, first_name, last_name)
VALUES ('test@example.com', '$2a$10$YourHashedPasswordHere', 'Test', 'User');
```

Or use the hash-password utility:

```bash
cd server/cmd/hash-password
go run . mypassword
# Copy the hash and use it in the INSERT statement above
```

### 3. Start the Frontend

In a separate terminal:

```bash
cd ui
npm install
npm run dev
```

The frontend will be available at `http://localhost:5173`

### 4. Configure Frontend API URL

Update `ui/src/services/api.js` to point to the local API server:

```javascript
const BASE_URL = 'http://localhost:8080';
```

## Service Details

### PostgreSQL Database

**URL**: `postgresql://nutrits_user:nutrits_dev_password@localhost:5432/nutrits`

The database uses the same schema as production (from `tf/init_db.sql`).

To connect with psql:
```bash
docker-compose exec postgres psql -U nutrits_user -d nutrits
```

To reset the database:
```bash
docker-compose down -v  # Warning: This deletes all data!
docker-compose up -d
```

### Mock AI Service

**URL**: `http://localhost:8081`

This service mocks AWS Bedrock and returns canned nutritional analysis responses.

**Endpoints**:
- `GET /health` - Health check
- `POST /invoke-agent` - Mock Bedrock InvokeInlineAgent
- `POST /converse` - Mock Bedrock Converse API

**How it works**:
- Parses meal descriptions from prompts
- Generates mock nutritional data based on meal length
- Returns properly formatted JSON responses
- Handles both meal analysis and chat queries

**Testing directly**:
```bash
curl -X POST http://localhost:8081/invoke-agent \
  -H "Content-Type: application/json" \
  -d '{"prompt": "Analyze the nutritional content of the following meal: \"grilled chicken and rice\""}'
```

### Mock USDA Service

**URL**: `http://localhost:8082`

This service can operate in two modes:

1. **Mock Mode** (default): Returns canned USDA food data
2. **Proxy Mode**: Forwards requests to real USDA API (requires API key)

**Endpoints**:
- `GET /health` - Health check
- `GET/POST /fdc/v1/foods/search` - Search foods
- `GET /fdc/v1/food/{fdcId}` - Get food details

**To enable proxy mode**:

1. Get a USDA API key from https://fdc.nal.usda.gov/api-key-signup.html
2. Set the environment variable in `docker-compose.yml`:

```yaml
services:
  mock-usda:
    environment:
      REAL_USDA_API_KEY: your_api_key_here
```

3. Restart the service:
```bash
docker-compose restart mock-usda
```

**Testing directly**:
```bash
# Search for foods
curl "http://localhost:8082/fdc/v1/foods/search?query=chicken&pageSize=5"

# Get food details
curl "http://localhost:8082/fdc/v1/food/171477"
```

### API Server

**URL**: `http://localhost:8080`

This is an HTTP wrapper around your Lambda handlers, making them accessible via standard HTTP instead of Lambda events.

**Endpoints** (same as production):
- `POST /register` - User registration
- `POST /login` - User login
- `POST /analyze-meal` - Analyze a meal (requires auth)
- `GET /meals` - Get meal history (requires auth)
- `DELETE /meals?id={id}` - Delete a meal (requires auth)
- `POST /chat-meals` - Chat with meal history (requires auth)
- `GET /health` - Health check

**Authentication**:
Same JWT-based auth as production. Include the token in the Authorization header:
```
Authorization: Bearer <your-jwt-token>
```

**Testing directly**:
```bash
# Health check
curl http://localhost:8080/health

# Login
curl -X POST http://localhost:8080/login \
  -H "Content-Type: application/json" \
  -d '{"email": "test@example.com", "password": "yourpassword"}'

# Analyze meal (with token from login)
curl -X POST http://localhost:8080/analyze-meal \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer YOUR_JWT_TOKEN" \
  -d '{"description": "grilled chicken breast with steamed broccoli and brown rice"}'
```

## Development Workflow

### Making Backend Changes

If you modify Go code in `server/`:

```bash
# Rebuild and restart the API server
docker-compose build api-server
docker-compose restart api-server
```

For faster iteration during development, you can run the local server outside Docker:

```bash
cd server
export DB_HOST=localhost
export DB_PORT=5432
export DB_NAME=nutrits
export DB_USER=nutrits_user
export DB_PASSWORD=nutrits_dev_password
export JWT_SECRET=dev-jwt-secret-change-in-production
export BEDROCK_MOCK_URL=http://localhost:8081
export USDA_MOCK_URL=http://localhost:8082
export ENVIRONMENT=development

go run ../dev/local-server.go
```

### Making Frontend Changes

The Vite dev server has hot reload, so changes appear immediately. No restart needed.

### Updating Mock Services

If you modify Python mock services in `dev/`:

```bash
# Rebuild and restart
docker-compose build mock-ai mock-usda
docker-compose restart mock-ai mock-usda
```

Or run them directly with Python:

```bash
cd dev
pip install flask requests
python mock-ai-server.py  # Runs on :8081
python mock-usda-server.py  # Runs on :8082
```

## Troubleshooting

### Database connection errors

**Problem**: `connection refused` or `could not connect to server`

**Solution**:
```bash
# Check if postgres is running
docker-compose ps

# Check postgres logs
docker-compose logs postgres

# Restart postgres
docker-compose restart postgres
```

### API server can't connect to mock services

**Problem**: API server logs show connection errors to mock-ai or mock-usda

**Solution**:
```bash
# Check if all services are healthy
docker-compose ps

# Ensure services are on the same network
docker network inspect nutrits_nutrits-network

# Restart all services
docker-compose restart
```

### Frontend can't connect to API

**Problem**: CORS errors or connection refused in browser console

**Solution**:
1. Ensure API server is running: `curl http://localhost:8080/health`
2. Check frontend API URL in `ui/src/services/api.js`
3. Check browser console for specific error messages
4. Ensure CORS headers are set correctly (already configured in handlers)

### Mock AI returns errors

**Problem**: Meal analysis fails with errors from mock-ai

**Solution**:
```bash
# Check mock-ai logs
docker-compose logs mock-ai

# Test directly
curl -X POST http://localhost:8081/health

# Restart the service
docker-compose restart mock-ai
```

### Port already in use

**Problem**: `bind: address already in use`

**Solution**:
```bash
# Find what's using the port (e.g., 8080)
lsof -i :8080

# Kill the process or change the port in docker-compose.yml
```

## Differences from Production

### What's Mocked

1. **AWS Bedrock** → Mock AI Service
   - Returns canned responses instead of real AI analysis
   - Fast and free
   - Good enough for UI/UX development

2. **USDA API** → Mock USDA Service (optional)
   - Can use real API with a free API key
   - Mock mode provides instant responses
   - Limited food database in mock mode

3. **AWS Lambda** → Local HTTP Server
   - Standard HTTP instead of Lambda events
   - Same handler code, different wrapper
   - Easier debugging

4. **Aurora Serverless** → PostgreSQL 16
   - Same database schema
   - Compatible SQL dialect
   - Faster local performance

5. **API Gateway** → Direct HTTP
   - No request/response transformations
   - CORS handled in code
   - Same endpoints

### What's NOT Mocked

- **Database Schema**: Identical to production
- **JWT Authentication**: Same algorithm and flow
- **Password Hashing**: Same bcrypt configuration
- **API Endpoints**: Same paths and methods
- **Request/Response Format**: Same JSON structures

## Testing

### Manual Testing Checklist

- [ ] User registration works
- [ ] User login returns JWT token
- [ ] Meal analysis saves to database
- [ ] Meal history retrieval works
- [ ] Meal deletion works
- [ ] Chat with meal history works
- [ ] Frontend displays meals correctly
- [ ] JWT authentication prevents unauthorized access

### Automated Testing

Run Go tests:
```bash
cd server
go test -v ./...
```

Run frontend tests (if configured):
```bash
cd ui
npm test
```

## Environment Variables Reference

See `.env.example` for all available environment variables.

Key variables:
- `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` - Database connection
- `JWT_SECRET` - Secret for signing JWT tokens (use a strong secret in production)
- `BEDROCK_MOCK_URL` - URL of mock AI service
- `USDA_MOCK_URL` - URL of mock USDA service
- `REAL_USDA_API_KEY` - Optional USDA API key for real data
- `ENVIRONMENT` - Set to `development` for local dev

## Switching to Real AWS Services

If you want to test against real AWS services while keeping the local database:

1. Remove the mock service URLs:
```bash
unset BEDROCK_MOCK_URL
unset USDA_MOCK_URL
```

2. Ensure your AWS credentials are configured:
```bash
aws configure
```

3. Update the API server to use real AWS SDK (remove mock overrides in local-server.go)

4. Restart the API server

Note: This will incur AWS charges for Bedrock usage.

## Cleanup

```bash
# Stop all services
docker-compose down

# Stop and remove volumes (deletes all data)
docker-compose down -v

# Remove built images
docker-compose down --rmi local
```

## Next Steps

- Add integration tests
- Set up hot reload for Go code
- Add database migrations tool
- Create seed data scripts
- Add monitoring/metrics dashboard

## Getting Help

If you encounter issues:

1. Check service logs: `docker-compose logs <service-name>`
2. Verify all services are healthy: `docker-compose ps`
3. Check the main README.md and ARCHITECTURE.md
4. Review environment variables in docker-compose.yml

## Production Deployment

This local setup is for **development only**. Never use it in production.

For production deployment:
1. Use the Terraform configs in `tf/`
2. Deploy to AWS Lambda, Aurora, etc.
3. Use real AWS Bedrock, not mocks
4. Set strong secrets and credentials
5. Enable proper monitoring and logging
