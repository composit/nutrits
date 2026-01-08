# Local Development Guide

This guide explains how to set up and run Nutrits locally without needing AWS infrastructure.

## Quick Start

The fastest way to get started:

```bash
# Run the initialization script
./dev/init-dev-env.sh

# Start the frontend (in a new terminal)
cd ui
npm run dev
```

Then open http://localhost:5173 and log in with:
- Email: `test@example.com`
- Password: `testpassword123`

## What Gets Started

The local development environment includes:

1. **PostgreSQL** (port 5432) - Local database using the same schema as production Aurora
2. **Mock AI Service** (port 8081) - Simulates AWS Bedrock for meal analysis
3. **Mock USDA Service** (port 8082) - Mocks or proxies USDA Food Data Central API
4. **API Server** (port 8080) - HTTP wrapper for your Lambda handlers
5. **Frontend Dev Server** (port 5173) - Vite dev server with hot reload

## Manual Setup

If you prefer manual setup or the script doesn't work:

### 1. Start Backend Services

```bash
docker compose up -d
```

Wait for services to be healthy:
```bash
docker compose ps
```

### 2. Create a Test User

Generate a password hash:
```bash
cd server/cmd/hash-password
go run . yourpassword
```

Copy the hash and create a user:
```bash
docker compose exec postgres psql -U nutrits_user -d nutrits

-- In psql:
INSERT INTO users (email, password_hash, first_name, last_name)
VALUES ('test@example.com', 'paste-hash-here', 'Test', 'User');
```

### 3. Start Frontend

```bash
cd ui
npm install
npm run dev
```

Update `ui/src/services/api.js` to use local API:
```javascript
const BASE_URL = 'http://localhost:8080';
```

## Architecture

### Production vs Development

**Production (AWS):**
```
Vue.js (CloudFront) → API Gateway → Lambda → Bedrock → USDA MCP Lambda → USDA API
                                       ↓
                                   Aurora PostgreSQL
```

**Local Development:**
```
Vue.js (Vite) → Local API Server → Mock AI → Mock USDA
                      ↓
                PostgreSQL (Docker)
```

## Mock Services

### Mock AI (Bedrock Replacement)

The mock AI service returns canned nutritional analysis responses. It's fast and free, perfect for UI development.

**Testing:**
```bash
curl -X POST http://localhost:8081/invoke-agent \
  -H "Content-Type: application/json" \
  -d '{"prompt": "Analyze this meal: chicken and rice"}'
```

### Mock USDA (USDA API Replacement)

Can operate in two modes:

**Mock Mode** (default): Returns canned food data
```bash
# Test search
curl "http://localhost:8082/fdc/v1/foods/search?query=chicken"
```

**Proxy Mode**: Forwards to real USDA API (requires free API key)

To enable proxy mode:
1. Get API key from https://fdc.nal.usda.gov/api-key-signup.html
2. Update `docker compose.yml`:
   ```yaml
   services:
     mock-usda:
       environment:
         REAL_USDA_API_KEY: your_key_here
   ```
3. Restart: `docker compose restart mock-usda`

## Common Tasks

### View Logs
```bash
# All services
docker compose logs -f

# Specific service
docker compose logs -f api-server
```

### Restart After Code Changes

**Backend (Go):**
```bash
docker compose build api-server
docker compose restart api-server
```

**Frontend (Vue):**
Hot reload is automatic - just save the file.

**Mock Services (Go):**
```bash
docker compose build mock-ai mock-usda
docker compose restart mock-ai mock-usda
```

### Database Operations

**Connect to database:**
```bash
docker compose exec postgres psql -U nutrits_user -d nutrits
```

**Reset database** (deletes all data):
```bash
docker compose down -v
docker compose up -d
```

**Query meals:**
```sql
SELECT id, description, calories, eaten_at
FROM meals
ORDER BY eaten_at DESC
LIMIT 10;
```

### Database Migrations

The project uses a simple, zero-dependency migration system with numbered SQL files.

**Run pending migrations:**
```bash
make migrate
```

**Preview migrations without applying:**
```bash
make migrate-dry-run
```

**Create a new migration:**
```bash
make migrate-new NAME=add_user_preferences
# Creates: server/migrations/0002_add_user_preferences.sql
```

**Migration files** are located in `server/migrations/` and are applied in order by version number. Each migration runs in a transaction, so partial failures won't corrupt your database.

**For production:** Run migrations via the bastion host before deploying new code:
```bash
# 1. Open SSH tunnel to Aurora through bastion
ssh -i ~/.ssh/nutrits-bastion.pem -L 5432:<aurora-endpoint>:5432 ec2-user@<bastion-ip>

# 2. In another terminal, run migrations
cd server && ./migrate -host localhost -sslmode require \
    -user <db-user> -password <db-pass> -dbname nutrits

# 3. Mark migrations as deployed
make migrate-mark-deployed ENV=prod
```

