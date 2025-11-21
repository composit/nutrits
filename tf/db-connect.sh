#!/usr/bin/env bash
#
# Database connection script via bastion
#
# This script SSHs to the bastion host, which can then connect to the private RDS instance.
# The bastion is in a public subnet with access to the database in private subnets.

set -e

echo "Fetching database credentials..."
DB_USERNAME=$(aws-vault exec admin -- aws secretsmanager get-secret-value \
    --secret-id $(terraform output -raw db_secret_arn) \
    --query SecretString \
    --output text | jq -r '.username')
DB_PASSWORD=$(aws-vault exec admin -- aws secretsmanager get-secret-value \
    --secret-id $(terraform output -raw db_secret_arn) \
    --query SecretString \
    --output text | jq -r '.password')

DB_ENDPOINT=$(terraform output -raw aurora_cluster_endpoint)
DB_NAME=$(terraform output -json database_connection_info | jq -r '.database')
BASTION_IP=$(terraform output -raw bastion_public_ip)

echo ""
echo "Connecting to database via bastion..."
echo "Bastion: ec2-user@${BASTION_IP}"
echo "Database: ${DB_NAME} at ${DB_ENDPOINT}"
echo ""
echo "Password will be set via PGPASSWORD environment variable"
echo "Once connected, you can run SQL commands interactively"
echo ""

# SSH to bastion with command to connect to database
ssh -t ec2-user@${BASTION_IP} \
    bash -c "PGPASSWORD='${DB_PASSWORD}' psql -h ${DB_ENDPOINT} -U ${DB_USERNAME} -d ${DB_NAME}"
