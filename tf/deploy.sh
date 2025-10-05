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

# Export the passwords as Terraform variables
export TF_VAR_db_password=$(pass show "$DB_PASS_PATH")
export TF_VAR_jwt_secret=$(pass show "$JWT_SECRET_PATH")
export TF_VAR_usda_api_key=$(pass show "$USDA_API_KEY_PATH")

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
