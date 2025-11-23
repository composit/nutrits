# Nutrits Architecture

## Overview

Nutrits is a serverless nutrition tracking application built on AWS. It uses AI (via AWS Bedrock) with access to the USDA nutrition database to analyze meals and provide detailed nutritional information.

## System Architecture

### High-Level Components

```
┌──────────────────────────────────────────────────────────────┐
│                         Client Layer                          │
│                                                                │
│  ┌─────────────────────────────────────────────────────┐     │
│  │         Vue.js SPA (S3 + CloudFront)                │     │
│  │  • User authentication                               │     │
│  │  • Meal input and history display                    │     │
│  │  • Chat interface for meal insights                  │     │
│  └─────────────────────────────────────────────────────┘     │
└──────────────────────────────────────────────────────────────┘
                              │
                              │ HTTPS
                              ▼
┌──────────────────────────────────────────────────────────────┐
│                         API Layer                             │
│                                                                │
│  ┌─────────────────────────────────────────────────────┐     │
│  │              API Gateway (REST)                      │     │
│  │  • Request routing                                   │     │
│  │  • CORS handling                                     │     │
│  │  • Request/response transformation                   │     │
│  └─────────────────────────────────────────────────────┘     │
└──────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌──────────────────────────────────────────────────────────────┐
│                    Application Layer                          │
│                                                                │
│  ┌─────────────────────────────────────────────────────┐     │
│  │         Main Lambda (Go) - server/main.go           │     │
│  │  • User authentication (JWT)                         │     │
│  │  • Request handling and routing                      │     │
│  │  • Meal analysis orchestration                       │     │
│  │  • Database operations                               │     │
│  └────────────┬────────────────────────┬─────────────┘     │
│               │                        │                     │
│               ▼                        ▼                     │
│  ┌────────────────────┐    ┌─────────────────────────┐     │
│  │  Bedrock Agent     │    │  Aurora Serverless      │     │
│  │  (Inline Agent)    │    │  PostgreSQL             │     │
│  │  • Nutrition AI    │    │  • User accounts        │     │
│  │  • USDA MCP Tools  │    │  • Meal records         │     │
│  └────────┬───────────┘    │  • Nutrition data       │     │
│           │                 └─────────────────────────┘     │
│           ▼                                                  │
│  ┌─────────────────────────────────────────────────────┐   │
│  │    USDA MCP Lambda (Go) - cmd/usda-mcp/main.go     │   │
│  │  • USDA API integration                              │   │
│  │  • Food search                                       │   │
│  │  • Nutrition data retrieval                          │   │
│  └────────────────────┬────────────────────────────────┘   │
│                       │                                      │
└───────────────────────┼──────────────────────────────────────┘
                        │
                        ▼
              ┌──────────────────┐
              │   USDA FDC API   │
              │  (External)      │
              └──────────────────┘
```

## Data Flow

### 1. Meal Analysis Flow

```
User submits meal → Frontend → API Gateway → Main Lambda
                                                  │
                                                  ├─→ Validate JWT
                                                  │
                                                  ├─→ Invoke Bedrock Agent
                                                  │      │
                                                  │      ├─→ Agent analyzes meal
                                                  │      │
                                                  │      └─→ Calls USDA MCP Lambda
                                                  │             │
                                                  │             ├─→ Search USDA API
                                                  │             │
                                                  │             └─→ Get nutrition details
                                                  │
                                                  ├─→ Store in Aurora
                                                  │
                                                  └─→ Return results
```

### 2. Authentication Flow

```
User login → Frontend → API Gateway → Main Lambda
                                          │
                                          ├─→ Validate credentials
                                          │
                                          ├─→ Query Aurora
                                          │
                                          ├─→ Verify password (bcrypt)
                                          │
                                          └─→ Generate JWT
                                                 │
                                                 └─→ Return token
```

### 3. Meal History Chat Flow

```
User question → Frontend → API Gateway → Main Lambda
                                             │
                                             ├─→ Validate JWT
                                             │
                                             ├─→ Fetch meal history from Aurora
                                             │
                                             ├─→ Format data for AI
                                             │
                                             ├─→ Invoke Bedrock Agent
                                             │      │
                                             │      └─→ Generate insights
                                             │
                                             └─→ Return analysis
```

