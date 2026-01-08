#!/usr/bin/env bash

# Consolidated deploy script for NutriTS
# Uses git tags to track deployments and detect changes
# Supports multiple environments (prod, staging)

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# Environment selection (default to prod for backward compatibility)
ENVIRONMENT="${1:-prod}"

if [[ "$ENVIRONMENT" != "prod" && "$ENVIRONMENT" != "staging" ]]; then
    echo -e "${RED}Error: Invalid environment '$ENVIRONMENT'${NC}"
    echo "Usage: $0 [prod|staging]"
    exit 1
fi

echo -e "${BLUE}Environment: ${GREEN}$ENVIRONMENT${NC}"
echo ""

# Git tag names for tracking deployments (environment-specific)
# 4-component approach: Lambdas, Terraform, UI, Migrations
LAMBDA_TAG="deployed-lambdas-${ENVIRONMENT}"
TERRAFORM_TAG="deployed-terraform-${ENVIRONMENT}"
UI_TAG="deployed-ui-${ENVIRONMENT}"
MIGRATIONS_TAG="deployed-migrations-${ENVIRONMENT}"

# Pass paths for secrets (shared across environments)
DB_PASS_PATH="aws/nutrits/db-password"
USDA_API_KEY_PATH="api.data.gov/api-key"
GRAFANA_LOKI_URL_PATH="grafana/nutrits/loki/url"
GRAFANA_LOKI_USERNAME_PATH="grafana/nutrits/loki/username"
GRAFANA_LOKI_API_KEY_PATH="grafana/nutrits/loki/api-key"

# Environment-specific secret paths
if [ "$ENVIRONMENT" == "staging" ]; then
    JWT_SECRET_PATH="nutrits/staging/jwt-secret"
    INVITE_CODE_PATH="nutrits/staging/invite-code"
else
    JWT_SECRET_PATH="nutrits/prod/jwt-secret"
    INVITE_CODE_PATH="nutrits/prod/invite-code"
fi

# --- Helper Functions ---

print_header() {
    echo ""
    echo -e "${BLUE}═══════════════════════════════════════════════════════════${NC}"
    echo -e "${BLUE}  $1${NC}"
    echo -e "${BLUE}═══════════════════════════════════════════════════════════${NC}"
    echo ""
}

check_prerequisites() {
    if ! command -v pass &> /dev/null; then
        echo -e "${RED}Error: 'pass' password manager is not installed${NC}"
        exit 1
    fi

    if ! command -v aws-vault &> /dev/null; then
        echo -e "${RED}Error: 'aws-vault' is not installed${NC}"
        exit 1
    fi

    if ! command -v terraform &> /dev/null; then
        echo -e "${RED}Error: 'terraform' is not installed${NC}"
        exit 1
    fi

    if ! git rev-parse --is-inside-work-tree &> /dev/null; then
        echo -e "${RED}Error: Not inside a git repository${NC}"
        exit 1
    fi
}

load_secrets() {
    echo -e "${YELLOW}Loading secrets from pass for $ENVIRONMENT...${NC}"

    export TF_VAR_db_password=$(pass show "$DB_PASS_PATH")
    export TF_VAR_jwt_secret=$(pass show "$JWT_SECRET_PATH")
    export TF_VAR_usda_api_key=$(pass show "$USDA_API_KEY_PATH")
    export TF_VAR_grafana_loki_url=$(pass show "$GRAFANA_LOKI_URL_PATH")
    export TF_VAR_grafana_loki_username=$(pass show "$GRAFANA_LOKI_USERNAME_PATH")
    export TF_VAR_grafana_loki_api_key=$(pass show "$GRAFANA_LOKI_API_KEY_PATH")
    export TF_VAR_invite_code=$(pass show "$INVITE_CODE_PATH")

    local missing=""
    [ -z "$TF_VAR_db_password" ] && missing="$missing db_password"
    [ -z "$TF_VAR_jwt_secret" ] && missing="$missing jwt_secret"
    [ -z "$TF_VAR_usda_api_key" ] && missing="$missing usda_api_key"
    [ -z "$TF_VAR_grafana_loki_url" ] && missing="$missing grafana_loki_url"
    [ -z "$TF_VAR_grafana_loki_username" ] && missing="$missing grafana_loki_username"
    [ -z "$TF_VAR_grafana_loki_api_key" ] && missing="$missing grafana_loki_api_key"
    [ -z "$TF_VAR_invite_code" ] && missing="$missing invite_code"

    if [ -n "$missing" ]; then
        echo -e "${RED}Error: Could not retrieve secrets from pass:${missing}${NC}"
        exit 1
    fi

    echo -e "${GREEN}Secrets loaded successfully${NC}"
}

