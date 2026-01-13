# Shared Infrastructure Outputs
# These values are consumed by environment configurations via terraform_remote_state

# VPC Outputs
output "vpc_id" {
  description = "ID of the shared VPC"
  value       = aws_vpc.main.id
}

output "vpc_cidr" {
  description = "CIDR block of the shared VPC"
  value       = aws_vpc.main.cidr_block
}

output "private_subnet_ids" {
  description = "IDs of the private subnets"
  value       = aws_subnet.private[*].id
}

output "public_subnet_ids" {
  description = "IDs of the public subnets"
  value       = aws_subnet.public[*].id
}

output "private_route_table_id" {
  description = "ID of the private route table"
  value       = aws_route_table.private.id
}

# Security Group Outputs
output "lambda_security_group_id" {
  description = "ID of the Lambda security group"
  value       = aws_security_group.lambda_sg.id
}

output "aurora_security_group_id" {
  description = "ID of the Aurora security group"
  value       = aws_security_group.aurora_sg.id
}

output "vpc_endpoint_security_group_id" {
  description = "ID of the VPC endpoint security group"
  value       = aws_security_group.vpc_endpoint_sg.id
}

# Aurora Outputs
output "aurora_cluster_endpoint" {
  description = "Endpoint of the Aurora cluster"
  value       = aws_rds_cluster.aurora_cluster.endpoint
}

output "aurora_cluster_reader_endpoint" {
  description = "Reader endpoint of the Aurora cluster"
  value       = aws_rds_cluster.aurora_cluster.reader_endpoint
}

output "aurora_cluster_arn" {
  description = "ARN of the Aurora cluster"
  value       = aws_rds_cluster.aurora_cluster.arn
}

output "aurora_cluster_port" {
  description = "Port of the Aurora cluster"
  value       = aws_rds_cluster.aurora_cluster.port
}

output "aurora_database_name" {
  description = "Name of the database"
  value       = aws_rds_cluster.aurora_cluster.database_name
}

output "aurora_master_username" {
  description = "Master username for the database"
  value       = aws_rds_cluster.aurora_cluster.master_username
}

output "db_secret_arn" {
  description = "ARN of the database password secret"
  value       = aws_secretsmanager_secret.db_password.arn
}

output "db_secret_id" {
  description = "ID of the database password secret"
  value       = aws_secretsmanager_secret.db_password.id
}

# Bastion Outputs
output "bastion_instance_id" {
  description = "Instance ID of the database bastion"
  value       = aws_instance.bastion.id
}

output "bastion_public_ip" {
  description = "Public IP of the database bastion"
  value       = aws_instance.bastion.public_ip
}

output "bastion_security_group_id" {
  description = "Security group ID of the bastion"
  value       = aws_security_group.bastion_sg.id
}

# IAM Outputs
output "grafana_access_key_id" {
  description = "Access key ID for Grafana CloudWatch integration"
  value       = aws_iam_access_key.grafana_cloudwatch_key.id
}

output "grafana_secret_access_key" {
  description = "Secret access key for Grafana CloudWatch integration"
  value       = aws_iam_access_key.grafana_cloudwatch_key.secret
  sensitive   = true
}

output "cloudwatch_cli_access_key_id" {
  description = "Access key ID for CloudWatch CLI access"
  value       = aws_iam_access_key.cloudwatch_cli_key.id
}

output "cloudwatch_cli_secret_access_key" {
  description = "Secret access key for CloudWatch CLI access"
  value       = aws_iam_access_key.cloudwatch_cli_key.secret
  sensitive   = true
}

# Convenience output for database access instructions
output "database_access_instructions" {
  description = "Instructions for accessing the database via bastion"
  value       = <<-EOT
    Shared Database Access via Bastion
    ====================================

    Step 1: SSH to the bastion
    ---------------------------
    ssh ec2-user@${aws_instance.bastion.public_ip}

    Or via AWS Systems Manager:
    aws ssm start-session --target ${aws_instance.bastion.id}


    Step 2: Connect to the database
    --------------------------------
    Get credentials from Secrets Manager (run locally):
    aws secretsmanager get-secret-value --secret-id ${aws_secretsmanager_secret.db_password.id} --query SecretString --output text | jq -r '.username, .password'

    Then on the bastion, connect to appropriate schema:

    For PRODUCTION:
    PGPASSWORD='<password>' psql -h ${aws_rds_cluster.aurora_cluster.endpoint} -U ${var.db_username} -d ${var.db_name} -c "SET search_path TO production;"

    For STAGING:
    PGPASSWORD='<password>' psql -h ${aws_rds_cluster.aurora_cluster.endpoint} -U ${var.db_username} -d ${var.db_name} -c "SET search_path TO staging;"


    Database Connection Details:
    ----------------------------
    Endpoint: ${aws_rds_cluster.aurora_cluster.endpoint}
    Port: 5432
    Database: ${var.db_name}
    Username: ${var.db_username}
    Schemas: production, staging
  EOT
}

output "database_connection_info" {
  description = "Database connection information (use via bastion)"
  value = {
    endpoint = aws_rds_cluster.aurora_cluster.endpoint
    port     = 5432
    database = var.db_name
    username = var.db_username
  }
}

# AWS Account/Region info
output "aws_account_id" {
  description = "AWS Account ID"
  value       = data.aws_caller_identity.current.account_id
}

output "aws_region" {
  description = "AWS Region"
  value       = data.aws_region.current.name
}
