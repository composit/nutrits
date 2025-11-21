# Nutrits

A nutrition tracking application powered by AI. Track your meals, get detailed nutritional analysis, and gain insights into your eating habits using AWS Bedrock AI with USDA nutrition data.

## Features

- **AI-Powered Meal Analysis**: Describe your meals in natural language and get detailed nutritional breakdowns
- **USDA Database Integration**: Accurate nutrition data from the USDA Food Data Central database
- **Meal History Tracking**: View and analyze your past meals
- **Chat with Your Data**: Ask questions about your meal history and get AI-powered insights
- **Serverless Architecture**: Built on AWS Lambda, API Gateway, and Aurora Serverless
- **Modern Frontend**: Vue.js 3 with Vite for fast, responsive user experience

## Architecture

```
┌─────────────┐
│   Vue.js    │  Frontend (S3 + CloudFront)
│   Frontend  │
└──────┬──────┘
       │
       ▼
┌─────────────┐
│ API Gateway │  REST API
└──────┬──────┘
       │
       ▼
┌─────────────┐
│   Lambda    │  Main Application Logic
│  (Go 1.24)  │
└──────┬──────┘
       │
       ├──────────────┐
       │              │
       ▼              ▼
┌─────────────┐  ┌─────────────┐
│   Bedrock   │  │   Aurora    │
│  Agent w/   │  │  Serverless │
│  MCP Tools  │  │  PostgreSQL │
└──────┬──────┘  └─────────────┘
       │
       ▼
┌─────────────┐
│  USDA MCP   │  MCP Bridge Lambda
│   Lambda    │  (Go 1.24)
└─────────────┘
```

## Project Structure

```
.
├── server/              # Go backend Lambda functions
│   ├── main.go         # Main application Lambda
│   ├── main_test.go    # Tests
│   ├── cmd/
│   │   ├── usda-mcp/   # USDA MCP bridge Lambda
│   │   └── hash-password/  # Password hashing utility
│   └── Makefile        # Build and deployment tasks
├── ui/                 # Vue.js frontend
│   ├── src/            # Source files
│   └── package.json    # Dependencies and scripts
├── tf/                 # Terraform infrastructure
│   ├── main.tf         # Main configuration
│   ├── lambda.tf       # Lambda resources
│   ├── aurora.tf       # Database configuration
│   ├── api_gateway.tf  # API Gateway setup
│   └── ...
└── README.md           # This file
```

## Prerequisites