# Check if there are changes between a tag and HEAD for given paths
has_changes() {
    local tag="$1"
    shift
    local paths=("$@")

    # If tag doesn't exist, there are changes
    if ! git rev-parse "$tag" &> /dev/null; then
        return 0
    fi

    # Check if any files changed in the specified paths
    if git diff --quiet "$tag"..HEAD -- "${paths[@]}" 2>/dev/null; then
        return 1  # No changes
    else
        return 0  # Has changes
    fi
}

show_changes() {
    local tag="$1"
    shift
    local paths=("$@")

    if git rev-parse "$tag" &> /dev/null; then
        echo -e "${YELLOW}Changes since last deployment:${NC}"
        git diff --stat "$tag"..HEAD -- "${paths[@]}" 2>/dev/null || true
    else
        echo -e "${YELLOW}No previous deployment tag found. Will deploy all.${NC}"
    fi
}

update_tag() {
    local tag="$1"
    git tag -f "$tag" HEAD
    echo -e "${GREEN}Updated deployment tag: $tag${NC}"
}

# --- Infrastructure Deployment ---

build_lambda_functions() {
    echo -e "${YELLOW}Building main Lambda function...${NC}"
    make server-build

    if [ ! -f "server/function.zip" ]; then
        echo -e "${RED}Error: function.zip not found in server directory${NC}"
        exit 1
    fi
    cp server/function.zip tf/lambda_function.zip
    echo -e "${GREEN}Main Lambda function built${NC}"

    echo -e "${YELLOW}Building Loki forwarder Lambda...${NC}"
    (cd tf && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o bootstrap loki_forwarder.go)

    if [ ! -f "tf/bootstrap" ]; then
        echo -e "${RED}Error: Loki forwarder bootstrap binary not found${NC}"
        exit 1
    fi
    (cd tf && zip -j loki_forwarder.zip bootstrap && rm bootstrap)
    echo -e "${GREEN}Loki forwarder Lambda built${NC}"

    echo -e "${YELLOW}Building USDA MCP Lambda function...${NC}"
    make mcp-build

    if [ ! -f "server/usda-mcp-function.zip" ]; then
        echo -e "${RED}Error: usda-mcp-function.zip not found${NC}"
        exit 1
    fi
    cp server/usda-mcp-function.zip tf/usda_mcp_function.zip
    echo -e "${GREEN}USDA MCP Lambda built${NC}"
}

# Full deployment: rebuild all Lambdas + Terraform apply
deploy_lambdas_and_terraform() {
    print_header "Deploying Lambdas + Terraform - $ENVIRONMENT"

    load_secrets
    build_lambda_functions

    cd "$SCRIPT_DIR/tf"

    echo -e "${YELLOW}Initializing Terraform...${NC}"
    aws-vault exec admin -- terraform init

    echo -e "${YELLOW}Selecting/creating workspace: $ENVIRONMENT${NC}"
    aws-vault exec admin -- terraform workspace select "$ENVIRONMENT" 2>/dev/null || \
        aws-vault exec admin -- terraform workspace new "$ENVIRONMENT"

    echo -e "${YELLOW}Planning deployment with ${ENVIRONMENT}.tfvars...${NC}"
    aws-vault exec admin -- terraform plan -var-file="${ENVIRONMENT}.tfvars"

    echo ""
    read -p "Do you want to apply these changes? (yes/no): " confirm

    if [ "$confirm" == "yes" ]; then
        aws-vault exec admin -- terraform apply -var-file="${ENVIRONMENT}.tfvars" -auto-approve
        cd "$SCRIPT_DIR"
        update_tag "$LAMBDA_TAG"
        update_tag "$TERRAFORM_TAG"
        echo -e "${GREEN}Lambdas + Terraform deployment completed for $ENVIRONMENT${NC}"
        return 0
    else
        echo -e "${YELLOW}Deployment cancelled${NC}"
        cd "$SCRIPT_DIR"
        return 1
    fi
}

