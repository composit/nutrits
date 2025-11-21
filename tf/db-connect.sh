#!/usr/bin/env bash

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

echo "PGPASSWORD=${DB_PASSWORD} psql -h ${DB_ENDPOINT} -U ${DB_USERNAME} -d ${DB_NAME}"

ssh ec2-user@$(terraform output -raw tailscale_bastion_public_ip) \
    PGPASSWORD="${DB_PASSWORD}" psql -h "${DB_ENDPOINT}" -U "${DB_USERNAME}" -d "${DB_NAME}"
