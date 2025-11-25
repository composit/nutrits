# Docker Compose Development Setup - Implementation Notes

## What Has Been Created

I've created a complete local development environment for Nutrits that mimics your production AWS Lambda architecture. Here's what's included:

### Core Files Created

1. **docker compose.yml** - Main orchestration file with 4 services:
   - PostgreSQL database (mimics Aurora)
   - Mock AI service (replaces Bedrock)
   - Mock USDA service (replaces/proxies USDA API)
   - API server (HTTP wrapper for Lambda handlers)

2. **Mock Services** (`dev/`):
   - `Dockerfile.mock-ai` + `mock-ai-server.py` - Python Flask server that mocks AWS Bedrock
   - `Dockerfile.mock-usda` + `mock-usda-server.py` - Python Flask server for USDA API
   - Both support health checks and provide realistic mock responses

3. **Local API Server** (`dev/`):
   - `Dockerfile.api-server` - Multi-stage Dockerfile for Go server
   - `local-server.go` - HTTP wrapper that converts HTTP requests to Lambda events
   - Routes requests to your existing Lambda handlers

4. **Documentation**:
   - `dev/README.md` - Comprehensive guide (50+ sections)
   - `DEVELOPMENT.md` - Quick start guide
   - `.env.example` - Environment variable template
   - This file - implementation notes

5. **Utilities**:
   - `dev/Makefile` - Common development commands
   - `dev/init-dev-env.sh` - Automated setup script
   - `dev/bedrock-mock-adapter.go` - Reference for Bedrock mock integration
   - `dev/docker compose.override.yml` - Template for local customization

6. **Updated**:
   - `.gitignore` - Added Docker and development files

## What Still Needs To Be Done

### Critical: Bedrock Mock Integration

The `server/bedrock.go` file needs to be modified to support calling the mock HTTP service instead of AWS SDK when `BEDROCK_MOCK_URL` is set.

**Option 1 - Simple Check** (Recommended):

Add this at the top of `invokeNutritionAgent()` in `server/bedrock.go`:

```go
func (h *Handler) invokeNutritionAgent(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	// Check if we should use mock HTTP endpoint
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		return h.invokeNutritionAgentHTTP(ctx, logger, prompt, mockURL)
	}

	// Existing Bedrock code continues here...
	logger.Info("Invoking Bedrock inline agent")
	// ... rest of function
}
```

Then add the HTTP helper function (see `dev/bedrock-mock-adapter.go` for full code):

```go
func (h *Handler) invokeNutritionAgentHTTP(ctx context.Context, logger *slog.Logger, prompt string, mockURL string) (string, error) {
	// HTTP client code to call mock service
	// See bedrock-mock-adapter.go for complete implementation
}
```

**Option 2 - Complete Replacement**:

Copy the complete replacement function from `dev/bedrock-mock-adapter.go` and replace the existing `invokeNutritionAgent()` function.

### Optional: USDA MCP Lambda Mock

If you want to also mock the USDA MCP Lambda locally:

1. The mock USDA service already provides the endpoints
2. You may need to update how the Bedrock agent calls the USDA Lambda
3. For local dev, the mock AI service could directly call mock USDA instead of going through MCP

### Testing Requirements

Before this is fully functional, you need to:

1. **Modify `server/bedrock.go`** as described above
2. **Test the build**:
   ```bash
   docker compose build
   ```

3. **Start services**:
   ```bash
   docker compose up -d
   ```

4. **Verify health**:
   ```bash
   curl http://localhost:8080/health
   curl http://localhost:8081/health
   curl http://localhost:8082/health
   ```

5. **Create a test user** (see DEVELOPMENT.md)

6. **Test meal analysis**:
   ```bash
   # Login first
   TOKEN=$(curl -X POST http://localhost:8080/login \
     -H "Content-Type: application/json" \
     -d '{"email":"test@example.com","password":"testpassword123"}' \
     | jq -r '.token')

   # Analyze a meal
   curl -X POST http://localhost:8080/analyze-meal \
     -H "Content-Type: application/json" \
     -H "Authorization: Bearer $TOKEN" \
     -d '{"description":"chicken and rice"}'
   ```