# Fast deployment: skip Lambda builds, only Terraform apply
# Use when only .tf files changed (IAM, API Gateway config, etc.)
deploy_terraform_only() {
    print_header "Deploying Terraform Only (No Lambda Rebuild) - $ENVIRONMENT"

    echo -e "${GREEN}Skipping Lambda builds - only Terraform files changed${NC}"
    echo ""

    load_secrets

    cd "$SCRIPT_DIR/tf"

    echo -e "${YELLOW}Initializing Terraform...${NC}"
    aws-vault exec admin -- terraform init

    echo -e "${YELLOW}Selecting/creating workspace: $ENVIRONMENT${NC}"
    aws-vault exec admin -- terraform workspace select "$ENVIRONMENT" 2>/dev/null || \
        aws-vault exec admin -- terraform workspace new "$ENVIRONMENT"

    echo -e "${YELLOW}Planning deployment with ${ENVIRONMENT}.tfvars...${NC}"
    aws-vault exec admin -- terraform plan -var-file="${ENVIRONMENT}.tfvars"

    echo ""
    read -p "Do you want to apply these changes? (yes/no): " confirm

    if [ "$confirm" == "yes" ]; then
        aws-vault exec admin -- terraform apply -var-file="${ENVIRONMENT}.tfvars" -auto-approve
        cd "$SCRIPT_DIR"
        update_tag "$TERRAFORM_TAG"
        echo -e "${GREEN}Terraform deployment completed for $ENVIRONMENT (Lambdas unchanged)${NC}"
        return 0
    else
        echo -e "${YELLOW}Deployment cancelled${NC}"
        cd "$SCRIPT_DIR"
        return 1
    fi
}

# --- UI Deployment ---

deploy_ui() {
    print_header "Deploying UI - $ENVIRONMENT"

    cd "$SCRIPT_DIR/tf"

    # Initialize and select the correct workspace
    echo -e "${YELLOW}Initializing Terraform and selecting workspace...${NC}"
    if ! aws-vault exec admin -- terraform init -input=false > /dev/null 2>&1; then
        echo -e "${RED}Error: Terraform init failed${NC}"
        aws-vault exec admin -- terraform init -input=false
        exit 1
    fi

    if ! aws-vault exec admin -- terraform workspace select "$ENVIRONMENT" 2>/dev/null; then
        echo -e "${RED}Error: Workspace '$ENVIRONMENT' not found. Deploy infrastructure first.${NC}"
        exit 1
    fi

    echo -e "${YELLOW}Reading Terraform outputs...${NC}"
    S3_BUCKET=$(aws-vault exec admin -- terraform output -raw s3_bucket_name 2>&1) || {
        echo -e "${RED}Error getting s3_bucket_name: $S3_BUCKET${NC}"
        S3_BUCKET=""
    }
    CLOUDFRONT_ID=$(aws-vault exec admin -- terraform output -raw cloudfront_distribution_id 2>&1) || {
        echo -e "${RED}Error getting cloudfront_distribution_id: $CLOUDFRONT_ID${NC}"
        CLOUDFRONT_ID=""
    }
    API_URL=$(aws-vault exec admin -- terraform output -raw api_gateway_url 2>&1) || {
        echo -e "${RED}Error getting api_gateway_url: $API_URL${NC}"
        API_URL=""
    }

    if [ -z "$S3_BUCKET" ] || [ -z "$CLOUDFRONT_ID" ] || [ -z "$API_URL" ]; then
        echo -e "${RED}Error: Could not get deployment info from Terraform outputs${NC}"
        echo "S3_BUCKET=$S3_BUCKET"
        echo "CLOUDFRONT_ID=$CLOUDFRONT_ID"
        echo "API_URL=$API_URL"
        echo "Make sure infrastructure is deployed first"
        exit 1
    fi

    echo -e "${GREEN}S3 Bucket: $S3_BUCKET${NC}"
    echo -e "${GREEN}CloudFront ID: $CLOUDFRONT_ID${NC}"
    echo -e "${GREEN}API URL: $API_URL${NC}"

    cd "$SCRIPT_DIR/ui"

    export VITE_API_URL="$API_URL"

    echo -e "${YELLOW}Installing dependencies...${NC}"
    npm install

    echo -e "${YELLOW}Building application...${NC}"
    npm run build

    if [ ! -d "dist" ]; then
        echo -e "${RED}Error: Build failed. dist directory not found.${NC}"
        exit 1
    fi

    echo -e "${YELLOW}Uploading to S3...${NC}"
    aws-vault exec admin -- aws s3 sync dist/ "s3://$S3_BUCKET" --delete --cache-control "max-age=31536000" --exclude "*.html"
    aws-vault exec admin -- aws s3 sync dist/ "s3://$S3_BUCKET" --delete --cache-control "max-age=0, no-cache, no-store, must-revalidate" --include "*.html"

    echo -e "${YELLOW}Creating CloudFront invalidation...${NC}"
    INVALIDATION_ID=$(aws-vault exec admin -- aws cloudfront create-invalidation \
        --distribution-id "$CLOUDFRONT_ID" \
        --paths "/*" \
        --query 'Invalidation.Id' \
        --output text)

    cd "$SCRIPT_DIR"
    update_tag "$UI_TAG"

    WEBSITE_URL=$(cd tf && aws-vault exec admin -- terraform output -raw website_url 2>/dev/null || echo "https://$CLOUDFRONT_ID.cloudfront.net")

    echo ""
    echo -e "${GREEN}UI deployment completed${NC}"
    echo -e "  Website URL: ${GREEN}$WEBSITE_URL${NC}"
    echo -e "  CloudFront invalidation: ${GREEN}$INVALIDATION_ID${NC}"
    echo -e "${YELLOW}Note: CloudFront invalidation may take 5-15 minutes${NC}"
}

