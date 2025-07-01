#!/bin/bash

# Deploy script that retrieves password from pass password manager

# Check if pass is installed
if ! command -v pass &> /dev/null; then
    echo "Error: 'pass' password manager is not installed"
    exit 1
fi

# Set the path to your password in pass
PASS_PATH="aws/nutrits/db-password"

# Export the password as a Terraform variable
export TF_VAR_db_password=$(pass show "$PASS_PATH")

if [ -z "$TF_VAR_db_password" ]; then
    echo "Error: Could not retrieve password from pass"
    exit 1
fi

# Build Lambda function
echo "Building Lambda function..."
(cd ../server && make build)

if [ $? -ne 0 ]; then
    echo "Error: Failed to build Lambda function"
    exit 1
fi

# Run Terraform commands
echo "Initializing Terraform..."
terraform init

echo "Planning deployment..."
terraform plan

echo ""
read -p "Do you want to apply these changes? (yes/no): " confirm

if [ "$confirm" == "yes" ]; then
    terraform apply -auto-approve
else
    echo "Deployment cancelled."
fi