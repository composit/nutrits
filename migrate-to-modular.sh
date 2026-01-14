#!/usr/bin/env bash

# Migration script: Workspace-based → Modular Terraform Architecture
# Strategy: Create NEW resources alongside old, migrate data, then destroy old
#
# This approach avoids ENI blocking issues by not trying to modify existing resources.

set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

print_header() {
    echo ""
    echo -e "${BLUE}═══════════════════════════════════════════════════════════${NC}"
    echo -e "${BLUE}  $1${NC}"
    echo -e "${BLUE}═══════════════════════════════════════════════════════════${NC}"
    echo ""
}

print_step() {
    echo ""
    echo -e "${GREEN}▶ $1${NC}"
    echo ""
}

wait_for_confirmation() {
    echo ""
    read -p "Press Enter to continue (or Ctrl+C to abort)..."
    echo ""
}

# Check prerequisites
check_prerequisites() {
    print_header "Checking Prerequisites"

    local missing=""
    command -v terraform &>/dev/null || missing="$missing terraform"
    command -v jq &>/dev/null || missing="$missing jq"

    if [ -n "$missing" ]; then
        echo -e "${RED}Missing required tools:$missing${NC}"
        exit 1
    fi

    # Check AWS credentials
    if ! aws sts get-caller-identity &>/dev/null; then
        echo -e "${RED}AWS credentials not configured or expired${NC}"
        echo "Run: aws-vault exec admin -- $0"
        exit 1
    fi

    echo -e "${GREEN}All prerequisites met${NC}"
}

# Step 1: Verify backup exists
verify_backup() {
    print_header "Step 1: Verify Database Backup"

    if [ -f "$SCRIPT_DIR/migration-backups/nutrits-prod-backup.dump" ]; then
        local size=$(ls -lh "$SCRIPT_DIR/migration-backups/nutrits-prod-backup.dump" | awk '{print $5}')
        echo -e "${GREEN}Found backup: migration-backups/nutrits-prod-backup.dump ($size)${NC}"

        # Quick validation
        if head -c 5 "$SCRIPT_DIR/migration-backups/nutrits-prod-backup.dump" | grep -q "PGDMP"; then
            echo -e "${GREEN}Backup format validated (PGDMP header found)${NC}"
        else
            echo -e "${RED}WARNING: Backup may be corrupted (no PGDMP header)${NC}"
            read -p "Continue anyway? (yes/no): " confirm
            if [ "$confirm" != "yes" ]; then
                exit 1
            fi
        fi
    else
        echo -e "${RED}No backup found at migration-backups/nutrits-prod-backup.dump${NC}"
        echo ""
        echo "Create a backup first using these steps:"
        echo ""
        echo "  1. SSH to current bastion:"
        echo "     ssh ec2-user@\$(cd tf && terraform output -raw bastion_public_ip)"
        echo ""
        echo "  2. On bastion, get password and dump:"
        echo "     PGPASSWORD=\$(aws secretsmanager get-secret-value --secret-id nutrits-db-password-r54vwryc --query SecretString --output text | jq -r '.password')"
        echo "     pg_dump -h <aurora-endpoint> -U dbadmin -d nutritsdb -F c -f /tmp/nutrits-prod-backup.dump"
        echo ""
        echo "  3. Copy locally:"
        echo "     scp ec2-user@<bastion-ip>:/tmp/nutrits-prod-backup.dump migration-backups/"
        exit 1
    fi

    wait_for_confirmation
}

# Step 2: Bootstrap backend (if needed)
create_backend() {
    print_header "Step 2: Ensure S3 Backend Exists"

    # Check if bucket exists
    if aws s3 ls "s3://nutrits-terraform-state" &>/dev/null; then
        echo -e "${GREEN}S3 backend bucket already exists${NC}"
    else
        echo "Creating S3 backend..."
        cd "$SCRIPT_DIR/tf/backend-bootstrap"
        terraform init
        terraform apply -auto-approve
        cd "$SCRIPT_DIR"
        echo -e "${GREEN}Backend created${NC}"
    fi
}