- **Go**: 1.24+ (for backend development)
- **Node.js**: 18+ (for frontend development)
- **Terraform**: 1.5+ (for infrastructure deployment)
- **AWS CLI**: 2.x configured with appropriate credentials
- **USDA API Key**: Get one from [USDA Food Data Central](https://fdc.nal.usda.gov/api-key-signup.html)

## Quick Start

### 1. Clone the Repository

```bash
git clone <repository-url>
cd nutrits
```

### 2. Set Up Infrastructure

```bash
cd tf
cp terraform.tfvars.example terraform.tfvars
# Edit terraform.tfvars with your settings
terraform init
terraform plan
terraform apply
```

### 3. Build and Deploy Backend

```bash
cd ../server
make build
make deploy
```

### 4. Build and Deploy Frontend

```bash
cd ../ui
npm install
npm run build
# Deploy using the script or manually sync to S3
```

### 5. Access the Database

The Aurora database is in a private subnet and must be accessed through the bastion host.

**Quick connection:**
```bash
cd tf
./db-connect.sh
```

**Manual connection:**
See [DATABASE_ACCESS.md](DATABASE_ACCESS.md) for detailed instructions on connecting to the database via the bastion host.

## Development

### Backend Development

```bash
cd server

# Install dependencies
go mod download

# Run tests
go test -v ./...

# Build
make build

# Build specific Lambda
cd cmd/usda-mcp && go build
```

### Frontend Development

```bash
cd ui

# Install dependencies
npm install

# Run development server
npm run dev

# Build for production
npm run build

# Lint code
npm run lint
```

### Environment Variables

#### Backend (Lambda)

Required environment variables are managed through Terraform and AWS Secrets Manager:

- `DB_HOST`: Aurora database endpoint
- `DB_PORT`: Database port (usually 5432)
- `DB_USER`: Database username
- `DB_NAME`: Database name
- `DB_SECRET_ARN`: ARN of the secret containing database password
- `BEDROCK_MODEL_ID`: Bedrock model ID (e.g., us.anthropic.claude-sonnet-4-5-20250929-v1:0)
- `JWT_SECRET`: Secret for JWT token signing
- `AWS_REGION`: AWS region
- `AWS_ACCOUNT_ID`: AWS account ID
- `PROJECT_NAME`: Project name for resource naming
- `USDA_API_KEY`: USDA Food Data Central API key
- `AGENT_INSTRUCTION`: (Optional) Custom instruction for Bedrock agent

#### Frontend

Create a `.env` file in the `ui/` directory:

```bash
VITE_API_URL=https://your-api-gateway-url.amazonaws.com/prod
```

## Testing

### Backend Tests

```bash
cd server
go test -v ./...
```

### Frontend Tests

```bash
cd ui
npm run test  # (if tests are configured)
```

## Deployment

### Automated Deployment

Use the Terraform deployment script:

```bash
cd tf
./deploy.sh
```

### Manual Deployment

1. **Backend**: Build and upload Lambda functions
2. **Frontend**: Build and sync to S3
3. **Database**: Run migrations if needed

## Common Tasks

See `Makefile.mattignore` for project-specific commands:

```bash
# Run tests
make -f Makefile.mattignore test

# Build all components
make -f Makefile.mattignore build

# Deploy to AWS
make -f Makefile.mattignore deploy

# Clean build artifacts
make -f Makefile.mattignore clean
```

## API Documentation

### Endpoints

- `POST /register` - User registration (currently disabled)
- `POST /login` - User authentication
- `POST /analyze-meal` - Analyze a meal's nutrition (requires auth)
- `GET /meals` - Get meal history (requires auth)
- `POST /chat-meals` - Chat with your meal history (requires auth)

### Authentication

All protected endpoints require a JWT token in the Authorization header:

```
Authorization: Bearer <token>
```

## Monitoring and Logging

Logs are sent to AWS CloudWatch and forwarded to Grafana Loki for analysis.

```bash
# View logs (using the nutrits-logs AWS profile)
aws logs tail /aws/lambda/nutrits-main --profile nutrits-logs --follow
```

## Security

- All data in transit is encrypted via HTTPS
- Database credentials stored in AWS Secrets Manager
- JWT-based authentication
- CORS configured for frontend domain only
- S3 bucket access controlled via CloudFront OAC
- Database in private VPC subnets

## Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## Code Quality

- Use `gofumpt` for Go code formatting
- Use `golangci-lint` for Go linting
- Use `eslint` for JavaScript/Vue linting
- Write tests for new features
- Keep functions small and focused

## Troubleshooting

### Database Connection Issues

Check:
1. Security group allows Lambda access
2. Database secret is correctly configured
3. VPC configuration allows outbound connections

### Bedrock Agent Issues

Check:
1. Model ID is correct and available in your region
2. IAM role has bedrock:InvokeModel permission
3. USDA MCP Lambda is deployed and accessible

### Frontend Deployment Issues

Check:
1. S3 bucket policy allows CloudFront access
2. CloudFront invalidation completed
3. API Gateway URL is correct in environment variables

## License

[Your License Here]

## Support

For issues and questions, please use the GitHub issue tracker.

## Acknowledgments

- [AWS Bedrock](https://aws.amazon.com/bedrock/) for AI capabilities
- [USDA Food Data Central](https://fdc.nal.usda.gov/) for nutrition data
- [Vue.js](https://vuejs.org/) for the frontend framework
- [Terraform](https://www.terraform.io/) for infrastructure as code
