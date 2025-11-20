#!/usr/bin/env bash

# Connect to Aurora database via SSH tunnel
# Run tunnel-eic.sh in another terminal first!

# Get DB endpoint from terraform output
DB_ENDPOINT=$(cd tf && terraform output -raw aurora_instance_endpoint)

echo "Connecting to database via tunnel..."
echo "Database Endpoint: $DB_ENDPOINT"
echo ""
echo "NOTE: Make sure tunnel-eic.sh is running in another terminal!"
echo ""

# Generate RDS auth token
echo "Generating RDS auth token..."
DB_PASSWORD=$(aws-vault exec admin -- aws rds generate-db-auth-token \
    --hostname "$DB_ENDPOINT" \
    --port 5432 \
    --region us-east-1 \
    --username dbadmin)

# Connect to database via the tunnel on localhost:5432
echo "Connecting to database..."
PGPASSWORD="$DB_PASSWORD" psql \
  -h localhost \
  -p 5432 \
  -d nutritsdb \
  -U dbadmin \
  --set=sslmode=verify-full \
  --set=sslrootcert=rds-ca-2019-root.pem
