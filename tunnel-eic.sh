#!/usr/bin/env bash

# Open SSH tunnel to Aurora database via EC2 Instance Connect Endpoint + Bastion
# Keep this running in one terminal, then connect using psql-eic.sh in another terminal

# Get configuration from terraform output
EIC_ENDPOINT_ID=$(cd tf && terraform output -raw eic_endpoint_id)
BASTION_INSTANCE_ID=$(cd tf && terraform output -raw bastion_instance_id)
DB_ENDPOINT=$(cd tf && terraform output -raw aurora_instance_endpoint)

echo "Opening SSH tunnel to database..."
echo "EIC Endpoint ID: $EIC_ENDPOINT_ID"
echo "Bastion Instance: $BASTION_INSTANCE_ID"
echo "Database Endpoint: $DB_ENDPOINT"
echo ""
echo "Tunnel will forward local port 5432 to the database."
echo "Keep this terminal open. Press Ctrl+C to close the tunnel."
echo ""

# Use EC2 Instance Connect to SSH to bastion with port forwarding
# This forwards local port 5432 to the database endpoint through the bastion
# Format: local_port:remote_host:remote_port
exec aws-vault exec admin -- aws ec2-instance-connect ssh \
  --instance-id "$BASTION_INSTANCE_ID" \
  --connection-type eice \
  --eice-options "{\"endpointId\":\"${EIC_ENDPOINT_ID}\"}" \
  --local-forwarding "5432:${DB_ENDPOINT}:5432"