# --- Main ---

print_header "NutriTS Deployment - $ENVIRONMENT"

check_prerequisites

# Paths to check for changes (4-component approach)
# Lambda code: server/ (excluding migrations) and loki_forwarder.go
LAMBDA_PATHS=("server/" "tf/loki_forwarder.go" ":!server/migrations/")
# Terraform: all .tf files
TERRAFORM_PATHS=("tf/*.tf")
# UI: frontend code
UI_PATHS=("ui/")
# Migrations: SQL migration files
MIGRATIONS_PATHS=("server/migrations/")

# Detect what has changed
lambdas_changed=false
terraform_changed=false
ui_changed=false
migrations_changed=false

if has_changes "$LAMBDA_TAG" "${LAMBDA_PATHS[@]}"; then
    lambdas_changed=true
fi

if has_changes "$TERRAFORM_TAG" "${TERRAFORM_PATHS[@]}"; then
    terraform_changed=true
fi

if has_changes "$UI_TAG" "${UI_PATHS[@]}"; then
    ui_changed=true
fi

if has_changes "$MIGRATIONS_TAG" "${MIGRATIONS_PATHS[@]}"; then
    migrations_changed=true
fi

# Show status
echo -e "${BLUE}Deployment Status:${NC}"
echo ""

if $migrations_changed; then
    echo -e "  Migrations: ${RED}PENDING - Run before deploying!${NC}"
    show_changes "$MIGRATIONS_TAG" "${MIGRATIONS_PATHS[@]}"
else
    echo -e "  Migrations: ${GREEN}No changes${NC}"
fi

echo ""

if $lambdas_changed; then
    echo -e "  Lambdas: ${YELLOW}Changes detected${NC}"
    show_changes "$LAMBDA_TAG" "${LAMBDA_PATHS[@]}"
else
    echo -e "  Lambdas: ${GREEN}No changes${NC}"
fi

echo ""

if $terraform_changed; then
    echo -e "  Terraform: ${YELLOW}Changes detected${NC}"
    show_changes "$TERRAFORM_TAG" "${TERRAFORM_PATHS[@]}"
else
    echo -e "  Terraform: ${GREEN}No changes${NC}"
fi

echo ""

if $ui_changed; then
    echo -e "  UI: ${YELLOW}Changes detected${NC}"
    show_changes "$UI_TAG" "${UI_PATHS[@]}"
else
    echo -e "  UI: ${GREEN}No changes${NC}"
fi

echo ""

# Warn about pending migrations
if $migrations_changed; then
    echo -e "${RED}════════════════════════════════════════════════════════════════${NC}"
    echo -e "${RED}  WARNING: Database migrations need to be applied!${NC}"
    echo -e "${RED}════════════════════════════════════════════════════════════════${NC}"
    echo ""
    echo -e "  Run migrations via bastion before deploying new code:"
    echo ""
    echo -e "    ${YELLOW}# 1. SSH to bastion with port forwarding${NC}"
    echo -e "    ssh -i ~/.ssh/nutrits-bastion.pem -L 5432:<aurora-endpoint>:5432 ec2-user@<bastion-ip>"
    echo ""
    echo -e "    ${YELLOW}# 2. In another terminal, run migrations${NC}"
    echo -e "    cd server && ./migrate -host localhost -sslmode require \\"
    echo -e "        -user <db-user> -password <db-pass> -dbname nutrits"
    echo ""
    echo -e "  After migrations complete successfully, mark them as deployed:"
    echo -e "    ${YELLOW}make migrate-mark-deployed ENV=$ENVIRONMENT${NC}"
    echo ""
    read -p "Continue with deployment anyway? (yes/no): " confirm
    if [ "$confirm" != "yes" ]; then
        echo -e "${YELLOW}Deployment cancelled. Run migrations first.${NC}"
        exit 0
    fi
    echo ""
fi