## Components Deep Dive

### Frontend (ui/)

**Technology**: Vue.js 3 + Vite

**Key Files**:
- `src/App.vue`: Main application component, routing, auth state
- `src/components/LoginForm.vue`: User login interface
- `src/components/MealForm.vue`: Meal input and analysis display
- `src/components/MealHistory.vue`: Historical meal display
- `src/components/MealHistoryChat.vue`: AI-powered chat interface for meal insights
- `src/components/WeeklyDashboard.vue`: Weekly nutrition summary and visualizations
- `src/services/api.js`: API client with interceptors

**Responsibilities**:
- User interface rendering
- Client-side state management
- API communication
- Token management

### Main Lambda (server/main.go)

**Technology**: Go 1.24, AWS Lambda

**Key Structures**:
- `Handler`: Main handler struct with AWS client dependencies
- `MealRequest`, `MealAnalysis`: Request/response models
- `User`, `AuthResponse`: Authentication models

**Key Functions**:
- `handleRequest()`: Route requests to appropriate handlers
- `withAuth()`: JWT middleware
- `analyzeMeal()`: Meal analysis orchestration
- `invokeNutritionAgent()`: Bedrock inline agent invocation
- `getMealHistory()`: Retrieve user's meal history
- `chatMealHistory()`: AI-powered meal insights

**Responsibilities**:
- Request routing
- Authentication and authorization
- Database operations
- Bedrock agent orchestration
- Response formatting

### USDA MCP Lambda (server/cmd/usda-mcp/main.go)

**Technology**: Go 1.24, AWS Lambda

**Purpose**: Bridges Bedrock agents to USDA Food Data Central API

**Key Functions**:
- `searchFoods()`: Search USDA database by keyword
- `getFoodDetails()`: Get detailed nutrition info by FDC ID
- `handleRequest()`: Process Bedrock agent tool calls

**API Integration**:
- Endpoint: `https://api.nal.usda.gov/fdc/v1`
- Authentication: API key
- Rate limiting: Handled by USDA

### Database Schema (tf/init_db.sql)

**Users Table**:
```sql
users (
  id SERIAL PRIMARY KEY,
  email VARCHAR(255) UNIQUE NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  first_name VARCHAR(100),
  last_name VARCHAR(100),
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
)
```

**Meals Table**:
```sql
meals (
  id SERIAL PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  correlation_id VARCHAR(36) NOT NULL,
  description TEXT NOT NULL,
  analysis TEXT NOT NULL,

  -- Macronutrients
  calories DECIMAL(10,2),
  protein_g DECIMAL(10,2),
  carbohydrates_g DECIMAL(10,2),
  fat_g DECIMAL(10,2),
  fiber_g DECIMAL(10,2),
  sugar_g DECIMAL(10,2),
  saturated_fat_g DECIMAL(10,2),

  -- Micronutrients
  sodium_mg DECIMAL(10,2),
  cholesterol_mg DECIMAL(10,2),
  vitamin_a_mcg DECIMAL(10,2),
  vitamin_c_mg DECIMAL(10,2),
  vitamin_d_mcg DECIMAL(10,2),
  calcium_mg DECIMAL(10,2),
  iron_mg DECIMAL(10,2),
  potassium_mg DECIMAL(10,2),

  eaten_at TIMESTAMP NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
)
```

## Infrastructure (Terraform)

### Key Resources

**Networking** (`networking.tf`):
- VPC with public/private subnets
- NAT Gateway for Lambda egress
- Security groups

**Database** (`aurora.tf`):
- Aurora Serverless v2 PostgreSQL
- Private subnet placement
- Automatic backups
- Secrets Manager integration

**Lambda Functions** (`lambda.tf`):
- Main application Lambda
- USDA MCP Lambda
- VPC configuration for Aurora access
- IAM roles and policies

**API Gateway** (`api_gateway.tf`):
- REST API endpoints
- CORS configuration
- Request/response transformations
- Throttling and caching