# Step 3: Deploy NEW shared infrastructure
deploy_shared() {
    print_header "Step 3: Deploy NEW Shared Infrastructure"

    echo "This will create BRAND NEW resources (not modify existing):"
    echo "  - NEW VPC: nutrits-shared-vpc (10.0.0.0/16)"
    echo "  - NEW Aurora: nutrits-shared-aurora-cluster (EMPTY)"
    echo "  - NEW VPC Endpoints (Bedrock, Secrets Manager, DynamoDB)"
    echo "  - NEW Bastion host"
    echo ""
    echo "Your existing infrastructure will remain untouched."
    echo ""

    # Load secrets
    echo "Loading database password from pass..."
    export TF_VAR_db_password=$(pass show aws/nutrits/db-password)

    if [ -z "$TF_VAR_db_password" ]; then
        echo -e "${RED}Failed to load db_password from pass${NC}"
        exit 1
    fi

    read -p "Deploy NEW shared infrastructure? (yes/no): " confirm
    if [ "$confirm" != "yes" ]; then
        echo "Skipping shared deployment"
        return
    fi

    cd "$SCRIPT_DIR/tf/shared"

    # Clear any old .terraform directory to ensure fresh init
    rm -rf .terraform .terraform.lock.hcl

    terraform init -reconfigure
    terraform plan -out=tfplan

    echo ""
    read -p "Apply these changes? (yes/no): " apply_confirm
    if [ "$apply_confirm" == "yes" ]; then
        terraform apply tfplan
        rm -f tfplan
        echo -e "${GREEN}NEW shared infrastructure deployed${NC}"
    fi
    cd "$SCRIPT_DIR"
}

# Step 4: Restore database to NEW cluster
restore_database() {
    print_header "Step 4: Restore Database to NEW Cluster"

    cd "$SCRIPT_DIR/tf/shared"
    NEW_AURORA_ENDPOINT=$(terraform output -raw aurora_cluster_endpoint 2>/dev/null || echo "")
    NEW_BASTION_IP=$(terraform output -raw bastion_public_ip 2>/dev/null || echo "")
    cd "$SCRIPT_DIR"

    if [ -z "$NEW_AURORA_ENDPOINT" ]; then
        echo -e "${RED}Could not get new Aurora endpoint. Run step 3 first.${NC}"
        return
    fi

    echo "NEW Aurora endpoint: $NEW_AURORA_ENDPOINT"
    echo "NEW Bastion IP: $NEW_BASTION_IP"
    echo ""
    echo "Run these commands to restore your database:"
    echo ""
    echo "  1. Copy backup to NEW bastion:"
    echo -e "     ${YELLOW}scp migration-backups/nutrits-prod-backup.dump ec2-user@$NEW_BASTION_IP:/tmp/${NC}"
    echo ""
    echo "  2. SSH to NEW bastion:"
    echo -e "     ${YELLOW}ssh ec2-user@$NEW_BASTION_IP${NC}"
    echo ""
    echo "  3. Get database password:"
    echo -e "     ${YELLOW}export PGPASSWORD=\$(pass show aws/nutrits/db-password)${NC}"
    echo "     (or retrieve from Secrets Manager)"
    echo ""
    echo "  4. Restore database:"
    echo -e "     ${YELLOW}PGPASSWORD='<password>' pg_restore -h $NEW_AURORA_ENDPOINT \\${NC}"
    echo -e "     ${YELLOW}  -U dbadmin -d nutritsdb --no-owner --no-acl /tmp/nutrits-prod-backup.dump${NC}"
    echo ""
    echo "  5. Create staging schema (for staging environment):"
    echo -e "     ${YELLOW}PGPASSWORD='<password>' psql -h $NEW_AURORA_ENDPOINT -U dbadmin -d nutritsdb${NC}"
    echo -e "     ${YELLOW}CREATE SCHEMA IF NOT EXISTS staging;${NC}"
    echo -e "     ${YELLOW}\\q${NC}"
    echo ""
    echo -e "${YELLOW}Note: Production uses 'public' schema, staging uses 'staging' schema.${NC}"

    wait_for_confirmation
}