# If nothing changed, offer to deploy anyway
if ! $lambdas_changed && ! $terraform_changed && ! $ui_changed; then
    echo -e "${GREEN}No changes detected since last deployment.${NC}"
    echo ""
    echo "Options:"
    echo "  1) Deploy Lambdas + Terraform"
    echo "  2) Deploy Terraform only (no Lambda rebuild)"
    echo "  3) Deploy UI only"
    echo "  4) Deploy everything"
    echo "  5) Exit"
    echo ""
    read -p "Select option [1-5]: " choice

    case $choice in
        1) deploy_lambdas_and_terraform ;;
        2) deploy_terraform_only ;;
        3) deploy_ui ;;
        4) deploy_lambdas_and_terraform && deploy_ui ;;
        5) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
    exit 0
fi

# Smart deployment based on what changed
echo "What would you like to deploy?"
echo ""

# Determine deployment options based on what changed
if $lambdas_changed && $terraform_changed && $ui_changed; then
    # All three components changed
    echo "  1) Lambdas + Terraform only"
    echo "  2) UI only"
    echo "  3) Everything (Lambdas + Terraform, then UI)"
    echo "  4) Exit"
    echo ""
    read -p "Select option [1-4]: " choice

    case $choice in
        1) deploy_lambdas_and_terraform ;;
        2) deploy_ui ;;
        3) deploy_lambdas_and_terraform && deploy_ui ;;
        4) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $lambdas_changed && $terraform_changed; then
    # Lambdas and Terraform changed (but not UI)
    echo "  1) Deploy Lambdas + Terraform"
    echo "  2) Also deploy UI"
    echo "  3) Exit"
    echo ""
    read -p "Select option [1-3]: " choice

    case $choice in
        1) deploy_lambdas_and_terraform ;;
        2) deploy_lambdas_and_terraform && deploy_ui ;;
        3) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $lambdas_changed && $ui_changed; then
    # Lambdas and UI changed (but not Terraform-only)
    echo "  1) Deploy Lambdas + Terraform"
    echo "  2) Deploy UI only"
    echo "  3) Deploy both"
    echo "  4) Exit"
    echo ""
    read -p "Select option [1-4]: " choice

    case $choice in
        1) deploy_lambdas_and_terraform ;;
        2) deploy_ui ;;
        3) deploy_lambdas_and_terraform && deploy_ui ;;
        4) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $terraform_changed && $ui_changed; then
    # Terraform and UI changed (but not Lambda code)
    echo -e "${GREEN}Smart detection: Only Terraform files changed, skipping Lambda rebuild${NC}"
    echo ""
    echo "  1) Deploy Terraform only (fast)"
    echo "  2) Deploy UI only"
    echo "  3) Deploy both (Terraform, then UI)"
    echo "  4) Force full Lambda rebuild + Terraform"
    echo "  5) Exit"
    echo ""
    read -p "Select option [1-5]: " choice

    case $choice in
        1) deploy_terraform_only ;;
        2) deploy_ui ;;
        3) deploy_terraform_only && deploy_ui ;;
        4) deploy_lambdas_and_terraform && deploy_ui ;;
        5) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $lambdas_changed; then
    # Only Lambda code changed
    echo "  1) Deploy Lambdas + Terraform"
    echo "  2) Also deploy UI"
    echo "  3) Exit"
    echo ""
    read -p "Select option [1-3]: " choice

    case $choice in
        1) deploy_lambdas_and_terraform ;;
        2) deploy_lambdas_and_terraform && deploy_ui ;;
        3) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $terraform_changed; then
    # Only Terraform files changed (no Lambda code changes)
    echo -e "${GREEN}Smart detection: Only Terraform files changed, skipping Lambda rebuild${NC}"
    echo ""
    echo "  1) Deploy Terraform only (fast)"
    echo "  2) Force full Lambda rebuild + Terraform"
    echo "  3) Also deploy UI"
    echo "  4) Exit"
    echo ""
    read -p "Select option [1-4]: " choice

    case $choice in
        1) deploy_terraform_only ;;
        2) deploy_lambdas_and_terraform ;;
        3) deploy_terraform_only && deploy_ui ;;
        4) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $ui_changed; then
    # Only UI changed
    echo "  1) Deploy UI"
    echo "  2) Also deploy Lambdas + Terraform"
    echo "  3) Exit"
    echo ""
    read -p "Select option [1-3]: " choice

    case $choice in
        1) deploy_ui ;;
        2) deploy_lambdas_and_terraform && deploy_ui ;;
        3) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
fi

echo ""
echo -e "${GREEN}Deployment complete!${NC}"