The deploy script (`./deploy.sh`) will detect pending migrations and remind you to run them before deploying.

### Test API Endpoints

**Login:**
```bash
curl -X POST http://localhost:8080/login \
  -H "Content-Type: application/json" \
  -d '{"email": "test@example.com", "password": "testpassword123"}'
```

**Analyze meal** (replace TOKEN with JWT from login):
```bash
curl -X POST http://localhost:8080/analyze-meal \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer TOKEN" \
  -d '{
    "description": "grilled chicken breast with brown rice and broccoli",
    "eaten_at": "2025-11-24T12:30:00Z"
  }'
```

**Get meal history:**
```bash
curl http://localhost:8080/meals \
  -H "Authorization: Bearer TOKEN"
```

## Makefile Commands

From the `dev/` directory:

```bash
make help          # Show all commands
make up            # Start services
make down          # Stop services
make restart       # Restart services
make logs          # View logs
make status        # Check service health
make test          # Test all services
make psql          # Connect to database
make clean         # Stop and remove all data
make rebuild       # Rebuild containers
```

## Environment Variables

Key environment variables (see `.env.example`):

- `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` - Database config
- `JWT_SECRET` - Secret for JWT tokens (change in production!)
- `BEDROCK_MOCK_URL` - URL of mock AI service
- `USDA_MOCK_URL` - URL of mock USDA service
- `REAL_USDA_API_KEY` - Optional real USDA API key
- `ENVIRONMENT` - Set to `development`

## Troubleshooting

### "Connection refused" errors

**Check if services are running:**
```bash
docker compose ps
```

**Check service health:**
```bash
curl http://localhost:8080/health
curl http://localhost:8081/health
curl http://localhost:8082/health
```

**Restart everything:**
```bash
docker compose restart
```

### Database connection errors

**Check PostgreSQL:**
```bash
docker compose logs postgres
```

**Test connection:**
```bash
docker compose exec postgres pg_isready -U nutrits_user
```

### Frontend can't connect to API

1. Ensure API is running: `curl http://localhost:8080/health`
2. Check API URL in `ui/src/services/api.js`
3. Check browser console for CORS errors (should be configured)
4. Verify you're using the correct port (8080, not 3000)

### "Port already in use"

**Find what's using the port:**
```bash
lsof -i :8080  # or whatever port
```

**Kill the process or change the port in docker compose.yml**

## Differences from Production

### Mocked Components

| Production | Development | Notes |
|------------|-------------|-------|
| AWS Bedrock | Mock AI Service | Canned responses, instant results |
| USDA API | Mock USDA Service | Can proxy to real API with key |
| AWS Lambda | HTTP Server | Same handlers, different wrapper |
| Aurora Serverless | PostgreSQL 16 | Same schema, compatible SQL |
| API Gateway | Direct HTTP | No transformations needed |

### Same as Production

- Database schema (identical)
- JWT authentication (same algorithm)
- Password hashing (same bcrypt config)
- API endpoints (same paths/methods)
- Request/response formats (same JSON)

## Testing Against Real AWS

To test real AWS Bedrock while keeping local database:

1. Remove mock URLs from environment
2. Configure AWS credentials: `aws configure`
3. Modify `dev/local-server.go` to remove mock overrides
4. Rebuild API server

**Note:** This will incur AWS charges.

## Production Deployment

This setup is for **development only**. For production:

1. Use Terraform configs in `tf/`
2. Deploy to AWS Lambda, Aurora, etc.
3. Use real AWS Bedrock
4. Set strong secrets and enable monitoring

## Additional Resources

- **Detailed Documentation:** `dev/README.md`
- **Architecture:** `ARCHITECTURE.md`
- **Contributing:** `CONTRIBUTING.md`
- **API Documentation:** See handler comments in `server/handlers.go`

## Clean Up

**Stop services:**
```bash
docker compose down
```

**Stop and delete all data:**
```bash
docker compose down -v
```

**Remove images too:**
```bash
docker compose down -v --rmi local
```

## Getting Help

1. Check logs: `docker compose logs <service>`
2. Verify health: `docker compose ps`
3. Review `dev/README.md`
4. Check `ARCHITECTURE.md` for system design
5. Test individual services with curl

## Next Steps

Once your local environment is running:

1. ✅ Explore the frontend UI
2. ✅ Analyze some test meals
3. ✅ Check the database to see stored meals
4. ✅ Try the meal history chat feature
5. ✅ Make code changes and see live updates
6. ✅ Write tests for your changes
7. ✅ Deploy to production when ready