**Frontend** (`frontend.tf`):
- S3 bucket for static hosting
- CloudFront distribution
- Origin Access Control
- SSL/TLS certificates

**Logging** (`logging.tf`, `loki_forwarder.tf`):
- CloudWatch Logs
- Loki forwarder Lambda
- Log group subscriptions

## Security Architecture

### Authentication

- **JWT Tokens**: HS256 signing, 24-hour expiration
- **Password Storage**: bcrypt hashing (cost 10)
- **Token Transmission**: Bearer token in Authorization header

### Network Security

- **VPC Isolation**: Lambda and Aurora in private subnets
- **Security Groups**: Least-privilege access rules
- **NAT Gateway**: Controlled egress for Lambda

### Data Security

- **Encryption in Transit**: HTTPS/TLS everywhere
- **Encryption at Rest**: Aurora encryption enabled
- **Secrets Management**: AWS Secrets Manager for credentials
- **CORS**: Restricted to frontend domain

### IAM Security

- **Least Privilege**: Minimal permissions per Lambda
- **Service Roles**: Dedicated roles for each service
- **Resource Policies**: Explicit allow/deny rules

## Monitoring and Observability

### Logging

- **CloudWatch Logs**: All Lambda logs
- **Structured Logging**: JSON format with slog
- **Correlation IDs**: Request tracing across services
- **Log Levels**: Info, Warn, Error

### Metrics

- **Lambda Metrics**: Duration, errors, throttles
- **API Gateway Metrics**: Request count, latency, errors
- **Custom Metrics**: Business metrics (meals analyzed, users)

### Tracing

- **Bedrock Agent Traces**: Enabled for agent debugging
- **Correlation IDs**: Request flow tracking
- **User Context**: User ID in all logs

## Scalability

### Auto-Scaling

- **Lambda**: Automatic scaling (up to 1000 concurrent)
- **Aurora Serverless**: Auto-scales ACUs based on load
- **API Gateway**: Fully managed scaling
- **CloudFront**: Global CDN with automatic scaling

### Performance Optimizations

- **Connection Pooling**: Reused DB connections in Lambda
- **Lambda Warm Starts**: Initialization outside handler
- **CloudFront Caching**: Static asset caching
- **API Throttling**: Protect backend from overload

## Cost Optimization

- **Aurora Serverless**: Pay for ACUs used
- **Lambda**: Pay per request and duration
- **S3**: Lifecycle policies for old objects
- **CloudFront**: Caching reduces origin requests

## Development Workflow

### Local Development

1. **Frontend**: `npm run dev` (Vite dev server)
2. **Backend**: Local testing with mocks
3. **Database**: Local PostgreSQL or Aurora via tunnel

### Testing

1. **Unit Tests**: Go tests in `main_test.go`
2. **Integration Tests**: Test with real AWS services
3. **Frontend Tests**: Vue component tests (if configured)

### Deployment

1. **Build**: `make -f Makefile.mattignore build`
2. **Test**: `make -f Makefile.mattignore test`
3. **Deploy**: `make -f Makefile.mattignore deploy`

### CI/CD (Future)

- GitHub Actions or similar
- Automated testing on PR
- Automated deployment on merge
- Infrastructure validation

## Future Improvements

### Technical Debt

- Refactor large `main.go` into separate packages
- Add more comprehensive tests
- Implement database migrations
- Add request validation middleware

### Features

- User preferences and goals
- Meal recommendations
- Photo upload and analysis
- Export data to CSV/PDF
- Mobile app

### Infrastructure

- Multi-region deployment
- Blue/Green deployments
- Database read replicas
- Enhanced monitoring

## Troubleshooting

### Common Issues

1. **Lambda Timeout**: Check VPC NAT Gateway and security groups
2. **Database Connection**: Verify secrets and security group rules
3. **Bedrock Errors**: Check IAM permissions and model availability
4. **CORS Issues**: Verify API Gateway CORS configuration

### Debug Strategies

1. **Enable Verbose Logging**: Set log level to DEBUG
2. **Check CloudWatch Logs**: Review Lambda logs
3. **Trace Requests**: Follow correlation IDs
4. **Test Components**: Isolate and test individual services
