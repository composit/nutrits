#!/usr/bin/env bash

# Deploy script that retrieves password from pass password manager

# Check if pass is installed
if ! command -v pass &> /dev/null; then
    echo "Error: 'pass' password manager is not installed"
    exit 1
fi

# Set the paths to your passwords in pass
DB_PASS_PATH="aws/nutrits/db-password"
JWT_SECRET_PATH="aws/nutrits/jwt-secret"
USDA_API_KEY_PATH="api.data.gov/api-key"
GRAFANA_LOKI_USERNAME_PATH="grafana/nutrits/loki/username"
GRAFANA_LOKI_API_KEY_PATH="grafana/nutrits/loki/api-key"
INVITE_CODE_PATH="nutrits/invite-code"

# Export the passwords as Terraform variables
export TF_VAR_db_password=$(pass show "$DB_PASS_PATH")
export TF_VAR_jwt_secret=$(pass show "$JWT_SECRET_PATH")
export TF_VAR_usda_api_key=$(pass show "$USDA_API_KEY_PATH")
export TF_VAR_grafana_loki_username=$(pass show "$GRAFANA_LOKI_USERNAME_PATH")
export TF_VAR_grafana_loki_api_key=$(pass show "$GRAFANA_LOKI_API_KEY_PATH")
export TF_VAR_invite_code=$(pass show "$INVITE_CODE_PATH")

if [ -z "$TF_VAR_db_password" ]; then
    echo "Error: Could not retrieve database password from pass"
    exit 1
fi

if [ -z "$TF_VAR_jwt_secret" ]; then
    echo "Error: Could not retrieve JWT secret from pass"
    exit 1
fi

if [ -z "$TF_VAR_usda_api_key" ]; then
    echo "Error: Could not retrieve USDA API key from pass"
    exit 1
fi

if [ -z "$TF_VAR_grafana_loki_username" ]; then
    echo "Error: Could not retrieve Grafana Loki username from pass"
    exit 1
fi

if [ -z "$TF_VAR_grafana_loki_api_key" ]; then
    echo "Error: Could not retrieve Grafana Loki API key from pass"
    exit 1
fi

if [ -z "$TF_VAR_invite_code" ]; then
    echo "Error: Could not retrieve invite code from pass"
    exit 1
fi

# Build Lambda function
echo "Building Lambda function..."
(cd ../server && make build)

if [ $? -ne 0 ]; then
    echo "Error: Failed to build Lambda function"
    exit 1
fi

# Copy the built function to the terraform directory
if [ ! -f "../server/function.zip" ]; then
    echo "Error: function.zip not found in server directory"
    exit 1
fi
cp ../server/function.zip ./lambda_function.zip

# Build Loki forwarder Lambda
echo "Building Loki forwarder Lambda..."
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o bootstrap loki_forwarder.go

if [ $? -ne 0 ]; then
    echo "Error: Failed to build Loki forwarder Lambda"
    exit 1
fi

if [ ! -f "bootstrap" ]; then
    echo "Error: bootstrap binary not found"
    exit 1
fi

zip -j loki_forwarder.zip bootstrap

if [ $? -ne 0 ]; then
    echo "Error: Failed to create loki_forwarder.zip"
    exit 1
fi

rm bootstrap

# Build USDA MCP Lambda function
echo "Building USDA MCP Lambda function..."
(cd ../server/cmd/usda-mcp && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o bootstrap main.go)

if [ $? -ne 0 ]; then
    echo "Error: Failed to build USDA MCP Lambda function"
    exit 1
fi

if [ ! -f "../server/cmd/usda-mcp/bootstrap" ]; then
    echo "Error: bootstrap binary not found"
    exit 1
fi

zip -j usda_mcp_function.zip ../server/cmd/usda-mcp/bootstrap

if [ $? -ne 0 ]; then
    echo "Error: Failed to create usda_mcp_function.zip"
    exit 1
fi

echo "USDA MCP Lambda function built successfully"

# Run Terraform commands
echo "Initializing Terraform..."
aws-vault exec admin -- terraform init

echo "Planning deployment..."
aws-vault exec admin -- terraform plan

echo ""
read -p "Do you want to apply these changes? (yes/no): " confirm

if [ "$confirm" == "yes" ]; then
    aws-vault exec admin -- terraform apply -auto-approve
else
    echo "Deployment cancelled."
fi
