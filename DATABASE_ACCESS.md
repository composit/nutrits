# Database Access Guide

This guide explains how to connect to the Aurora PostgreSQL database via the bastion host.

## Architecture

The Aurora database is in private subnets and is not directly accessible from the internet. To connect to it, you must use the bastion host, which is in a public subnet and has been configured to allow connections to the database.

```
Internet → Bastion (public subnet) → Aurora DB (private subnet)
```

## Prerequisites

- SSH key configured (`jokey`) for bastion access
- AWS credentials configured (for retrieving database password)
- `aws-vault` installed and configured with the `admin` profile
- PostgreSQL client (`psql`) installed on the bastion (installed automatically via user_data)

## Quick Connect (Automated)

The easiest way to connect is using the provided script:

```bash
cd tf
./db-connect.sh
```

This script will:
1. Fetch database credentials from AWS Secrets Manager
2. Get connection details from Terraform outputs
3. SSH to the bastion and connect to PostgreSQL

## Manual Connection (Two Steps)

If you prefer manual connection or the script doesn't work:

### Step 1: Get Database Credentials

From your local machine, retrieve the database credentials:

```bash
cd tf
aws-vault exec admin -- aws secretsmanager get-secret-value \
  --secret-id $(terraform output -raw db_secret_arn) \
  --query SecretString \
  --output text | jq -r '.username, .password'
```

This will output two lines:
- Line 1: Username
- Line 2: Password

### Step 2: Connect via Bastion

First, SSH to the bastion:

```bash
ssh ec2-user@$(terraform output -raw bastion_public_ip)
```

Then, on the bastion, create connection configuration files in your home directory:

.pgpass
```
<hostname>:<port>:<dbname>:<username>:<password>
```
.pg_service.conf
```ini
# nutrits db
[nutrits]
host=<database-endpoint>
port=<port>
user=<username>
dbname=<password>
```


```bash
psql service=nutrits
```

To get the database endpoint:

```bash
terraform output -raw aurora_cluster_endpoint
```

## Alternative: AWS Systems Manager Session Manager

If you don't have SSH access, you can use AWS Systems Manager:

```bash
aws-vault exec admin -- aws ssm start-session --target $(terraform output -raw bastion_instance_id)
```

Once connected via SSM, follow the same psql connection steps as above.

## Connection Details

You can view all connection details by running:

```bash
terraform output database_access_instructions
```

## Security Notes

- The database is only accessible from the bastion's security group
- Database credentials are stored in AWS Secrets Manager
- The bastion is in a public subnet but only allows SSH access (port 22)
- All database connections use SSL/TLS (Aurora PostgreSQL default)

## Troubleshooting

### Can't connect to bastion via SSH

Check that:
1. You have the correct SSH key (`jokey`)
2. Your IP isn't blocked by any network restrictions
3. The bastion instance is running: `terraform output bastion_instance_id`

### Bastion connects but can't reach database

Check that:
1. The security group rule allows bastion → database connection
2. The database is running: `terraform output aurora_cluster_endpoint`
3. DNS resolution works on the bastion: `nslookup <database-endpoint>`

### Password contains special characters

Use single quotes when setting `PGPASSWORD`:

```bash
PGPASSWORD='p@$$w0rd!' psql -h ...
```

Or use a `.pgpass` file on the bastion for persistent storage.
