# Secure Database Access via Tailscale

This guide explains how to securely access your private Aurora PostgreSQL database using Tailscale.

## Architecture

```
Your Computer → Tailscale Network → Bastion (EC2) → Aurora DB
                  (encrypted)       (in VPC)      (private subnet)
```

## Security Features

1. **No Public Database Access**: The database remains in private subnets with no internet exposure
2. **Zero-Trust Authentication**: Tailscale provides device authentication and encryption
3. **Minimal Attack Surface**: Only the bastion has access to the database
4. **Audit Trail**: All connections are logged through Tailscale and AWS CloudWatch
5. **No VPN Overhead**: Tailscale uses WireGuard for fast, modern encryption

## Setup Instructions

### 1. Deploy the Infrastructure

```bash
cd tf
terraform init
terraform plan
terraform apply
```

After applying, Terraform will output setup instructions and connection details.

### 2. Set Up the Bastion

#### Option A: Using AWS Systems Manager (Recommended - No SSH Key Required)

```bash
# Get the instance ID from Terraform outputs
INSTANCE_ID=$(terraform output -raw tailscale_bastion_instance_id)

# Connect to the instance
aws ssm start-session --target $INSTANCE_ID
```

#### Option B: Using SSH

```bash
# Get the public IP from Terraform outputs
BASTION_IP=$(terraform output -raw tailscale_bastion_public_ip)

# Connect via SSH (you'll need your SSH key configured)
ssh ec2-user@$BASTION_IP
```

### 3. Configure Tailscale on the Bastion

Once connected to the bastion:

```bash
# Start Tailscale and advertise the VPC subnet
sudo tailscale up --advertise-routes=10.0.0.0/16 --accept-routes

# Follow the authentication URL provided in the output
```

### 4. Enable Subnet Routes in Tailscale Admin

1. Go to https://login.tailscale.com/admin/machines
2. Find your bastion instance in the machines list
3. Click on the machine → "Edit route settings"
4. Enable the subnet route for your VPC CIDR (e.g., 10.0.0.0/16)

### 5. Install Tailscale on Your Local Computer

Download and install Tailscale from https://tailscale.com/download

After installation:
- Sign in with the same account used for the bastion
- Ensure Tailscale is running (check the system tray/menu bar)

### 6. Connect to the Database

#### Get Database Credentials

```bash
# Get the database endpoint
DB_ENDPOINT=$(terraform output -raw aurora_cluster_endpoint)

# Get database credentials
aws secretsmanager get-secret-value \
  --secret-id $(terraform output -raw db_secret_arn | awk -F: '{print $NF}') \
  --query SecretString \
  --output text | jq -r '.username, .password'
```

#### Connect with psql

```bash
# Set the connection details
DB_ENDPOINT="<endpoint-from-terraform-output>"
DB_NAME="nutrits"  # or your database name
DB_USER="<username-from-secrets>"
DB_PASSWORD="<password-from-secrets>"

# Connect
psql -h $DB_ENDPOINT -U $DB_USER -d $DB_NAME
```

#### Connect with Other Tools

You can use any PostgreSQL client. Just ensure:
- Tailscale is running on your computer
- Use the Aurora cluster endpoint (not localhost)
- Port: 5432
- SSL mode: prefer or require

Example connection strings:

**DBeaver/DataGrip:**
```
Host: <aurora-endpoint>
Port: 5432
Database: nutrits
User: <username>
Password: <password>
SSL: require
```

**Python (psycopg2):**
```python
import psycopg2

conn = psycopg2.connect(
    host="<aurora-endpoint>",
    port=5432,
    database="nutrits",
    user="<username>",
    password="<password>",
    sslmode="require"
)
```

**Node.js (pg):**
```javascript
const { Client } = require('pg');

const client = new Client({
  host: '<aurora-endpoint>',
  port: 5432,
  database: 'nutrits',
  user: '<username>',
  password: '<password>',
  ssl: { rejectUnauthorized: false }
});
```

## Troubleshooting

### Cannot Connect to Database

1. **Verify Tailscale is running** on your local machine:
   ```bash
   tailscale status
   ```

2. **Check subnet routes are enabled** in Tailscale admin console

3. **Verify bastion can reach the database**:
   ```bash
   # On the bastion
   psql -h <aurora-endpoint> -U <username> -d nutrits
   ```

4. **Check security groups**:
   ```bash
   # Verify the bastion security group is allowed to access Aurora
   aws ec2 describe-security-groups --group-ids <aurora-sg-id>
   ```

### Tailscale Connection Issues

1. **Check Tailscale logs** on the bastion:
   ```bash
   sudo journalctl -u tailscaled -f
   ```

2. **Verify IP forwarding** is enabled on the bastion:
   ```bash
   sysctl net.ipv4.ip_forward
   # Should return: net.ipv4.ip_forward = 1
   ```

3. **Restart Tailscale** if needed:
   ```bash
   sudo systemctl restart tailscaled
   sudo tailscale up --advertise-routes=10.0.0.0/16 --accept-routes
   ```

### Performance Issues

- Tailscale uses direct peer-to-peer connections when possible
- If performance is slow, check if you're using a DERP relay:
  ```bash
  tailscale netcheck
  ```

## Cost Optimization

The bastion runs on a t3.micro instance (~$7-10/month). To reduce costs:

### Option 1: Stop When Not in Use
```bash
# Stop the instance
aws ec2 stop-instances --instance-ids $INSTANCE_ID

# Start when needed
aws ec2 start-instances --instance-ids $INSTANCE_ID

# Note: The public IP will change, but Tailscale will handle reconnection
```

### Option 2: Use Instance Scheduler
Consider implementing AWS Instance Scheduler to automatically start/stop during business hours.

### Option 3: Terminate and Recreate
If you rarely need access, you can terminate the instance and recreate it with Terraform when needed.

## Security Best Practices

1. **Regular Updates**: Periodically connect to the bastion and run:
   ```bash
   sudo yum update -y
   ```

2. **Monitor Access**: Review Tailscale audit logs regularly:
   https://login.tailscale.com/admin/audit

3. **Least Privilege**: Only enable subnet routes when you need database access

4. **MFA**: Enable multi-factor authentication in your Tailscale account

5. **Key Rotation**: Rotate database credentials periodically using AWS Secrets Manager

## Alternatives Considered

- **SSH Tunnel**: Requires maintaining SSH keys and port forwarding
- **AWS Client VPN**: More expensive ($0.10/hour + data transfer)
- **Direct VPN**: Complex setup and maintenance
- **Public Database Access**: Security risk - not recommended
- **AWS RDS Proxy**: Doesn't solve the private network access problem

Tailscale provides the best balance of security, ease of use, and cost.
