# Database Access via EC2 Instance Connect Endpoint

This project uses an EC2 Instance Connect Endpoint (EIC) to securely access the Aurora PostgreSQL database without exposing it to the public internet.

## Prerequisites

- AWS CLI v2.13 or later
- `aws-vault` configured with the `admin` profile
- PostgreSQL client (`psql`)
- RDS CA certificate (`rds-ca-2019-root.pem`)

## How It Works

The EIC endpoint provides a secure tunnel from your local machine to resources in private subnets without requiring:
- Bastion hosts
- Public IP addresses on the database
- VPN connections
- SSH keys

## Usage

### Option 1: Using the provided script (easiest)

```bash
./psql-eic.sh
```

This script:
1. Retrieves the EIC endpoint ID from Terraform outputs
2. Opens a tunnel through the EIC endpoint to the database
3. Generates an IAM authentication token
4. Connects via psql
5. Cleans up the tunnel on exit

### Option 2: Manual connection

```bash
# Get the EIC endpoint ID
cd tf
EIC_ENDPOINT_ID=$(terraform output -raw eic_endpoint_id)

# Start the tunnel (in one terminal)
aws-vault exec admin -- aws ec2-instance-connect open-tunnel \
  --instance-connect-endpoint-id "$EIC_ENDPOINT_ID" \
  --remote-port 5432 \
  --local-port 5432

# Connect via psql (in another terminal)
PGPASSWORD="$(aws-vault exec admin -- aws rds generate-db-auth-token \
    --hostname nutrits-aurora-instance-1.<cluster-id>.us-east-1.rds.amazonaws.com \
    --port 5432 \
    --region us-east-1 \
    --username dbadmin)" \
    psql -h localhost \
         -p 5432 \
         -d nutritsdb \
         -U dbadmin \
         --set=sslmode=verify-full \
         --set=sslrootcert=rds-ca-2019-root.pem
```

## Deployment

After creating the EIC endpoint in Terraform:

```bash
cd tf
terraform plan
terraform apply
```

The EIC endpoint will be created in the first private subnet and configured to allow connections to the Aurora database.

## Security Benefits

- Database remains in private subnet with no public access
- No bastion host to manage or secure
- IAM-based authentication for database access
- All traffic encrypted in transit
- Audit trail via CloudTrail
- No SSH keys to manage

## Troubleshooting

**Error: "Connection refused"**
- Ensure the tunnel is established before connecting
- Wait a few seconds after starting the tunnel

**Error: "Password authentication failed"**
- Verify your IAM permissions include `rds-db:connect`
- Check that the database user has IAM authentication enabled
- Ensure the auth token is generated for the correct region/hostname

**Error: "Could not connect to endpoint"**
- Verify the EIC endpoint ID is correct
- Check security group rules allow traffic from EIC to Aurora
- Ensure you're using AWS CLI v2.13 or later
