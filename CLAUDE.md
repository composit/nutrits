# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository layout

The actual source tree lives at `trees/main/` (git worktree pattern — `.git` is a pointer to `../../repo.git`). The parent `~/repos/nutrits/` directory holds dockerized-dev tooling: `Dockerfile` (Alpine + Go 1.26 + node + claude-code) and `justfile` (`just build`, `just bash`, `just claude` to launch a containerized dev shell or Claude session). Source code is mounted into the container at `~/repos/nutrits`.

Top-level dirs inside the repo:
- `server/` — Go backend, deployed as two Lambda binaries from one module
- `ui/` — Vue 3 + Vite SPA, deployed to S3 + CloudFront
- `server/migrations/` — numbered SQL migration files (`NNNN_name.sql`)
- `tf/` — Terraform IaC (referenced by deploy scripts; not checked into this tree)

## Build, test, lint

Backend (from `server/`):
```bash
go test -v ./...                                     # unit tests
go build .                                           # build main lambda
go build ./cmd/usda-mcp                              # build USDA MCP lambda
go build ./cmd/migrate                               # build migration tool
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o ../build/bootstrap .                                       # prod build: main lambda (bedrock-processor)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o ../build/usda-mcp/bootstrap ./cmd/usda-mcp            # prod build: USDA MCP lambda
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o ../build/nutrition-mcp/bootstrap ./cmd/nutrition-mcp  # prod build: multi-provider nutrition MCP lambda
```
Lambda runtime is `provided.al2023`, so **the file inside the deployment zip must be named exactly `bootstrap`** and zipped flat (the function `handler` setting is ignored for custom runtimes). Building or zipping it under any other name (e.g. `mcp-bootstrap`) makes every invocation fail with `Runtime.InvalidEntrypoint`. Build each lambda's `bootstrap` into its own `../build/<name>/` subdir so the names don't collide. The `just deploy-*` recipes (in the root `justfile`) and the sourcehut pipeline in `.build.yml` are the source of truth for the deploy build.

Run a single test: `go test -v -run TestAnalyzeMealEndpoint ./...`

Frontend (from `ui/`):
```bash
npm install
npm run dev       # vite dev server on http://localhost:5173
npm run build     # production build to dist/
npm run lint      # eslint --fix on .vue/.js/.jsx/.cjs/.mjs
```

Migrations (from `server/`):
```bash
go run ./cmd/migrate                         # apply pending against DB_HOST/PORT/USER/PASSWORD/NAME env vars
go run ./cmd/migrate -dry-run                # show pending without applying
go run ./cmd/migrate -schema staging         # apply against a specific Postgres schema (multi-env isolation on shared Aurora)
```

## Architecture: one Lambda, two event shapes

`server/main.go` is the entry point for **two Lambda functions deployed from the same binary** — and that same binary also runs as both an HTTP handler and an async worker.

- The build constraint `//go:build !dev` on `main.go` gates the Lambda startup so the package can be imported into tests under a `dev` tag without conflicting with `awslambda.Start`.
- `main.go` registers a single handler that **probes the incoming event JSON** for an `action` field (async) vs `httpMethod`/`path` (API Gateway) and dispatches accordingly. Don't add a second `lambda.Start` — extend the probe.
- API Gateway events go through `internal/lambda.Adapter`, which adapts a stdlib `http.Handler` (the `internal/handlers.Router`) to API Gateway proxy v1 events. **Handlers are written as ordinary `net/http` handlers**, not Lambda-shaped functions — this is intentional and makes them straightforward to test.
- Async events (`action: "process_meal"`) are routed to `internal/async.Processor`, which does the actual Bedrock agent invocation and DB update.

### The async meal flow (read this before touching meal handling)

`POST /analyze-meal` does **not** synchronously call Bedrock. The flow:

