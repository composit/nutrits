#!/usr/bin/env bash

# Consolidated deploy script for NutriTS
# Uses git tags to track deployments and detect changes

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# Git tag names for tracking deployments
INFRA_TAG="deployed-infra"
UI_TAG="deployed-ui"

# Pass paths for secrets
DB_PASS_PATH="aws/nutrits/db-password"
JWT_SECRET_PATH="aws/nutrits/jwt-secret"
USDA_API_KEY_PATH="api.data.gov/api-key"
GRAFANA_LOKI_USERNAME_PATH="grafana/nutrits/loki/username"
GRAFANA_LOKI_API_KEY_PATH="grafana/nutrits/loki/api-key"
INVITE_CODE_PATH="nutrits/invite-code"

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
    echo -e "${YELLOW}Loading secrets from pass...${NC}"

    export TF_VAR_db_password=$(pass show "$DB_PASS_PATH")
    export TF_VAR_jwt_secret=$(pass show "$JWT_SECRET_PATH")
    export TF_VAR_usda_api_key=$(pass show "$USDA_API_KEY_PATH")
    export TF_VAR_grafana_loki_username=$(pass show "$GRAFANA_LOKI_USERNAME_PATH")
    export TF_VAR_grafana_loki_api_key=$(pass show "$GRAFANA_LOKI_API_KEY_PATH")
    export TF_VAR_invite_code=$(pass show "$INVITE_CODE_PATH")

    local missing=""
    [ -z "$TF_VAR_db_password" ] && missing="$missing db_password"
    [ -z "$TF_VAR_jwt_secret" ] && missing="$missing jwt_secret"
    [ -z "$TF_VAR_usda_api_key" ] && missing="$missing usda_api_key"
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

deploy_infrastructure() {
    print_header "Deploying Infrastructure"

    load_secrets
    build_lambda_functions

    cd "$SCRIPT_DIR/tf"

    echo -e "${YELLOW}Initializing Terraform...${NC}"
    aws-vault exec admin -- terraform init

    echo -e "${YELLOW}Planning deployment...${NC}"
    aws-vault exec admin -- terraform plan

    echo ""
    read -p "Do you want to apply these changes? (yes/no): " confirm

    if [ "$confirm" == "yes" ]; then
        aws-vault exec admin -- terraform apply -auto-approve
        cd "$SCRIPT_DIR"
        update_tag "$INFRA_TAG"
        echo -e "${GREEN}Infrastructure deployment completed${NC}"
        return 0
    else
        echo -e "${YELLOW}Infrastructure deployment cancelled${NC}"
        cd "$SCRIPT_DIR"
        return 1
    fi
}

# --- UI Deployment ---

deploy_ui() {
    print_header "Deploying UI"

    cd "$SCRIPT_DIR/tf"

    if [ ! -f "terraform.tfstate" ]; then
        echo -e "${RED}Error: Terraform state not found. Deploy infrastructure first.${NC}"
        exit 1
    fi

    S3_BUCKET=$(terraform output -raw s3_bucket_name 2>/dev/null || echo "")
    CLOUDFRONT_ID=$(terraform output -raw cloudfront_distribution_id 2>/dev/null || echo "")
    API_URL=$(terraform output -raw api_gateway_url 2>/dev/null || echo "")

    if [ -z "$S3_BUCKET" ] || [ -z "$CLOUDFRONT_ID" ] || [ -z "$API_URL" ]; then
        echo -e "${RED}Error: Could not get deployment info from Terraform outputs${NC}"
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

    WEBSITE_URL=$(cd tf && terraform output -raw website_url 2>/dev/null || echo "https://$CLOUDFRONT_ID.cloudfront.net")

    echo ""
    echo -e "${GREEN}UI deployment completed${NC}"
    echo -e "  Website URL: ${GREEN}$WEBSITE_URL${NC}"
    echo -e "  CloudFront invalidation: ${GREEN}$INVALIDATION_ID${NC}"
    echo -e "${YELLOW}Note: CloudFront invalidation may take 5-15 minutes${NC}"
}

# --- Main ---

print_header "NutriTS Deployment"

check_prerequisites

# Paths to check for changes
INFRA_PATHS=("server/" "tf/")
UI_PATHS=("ui/")

# Detect what has changed
infra_changed=false
ui_changed=false

if has_changes "$INFRA_TAG" "${INFRA_PATHS[@]}"; then
    infra_changed=true
fi

if has_changes "$UI_TAG" "${UI_PATHS[@]}"; then
    ui_changed=true
fi

# Show status
echo -e "${BLUE}Deployment Status:${NC}"
echo ""

if $infra_changed; then
    echo -e "  Infrastructure: ${YELLOW}Changes detected${NC}"
    show_changes "$INFRA_TAG" "${INFRA_PATHS[@]}"
else
    echo -e "  Infrastructure: ${GREEN}No changes${NC}"
fi

echo ""

if $ui_changed; then
    echo -e "  UI: ${YELLOW}Changes detected${NC}"
    show_changes "$UI_TAG" "${UI_PATHS[@]}"
else
    echo -e "  UI: ${GREEN}No changes${NC}"
fi

echo ""

# If nothing changed, offer to deploy anyway
if ! $infra_changed && ! $ui_changed; then
    echo -e "${GREEN}No changes detected since last deployment.${NC}"
    echo ""
    echo "Options:"
    echo "  1) Deploy infrastructure anyway"
    echo "  2) Deploy UI anyway"
    echo "  3) Deploy both anyway"
    echo "  4) Exit"
    echo ""
    read -p "Select option [1-4]: " choice

    case $choice in
        1) deploy_infrastructure ;;
        2) deploy_ui ;;
        3) deploy_infrastructure && deploy_ui ;;
        4) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
    exit 0
fi

# Prompt for what to deploy
echo "What would you like to deploy?"
echo ""

if $infra_changed && $ui_changed; then
    echo "  1) Infrastructure only"
    echo "  2) UI only"
    echo "  3) Both (infrastructure first, then UI)"
    echo "  4) Exit"
    echo ""
    read -p "Select option [1-4]: " choice

    case $choice in
        1) deploy_infrastructure ;;
        2) deploy_ui ;;
        3) deploy_infrastructure && deploy_ui ;;
        4) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $infra_changed; then
    echo "  1) Deploy infrastructure"
    echo "  2) Deploy infrastructure and UI"
    echo "  3) Exit"
    echo ""
    read -p "Select option [1-3]: " choice

    case $choice in
        1) deploy_infrastructure ;;
        2) deploy_infrastructure && deploy_ui ;;
        3) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
elif $ui_changed; then
    echo "  1) Deploy UI"
    echo "  2) Deploy infrastructure and UI"
    echo "  3) Exit"
    echo ""
    read -p "Select option [1-3]: " choice

    case $choice in
        1) deploy_ui ;;
        2) deploy_infrastructure && deploy_ui ;;
        3) echo "Exiting."; exit 0 ;;
        *) echo "Invalid option. Exiting."; exit 1 ;;
    esac
fi

echo ""
echo -e "${GREEN}Deployment complete!${NC}"
