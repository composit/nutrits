#!/usr/bin/env bash

# Frontend deployment script for NutriTS
set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}🚀 Starting NutriTS Frontend Deployment${NC}"

# Check if we're in the ui directory
if [ ! -f "package.json" ]; then
    echo -e "${RED}Error: package.json not found. Please run this script from the ui directory.${NC}"
    exit 1
fi

# Get deployment info from Terraform outputs
echo -e "${YELLOW}📋 Getting deployment info from Terraform...${NC}"
cd ../tf

if [ ! -f "terraform.tfstate" ]; then
    echo -e "${RED}Error: Terraform state not found. Please run 'terraform apply' first.${NC}"
    exit 1
fi

S3_BUCKET=$(terraform output -raw s3_bucket_name 2>/dev/null || echo "")
CLOUDFRONT_ID=$(terraform output -raw cloudfront_distribution_id 2>/dev/null || echo "")
API_URL=$(terraform output -raw api_gateway_url 2>/dev/null || echo "")

if [ -z "$S3_BUCKET" ] || [ -z "$CLOUDFRONT_ID" ]; then
    echo -e "${RED}Error: Could not get S3 bucket or CloudFront distribution from Terraform outputs.${NC}"
    echo "Make sure the infrastructure is deployed with: terraform apply"
    exit 1
fi

if [ -z "$API_URL" ]; then
    echo -e "${RED}Error: Could not get API Gateway URL from Terraform outputs.${NC}"
    echo "Make sure the infrastructure is deployed with: terraform apply"
    exit 1
fi

echo -e "${GREEN}✓ S3 Bucket: $S3_BUCKET${NC}"
echo -e "${GREEN}✓ CloudFront ID: $CLOUDFRONT_ID${NC}"
echo -e "${GREEN}✓ API URL: $API_URL${NC}"

cd ../ui

# Always use API URL from Terraform (override any existing VITE_API_URL)
export VITE_API_URL="$API_URL"
echo -e "${GREEN}✓ Using API URL from Terraform: $VITE_API_URL${NC}"

# Install dependencies
echo -e "${YELLOW}📦 Installing dependencies...${NC}"
npm install

# Build the application
echo -e "${YELLOW}🔨 Building application...${NC}"
npm run build

# Check if build was successful
if [ ! -d "dist" ]; then
    echo -e "${RED}Error: Build failed. dist directory not found.${NC}"
    exit 1
fi

echo -e "${GREEN}✓ Build completed successfully${NC}"

# Upload to S3
echo -e "${YELLOW}☁️ Uploading to S3...${NC}"
aws-vault exec admin -- aws s3 sync dist/ "s3://$S3_BUCKET" --delete --cache-control "max-age=31536000" --exclude "*.html"
aws-vault exec admin -- aws s3 sync dist/ "s3://$S3_BUCKET" --delete --cache-control "max-age=0, no-cache, no-store, must-revalidate" --include "*.html"

echo -e "${GREEN}✓ Files uploaded to S3${NC}"

# Create CloudFront invalidation
echo -e "${YELLOW}🔄 Creating CloudFront invalidation...${NC}"
INVALIDATION_ID=$(aws-vault exec admin -- aws cloudfront create-invalidation \
    --distribution-id "$CLOUDFRONT_ID" \
    --paths "/*" \
    --query 'Invalidation.Id' \
    --output text)

echo -e "${GREEN}✓ CloudFront invalidation created: $INVALIDATION_ID${NC}"

# Get website URL
WEBSITE_URL=$(cd ../tf && terraform output -raw website_url 2>/dev/null || echo "https://$CLOUDFRONT_ID.cloudfront.net")

echo ""
echo -e "${GREEN}🎉 Deployment completed successfully!${NC}"
echo ""
echo -e "${YELLOW}📊 Deployment Summary:${NC}"
echo -e "  🌐 Website URL: ${GREEN}$WEBSITE_URL${NC}"
echo -e "  📦 S3 Bucket: ${GREEN}$S3_BUCKET${NC}"
echo -e "  🔄 CloudFront ID: ${GREEN}$CLOUDFRONT_ID${NC}"
echo -e "  🔗 API URL: ${GREEN}$API_URL${NC}"
echo ""
echo -e "${YELLOW}Note: CloudFront invalidation may take 5-15 minutes to complete.${NC}"
echo -e "${YELLOW}You can check the status with:${NC}"
echo -e "  aws-vault exec admin -- aws cloudfront get-invalidation --distribution-id $CLOUDFRONT_ID --id $INVALIDATION_ID"