# Step 5: Deploy NEW environments
deploy_environments() {
    print_header "Step 5: Deploy NEW Environments"

    echo "Loading secrets from pass..."
    export TF_VAR_db_password=$(pass show aws/nutrits/db-password)
    export TF_VAR_jwt_secret=$(pass show nutrits/prod/jwt-secret)
    export TF_VAR_usda_api_key=$(pass show api.data.gov/api-key)
    export TF_VAR_grafana_loki_url=$(pass show grafana/nutrits/loki/url)
    export TF_VAR_grafana_loki_username=$(pass show grafana/nutrits/loki/username)
    export TF_VAR_grafana_loki_api_key=$(pass show grafana/nutrits/loki/api-key)
    export TF_VAR_invite_code=$(pass show nutrits/prod/invite-code)

    # Build Lambda functions
    print_step "Building Lambda functions..."
    make server-build
    cp server/function.zip tf/lambda_function.zip

    (cd tf && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o bootstrap loki_forwarder.go)
    (cd tf && zip -j loki_forwarder.zip bootstrap && rm bootstrap)

    make mcp-build
    cp server/usda-mcp-function.zip tf/usda_mcp_function.zip

    # Deploy prod
    print_step "Deploying NEW production environment..."
    read -p "Deploy NEW prod? (yes/no): " confirm
    if [ "$confirm" == "yes" ]; then
        cd "$SCRIPT_DIR/tf/environments/prod"
        rm -rf .terraform .terraform.lock.hcl
        terraform init -reconfigure
        terraform plan -out=tfplan
        read -p "Apply prod? (yes/no): " apply_confirm
        if [ "$apply_confirm" == "yes" ]; then
            terraform apply tfplan
            rm -f tfplan
        fi
        cd "$SCRIPT_DIR"
    fi

    # Deploy staging
    print_step "Deploying NEW staging environment..."
    export TF_VAR_jwt_secret=$(pass show nutrits/staging/jwt-secret)
    export TF_VAR_invite_code=$(pass show nutrits/staging/invite-code)

    read -p "Deploy NEW staging? (yes/no): " confirm
    if [ "$confirm" == "yes" ]; then
        cd "$SCRIPT_DIR/tf/environments/staging"
        rm -rf .terraform .terraform.lock.hcl
        terraform init -reconfigure
        terraform plan -out=tfplan
        read -p "Apply staging? (yes/no): " apply_confirm
        if [ "$apply_confirm" == "yes" ]; then
            terraform apply tfplan
            rm -f tfplan
        fi
        cd "$SCRIPT_DIR"
    fi
}

# Step 6: DNS cutover
update_dns() {
    print_header "Step 6: DNS Cutover"

    echo "Getting NEW CloudFront distribution info..."
    echo ""

    cd "$SCRIPT_DIR/tf/environments/prod"
    PROD_CF_ID=$(terraform output -raw cloudfront_distribution_id 2>/dev/null || echo "N/A")
    PROD_CF_DOMAIN=$(terraform output -raw cloudfront_domain_name 2>/dev/null || echo "N/A")
    cd "$SCRIPT_DIR/tf/environments/staging"
    STAGING_CF_ID=$(terraform output -raw cloudfront_distribution_id 2>/dev/null || echo "N/A")
    STAGING_CF_DOMAIN=$(terraform output -raw cloudfront_domain_name 2>/dev/null || echo "N/A")
    cd "$SCRIPT_DIR"

    echo "NEW CloudFront distributions:"
    echo "  Production:"
    echo "    ID: $PROD_CF_ID"
    echo "    Domain: $PROD_CF_DOMAIN"
    echo "  Staging:"
    echo "    ID: $STAGING_CF_ID"
    echo "    Domain: $STAGING_CF_DOMAIN"
    echo ""
    echo "Update your DNS CNAME records to point to the NEW distributions:"
    echo ""
    echo -e "  ${YELLOW}nutrits.composition9.com → $PROD_CF_DOMAIN${NC}"
    echo -e "  ${YELLOW}staging.nutrits.composition9.com → $STAGING_CF_DOMAIN${NC}"
    echo ""
    echo "ACM certificate validation:"
    echo "  - New certificates will need DNS validation"
    echo "  - Add the CNAME records shown in terraform output or AWS Console"
    echo ""

    wait_for_confirmation
}

# Step 7: Verify NEW deployment
verify_deployment() {
    print_header "Step 7: Verify NEW Deployment"

    echo "Before destroying OLD infrastructure, verify the NEW deployment:"
    echo ""
    echo "  1. Website loads at https://nutrits.composition9.com"
    echo "  2. You can log in with existing credentials"
    echo "  3. Meal history is visible (database restored correctly)"
    echo "  4. New meal analysis works (Bedrock connectivity via NEW VPC endpoints)"
    echo "  5. Staging works at https://staging.nutrits.composition9.com"
    echo ""
    echo -e "${RED}DO NOT proceed to cleanup until EVERYTHING is verified!${NC}"
    echo ""
    echo "If something is broken, you can rollback by:"
    echo "  - Pointing DNS back to the old CloudFront distributions"
    echo "  - The old infrastructure is still running"

    wait_for_confirmation
}