1. `MealsHandler.AnalyzeMeal` inserts the meal row with `status='pending'` (so it's durable even if the user navigates away), creates a DynamoDB job for polling, then **invokes the same Lambda function asynchronously** via `InvocationType=Event` with a `MealProcessEvent` payload. Returns HTTP 202.
2. AWS delivers the event to a fresh Lambda invocation, which probes the event, dispatches to `async.Processor.ProcessMealEvent`, calls the Bedrock inline agent, parses the JSON response, and updates the meal row (`status='completed'` or `'failed'`) and the job.
3. The frontend polls `GET /jobs/{jobId}` until status is `complete` or `failed` (see `ui/src/services/api.js` `pollForJobCompletion` — 2s interval, 90 attempts).

The Lambda function name is constructed from env vars: `${PROJECT_NAME}-${ENVIRONMENT}-bedrock-processor` (see `handlers/invoker.go`). Goroutines aren't viable here because Lambda freezes the runtime between invocations — self-invocation is the workaround.

When adding a new async event type, add an `Action` constant in `internal/async/events.go`, extend the switch in `handleAsyncEvent` (`main.go`), and add a processor method.

### Bedrock inline agent + USDA MCP

The main Lambda calls `bedrockagentruntime.InvokeInlineAgent` with an action group whose `ActionGroupExecutor` is the ARN of the separate USDA MCP Lambda (`cmd/usda-mcp`). The USDA Lambda implements two API paths the Bedrock agent can call: `/search` (food search by name) and `/food` (food details by `fdcId`). It calls the USDA Food Data Central API with `X-Api-Key` header.

The Bedrock response is streamed — `internal/ai/bedrock.go` collects chunks AND extracts a `RawResponse.Content` field from trace events (which contains the full structured JSON the model generated). The trace path is preferred over chunks because chunks may truncate JSON. If you change the response handling, preserve both paths.

The action group's OpenAPI schema is hard-coded in `internal/ai/schema.go` (not pulled from S3).

### Local development mode

Setting `BEDROCK_MOCK_URL` flips the app into local mode:
- DB password is read from `DB_PASSWORD` env var instead of Secrets Manager
- SSL mode is `disable` instead of `require`
- `NutritionAgent.InvokeAgent` calls the mock URL via HTTP POST `{"prompt": "..."}` and expects `{"response": "..."}`, bypassing real Bedrock entirely

`validateConfig` enforces a different required-env-vars set in local mode (DB creds) vs prod (Secrets Manager ARN, Bedrock model ID, AWS account info).

### Database access patterns

- Aurora Postgres. `DB_SCHEMA` env var (default `public`) sets `search_path` for multi-environment isolation on shared infrastructure — the migrate tool also creates the schema if missing.
- Stores in `internal/db/` (`MealsStore`, `UsersStore`) take a `*sql.DB` and use positional `$1, $2, ...` params (legacy). For NEW queries, follow the user's preference for named arguments (parent `CLAUDE.md`).
- Meals have a status state machine: `pending → analyzing → completed | failed`. `UpdateWithAnalysis` only runs on success; `UpdateFailed` writes the error message. The status check constraint is in migration `0003_add_meal_status.sql`.

### Auth & request context

- JWT (HS256, `JWT_SECRET` env). `middleware.Auth` validates and adds `user_id` to context.
- `middleware.RequestLogger` reads the `X-Correlation-ID` header (frontend generates a v4 UUID per request) and threads a `*slog.Logger` with that correlation ID through the request context. **Always use `middleware.GetLogger(ctx)` in handlers** — don't call `slog.Default()`.
- Registration is gated by an `INVITE_CODE` env var (handler rejects with 500 if unset, 403 if mismatched). There is no open signup.

### Routes (Go 1.22+ method-prefixed mux)

Defined in `internal/handlers/router.go`. Public: `POST /register`, `POST /login`, `POST /webauthn/login/begin`, `POST /webauthn/login/finish`. JWT-protected (`middleware.Auth`): `POST /analyze-meal`, `GET|DELETE /meals`, `POST /meals/reanalyze`, `POST /chat-meals`, `GET /jobs/{jobId}`, `GET|PUT /user/goals`, `POST /uploads/meal-image`, `POST /describe-meal-image`, `GET /meals/{id}/image-url`, `POST|GET /user/api-tokens`, `DELETE /user/api-tokens/{id}`, `POST /webauthn/register/begin`, `POST /webauthn/register/finish`, `GET /webauthn/credentials`, `PATCH|DELETE /webauthn/credentials/{id}`. Separately, `/mcp` (no method prefix — the SDK handler dispatches POST/GET itself) is authenticated by a **Bearer API token, not JWT** (see `internal/mcp`). CORS preflight handled at the router level; `setCORSHeaders` reads `CORS_ALLOWED_ORIGIN` (defaults to `*`). Each of these paths must have a matching API Gateway resource/method/CORS-OPTIONS entry in the infra repo (`tf/modules/nutrits/main.tf`) or it 403s in deployed environments — the image and api-token routes are wired there via the `cors_endpoints` map.

## Frontend notes

Vue 3 + Vite, **no router** — `App.vue` toggles between `LoginForm` and the main view based on an auth store that persists the JWT in `localStorage` (`auth_token`, `auth_user`). The api client (`services/api.js`) auto-attaches the token and on 401 redirects to `/login` (even though there's no router; this works because the SPA reloads). Composables (`composables/use*.js`) wrap the API calls for each feature.

When meal submission returns a `job_id`, the UI polls and shows pending state inline — the meal row is appended to the local `meals` array immediately and updated in place when the job completes.

## Infrastructure (lives in sibling repo `../infra`)

All AWS infrastructure is Terraform in a **separate repo** mounted alongside this one. Inside the dockerized dev container it's at `~/repos/infra`; on the host with the worktree layout it's at `../../../infra/trees/main/`. Application code here does not own Terraform — when you change env vars, IAM permissions, API Gateway routes, Lambda config, or the Aurora schema layout, edit the infra repo.

### Layout (`../infra/`)
- `tf/shared/` — single deployment of the shared substrate: VPC + subnets, Aurora Serverless v2 Postgres cluster, bastion EC2 (SSM access), `nutrits-artifacts` S3 bucket (where this repo's CI uploads Lambda zips), CI IAM user, Loki/Grafana access keys, IAM Identity Center.
- `tf/nutrits/{prod,staging}/` — per-environment stacks. Each reads `tf/shared` state via `terraform_remote_state` and instantiates the three modules below. `db_schema` differentiates prod vs staging on the shared Aurora cluster — this is the variable that maps to `DB_SCHEMA` in the running Lambda.
- `tf/modules/nutrits/main.tf` — the application stack: both Lambda functions (`bedrock_processor`, `usda_mcp`), API Gateway REST API + routes + CORS OPTIONS, DynamoDB `jobs` table, IAM roles (RDS access, DynamoDB access, Bedrock invoke, Lambda self-invoke). **The API Gateway routes here must stay in sync with `internal/handlers/router.go`** — if you add a new endpoint, add the matching `aws_api_gateway_resource`/`aws_api_gateway_method` over there.
- `tf/modules/frontend/` — S3 bucket + CloudFront distribution + OAC for the Vue SPA.
- `tf/modules/observability/` — CloudWatch log subscriptions piped through the Loki forwarder Lambda.
- `loki-forwarder/` — Go Lambda that ships CloudWatch logs to Grafana Loki (built with `just loki-release`, published to the same `nutrits-artifacts` bucket).
- `nutrits/dev/` — **the real local dev stack** (separate from the dockerized-claude-code wrapper at `~/repos/nutrits/justfile`). `docker compose up` starts Postgres + a mock Bedrock service + a local HTTP server that runs the Lambda handlers as a normal web server. This is the stack that `BEDROCK_MOCK_URL` in `server/main.go` targets.
- `nutrits/dev/bedrock-mock-adapter.go`, `local-server.go`, `mock-ai-server.go` — keep these aware of any changes to the agent prompt/response contract in `internal/async/processor.go` or the mock will diverge.
- `tf/init_db.sql` — seed schema for the local docker-compose Postgres (the real Aurora is migrated via `cmd/migrate`).
- `scripts/connect-nutritsdb` — opens an SSH tunnel through the bastion so you can reach Aurora from your laptop (database is in private subnets).

### Deploying infra
From `../infra/`:
```bash
just deploy-shared                    # apply tf/shared (rare — only when changing the substrate)
just deploy-nutrits staging           # apply tf/nutrits/staging
just deploy-nutrits prod              # apply tf/nutrits/prod
just login-to-bastion                 # SSM session into the shared host
just connect-nutritsdb start          # tunnel Aurora to localhost via bastion
just loki-release v1.2.3              # build + publish loki forwarder
```
Secrets are pulled from `pass` (passwordstore.org) at apply time — `TF_VAR_jwt_secret`, `TF_VAR_invite_code`, `TF_VAR_usda_api_key`, `TF_VAR_grafana_loki_*`, DB admin password. Don't put these in `.tfvars`.

### Deploying app code
CI is sourcehut (`.build.yml` in this repo): `main` branch → prod, `staging` → staging, anything else short-circuits with `complete-build`. Path-based change detection decides whether to rebuild server (both lambdas) and/or UI; artifacts go to the shared `nutrits-artifacts` S3 bucket (provisioned by `tf/shared`), then `aws lambda update-function-code` and `aws s3 sync` for UI, plus CloudFront invalidation. Functions are named `${PROJECT}-${env}-bedrock-processor` and `${PROJECT}-${env}-usda-nutrition-mcp` — these names are constructed in both `internal/handlers/invoker.go` (for self-invocation) and `tf/modules/nutrits/main.tf` (where they're created), so they must stay in lockstep.

## Reading deployed logs (AWS)

Use the **`botpile`** AWS CLI profile for all AWS access (SSO `AdministratorAccess` in account `<AWS_ACCOUNT_ID>`). It has **no default region**, so pass `--region us-east-1` explicitly or every call errors with "You must specify a region". Everything (Lambda, API Gateway, CloudWatch Logs) lives in **`us-east-1`**.

CloudWatch log groups (per env, `prod`/`staging`):
- `/aws/lambda/nutrits-<env>-bedrock-processor` — the main HTTP handler **and** the async meal-analysis worker (same binary, two invoke shapes). This is where `/analyze-meal`, `/describe-meal-image`, and async `process_meal` log. Each line is structured JSON with a `correlation_id` (matches the frontend's `X-Correlation-ID`).
- `/aws/lambda/nutrits-<env>-usda-nutrition-mcp` and `/aws/lambda/nutrits-<env>-nutrition-mcp` — the nutrition MCP lambdas.
- `/aws/lambda/nutrits-<env>-loki-forwarder` — ships the above to Grafana Loki.
- `/aws/apigateway/nutrits-<env>-api` — API Gateway access/execution logs (useful when a route 403s before reaching the lambda — usually a missing API Gateway resource/CORS-OPTIONS in the infra repo).

Tail/grep example (busybox `date` lacks `-d '2 days ago'`; compute epoch arithmetically):
```bash
aws logs filter-log-events --profile botpile --region us-east-1 \
  --log-group-name /aws/lambda/nutrits-prod-bedrock-processor \
  --start-time $(( ($(date +%s) - 86400*2) * 1000 )) \
  --filter-pattern '?"vision call failed" ?"ERROR"' \
  --query 'events[*].message' --output text
```
The handler logs precise failure reasons (e.g. `"vision call failed"` with the underlying Bedrock error, `"Converse call failed"`, `"BEDROCK_VISION_MODEL_ID not set"`) — grep these before guessing. Note: a Bedrock `AccessDeniedException` citing `aws-marketplace:Subscribe`/`ViewSubscriptions` means **model access for that model id hasn't been enabled in the account** (Bedrock console → Model access), not an app bug; the vision model (`BEDROCK_VISION_MODEL_ID`) and the analysis model (`BEDROCK_MODEL_ID`) are subscribed independently.