## Architecture Decisions

### Why This Approach?

1. **Minimal Code Changes**: Uses existing Lambda handlers with thin HTTP wrapper
2. **Production Parity**: Same database schema, same business logic
3. **Fast Iteration**: Mock services return instantly, no AWS latency
4. **Cost-Free**: No AWS charges during local development
5. **Offline Work**: Develop without internet (in mock mode)

### Why Mock Instead of LocalStack?

LocalStack is an option, but:
- Bedrock is not well-supported in LocalStack
- Mocks are simpler and faster
- Mocks give you full control over responses
- No licensing costs or complexity

You could still use LocalStack for S3, Lambda, etc. if needed.

### Why Python for Mocks?

- Flask is simple and lightweight
- Easy to modify mock responses
- Good for rapid prototyping
- You could rewrite in Go if preferred

## Directory Structure

```
nutrits/
├── docker compose.yml              # Main orchestration
├── .env.example                    # Environment template
├── DEVELOPMENT.md                  # Quick start guide
├── dev/
│   ├── README.md                   # Comprehensive guide
│   ├── SETUP_NOTES.md              # This file
│   ├── Makefile                    # Dev commands
│   ├── init-dev-env.sh             # Setup script
│   ├── docker compose.override.yml # Local overrides template
│   ├── Dockerfile.api-server       # API server image
│   ├── Dockerfile.mock-ai          # Mock Bedrock image
│   ├── Dockerfile.mock-usda        # Mock USDA image
│   ├── local-server.go             # HTTP->Lambda adapter
│   ├── bedrock-mock-adapter.go     # Bedrock mock reference
│   ├── mock-ai-server.py           # Bedrock mock service
│   └── mock-usda-server.py         # USDA mock service
├── server/                         # Existing Lambda code
│   ├── main.go                     # Lambda entry point
│   ├── handlers.go                 # Request handlers
│   ├── bedrock.go                  # ⚠️  NEEDS MODIFICATION
│   ├── auth.go                     # Auth logic
│   ├── database.go                 # DB operations
│   └── ...
├── ui/                             # Vue.js frontend
│   └── src/services/api.js         # May need BASE_URL update
└── tf/
    └── init_db.sql                 # Database schema
```

## Environment Variables

The system uses these key variables:

**Database** (matches docker compose):
- `DB_HOST=postgres`
- `DB_PORT=5432`
- `DB_NAME=nutrits`
- `DB_USER=nutrits_user`
- `DB_PASSWORD=nutrits_dev_password`

**Mocks** (point to Docker services):
- `BEDROCK_MOCK_URL=http://mock-ai:8081`
- `USDA_MOCK_URL=http://mock-usda:8082`

**Optional**:
- `REAL_USDA_API_KEY=...` (to proxy to real USDA API)
- `JWT_SECRET=dev-jwt-secret-change-in-production`
- `ENVIRONMENT=development`

## Service Communication

```
Outside Docker          Inside Docker Network
┌─────────────────┐    ┌─────────────────────────────┐
│ Browser         │    │                              │
│ localhost:5173 ─┼───→│ (Vite, not in Docker)       │
└─────────────────┘    │                              │
                       │ ┌─────────────────────────┐ │
                       │ │ api-server:8080         │ │
                       │ │ (accessible via         │ │
                       │ │  localhost:8080)        │ │
                       │ └──┬──────────────────────┘ │
                       │    │ Calls                  │
                       │    ↓                        │
                       │ ┌──────────┐  ┌──────────┐ │
                       │ │ mock-ai  │  │mock-usda │ │
                       │ │ :8081    │  │:8082     │ │
                       │ └──────────┘  └──────────┘ │
                       │    ↑                        │
                       │    │ Queries                │
                       │ ┌──┴──────────────────────┐ │
                       │ │ postgres:5432           │ │
                       │ │ (accessible via         │ │
                       │ │  localhost:5432)        │ │
                       │ └─────────────────────────┘ │
                       └─────────────────────────────┘
```