# Step 8: Cleanup OLD infrastructure
cleanup_old_infrastructure() {
    print_header "Step 8: Cleanup OLD Infrastructure"

    echo -e "${RED}WARNING: This will DESTROY the OLD infrastructure!${NC}"
    echo ""
    echo "This includes:"
    echo "  - OLD VPC (<vpc-id>) and all networking"
    echo "  - OLD Aurora cluster (nutrits-aurora-cluster) - DATA WILL BE LOST"
    echo "  - OLD Lambda functions"
    echo "  - OLD API Gateway"
    echo "  - OLD CloudFront distributions"
    echo ""
    echo -e "${YELLOW}The OLD Aurora cluster will be deleted. Ensure your backup is valid${NC}"
    echo -e "${YELLOW}and the NEW cluster has all your data before proceeding!${NC}"
    echo ""

    read -p "Type 'destroy-old-infra' to proceed: " confirm
    if [ "$confirm" != "destroy-old-infra" ]; then
        echo "Cleanup cancelled"
        return
    fi

    echo ""
    echo "Destroying old staging infrastructure..."
    cd "$SCRIPT_DIR/tf"

    # Check if staging workspace exists
    if terraform workspace list | grep -q staging; then
        terraform workspace select staging
        terraform destroy -auto-approve
        terraform workspace select default
        terraform workspace delete staging
    else
        echo "No staging workspace found, skipping"
    fi

    echo ""
    echo "Destroying old production infrastructure..."
    terraform workspace select default
    terraform destroy -auto-approve

    cd "$SCRIPT_DIR"

    echo ""
    echo -e "${GREEN}OLD infrastructure destroyed${NC}"
    echo ""
    echo "Cleanup complete. You can now remove old terraform files:"
    echo "  rm -rf tf/.terraform tf/terraform.tfstate*"
    echo "  rm tf/main.tf tf/networking.tf tf/lambda.tf tf/api_gateway.tf"
    echo "  # etc..."
    echo ""
    echo "Also clean up old S3 state files:"
    echo "  aws s3 rm s3://nutrits-terraform-state/shared/ --recursive"
    echo "  aws s3 rm s3://nutrits-terraform-state/environments/ --recursive"
}

# Main menu
main_menu() {
    print_header "NutriTS Migration: Create-New Approach"

    echo "This script creates BRAND NEW infrastructure alongside the old,"
    echo "then migrates data and cuts over DNS."
    echo ""
    echo "Strategy: Blue-Green deployment for infrastructure"
    echo "  - Old and new run in parallel during migration"
    echo "  - Rollback is easy (just repoint DNS)"
    echo "  - No ENI blocking issues"
    echo ""
    echo "Steps:"
    echo "  1. Verify database backup exists"
    echo "  2. Ensure S3 backend exists"
    echo "  3. Deploy NEW shared infrastructure"
    echo "  4. Restore database to NEW cluster"
    echo "  5. Deploy NEW environments (prod + staging)"
    echo "  6. DNS cutover"
    echo "  7. Verify NEW deployment"
    echo "  8. Cleanup OLD infrastructure"
    echo ""
    echo "Select a step to start from (or 'all' to run everything):"
    echo ""

    read -p "Step [1-8 or 'all']: " step

    case $step in
        1) verify_backup ;;
        2) create_backend ;;
        3) deploy_shared ;;
        4) restore_database ;;
        5) deploy_environments ;;
        6) update_dns ;;
        7) verify_deployment ;;
        8) cleanup_old_infrastructure ;;
        all)
            verify_backup
            create_backend
            deploy_shared
            restore_database
            deploy_environments
            update_dns
            verify_deployment
            cleanup_old_infrastructure
            ;;
        *)
            echo "Invalid option"
            exit 1
            ;;
    esac
}

# Run
check_prerequisites
main_menu

echo ""
echo -e "${GREEN}Step complete!${NC}"
