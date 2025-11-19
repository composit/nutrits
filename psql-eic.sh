#!/usr/bin/env bash

# Connect to Aurora database via EC2 Instance Connect Endpoint
# This script uses EIC to tunnel to the private database without exposing it publicly

# Get the EIC endpoint ID from terraform output
EIC_ENDPOINT_ID=$(cd tf && terraform output -raw eic_endpoint_id)
DB_ENDPOINT="nutrits-aurora-instance-1.<cluster-id>.us-east-1.rds.amazonaws.com"

echo "Connecting to database via EC2 Instance Connect Endpoint..."
echo "EIC Endpoint ID: $EIC_ENDPOINT_ID"
echo ""

# Start SSH tunnel through EIC endpoint
aws-vault exec admin -- aws ec2-instance-connect open-tunnel \
  --instance-connect-endpoint-id "$EIC_ENDPOINT_ID" \
  --remote-port 5432 \
  --local-port 5432 &

TUNNEL_PID=$!

# Wait for tunnel to establish
echo "Establishing tunnel..."
sleep 3

# Generate RDS auth token and connect
echo "Connecting to database..."
PGPASSWORD="$(aws-vault exec admin -- aws rds generate-db-auth-token \
    --hostname "$DB_ENDPOINT" \
    --port 5432 \
    --region us-east-1 \
    --username dbadmin)" \
    psql -h localhost \
         -p 5432 \
         -d nutritsdb \
         -U dbadmin \
         --set=sslmode=verify-full \
         --set=sslrootcert=rds-ca-2019-root.pem

# Clean up tunnel on exit
kill $TUNNEL_PID 2>/dev/null