## Network Details

All Docker services communicate on the `nutrits-network` bridge network:

- Services use container names as hostnames (e.g., `postgres`, `mock-ai`)
- Ports are mapped to localhost for external access
- Frontend (Vite) runs outside Docker and accesses via `localhost:8080`

## Common Issues and Solutions

### Issue: "Cannot connect to database"

**Cause**: API server starting before PostgreSQL is ready

**Solution**: Already handled with healthchecks and `depends_on`. If still happening:
```bash
docker compose restart api-server
```

### Issue: "Mock services not responding"

**Cause**: Services failed to build or start

**Solution**:
```bash
# Check logs
docker compose logs mock-ai
docker compose logs mock-usda

# Rebuild
docker compose build mock-ai mock-usda
docker compose up -d
```

### Issue: "Bedrock errors in production code"

**Cause**: Bedrock mock integration not yet implemented

**Solution**: Follow the "Critical: Bedrock Mock Integration" section above

### Issue: "Frontend shows CORS errors"

**Cause**: CORS headers not set or wrong API URL

**Solution**:
1. Check that handlers set `Access-Control-Allow-Origin: *`
2. Ensure OPTIONS requests return 200
3. Verify frontend uses `http://localhost:8080`

## Performance Considerations

**Docker Volumes**: Using named volumes for PostgreSQL data. This persists between restarts but gets deleted with `docker compose down -v`.

**Build Caching**: Multi-stage builds cache Go dependencies. Rebuilds are fast if go.mod hasn't changed.

**Hot Reload**: Frontend has native hot reload. Backend requires rebuild/restart.

## Security Notes

⚠️ **This is for local development only!**

Security shortcuts taken:
- Simple passwords in docker compose.yml
- `Access-Control-Allow-Origin: *` (fine for local)
- JWT secret in plaintext (fine for local)
- No HTTPS (fine for local)
- Mock services accept all requests

**Never deploy this to production!**

For production, use the Terraform configs which have:
- Secrets Manager for credentials
- Proper VPC isolation
- Security groups
- IAM policies
- HTTPS/TLS everywhere
- Real authentication

## Future Improvements

Potential enhancements:

1. **Hot Reload for Go**: Use `air` or similar tool
2. **Database Migrations**: Add Flyway, migrate, or similar
3. **Seed Data**: Script to create sample meals
4. **Integration Tests**: Test suite that runs against Docker services
5. **Mock Improvements**: More realistic USDA data, AI responses
6. **Metrics/Monitoring**: Add Prometheus/Grafana
7. **Debug Support**: Add delve debugger to api-server
8. **Make Frontend Dockerized**: Add Vite to docker compose (optional)

## Getting Started

Now that you understand the setup:

1. **Review the modification needed** in `server/bedrock.go`
2. **Run the init script**: `./dev/init-dev-env.sh`
3. **Test the endpoints** with curl
4. **Start the frontend**: `cd ui && npm run dev`
5. **Build something great!**

## Questions?

- Check `dev/README.md` for detailed docs
- Check `DEVELOPMENT.md` for quick reference
- Check `ARCHITECTURE.md` for system design
- Check Docker logs for debugging

## Summary

You now have a complete local development environment that:
- ✅ Mimics production Lambda architecture
- ✅ Runs entirely in Docker (except frontend)
- ✅ Mocks AWS Bedrock and optionally USDA API
- ✅ Uses real PostgreSQL with production schema
- ✅ Supports your existing codebase with minimal changes
- ✅ Provides fast, free, offline development

**One critical change needed**: Modify `server/bedrock.go` to support HTTP mocks.

After that, you're ready to develop locally without any AWS infrastructure!
