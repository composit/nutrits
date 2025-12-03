output "lambda_function_arn" {
  description = "ARN of the Lambda function"
  value       = aws_lambda_function.bedrock_processor.arn
}

output "lambda_function_name" {
  description = "Name of the Lambda function"
  value       = aws_lambda_function.bedrock_processor.function_name
}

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

output "db_secret_arn" {
  description = "ARN of the database password secret"
  value       = aws_secretsmanager_secret.db_password.arn
}

output "vpc_id" {
  description = "ID of the VPC"
  value       = aws_vpc.main.id
}

output "private_subnet_ids" {
  description = "IDs of the private subnets"
  value       = aws_subnet.private[*].id
}

output "public_subnet_ids" {
  description = "IDs of the public subnets"
  value       = aws_subnet.public[*].id
}

output "api_gateway_url" {
  description = "Base URL of the API Gateway"
  value       = aws_api_gateway_stage.prod.invoke_url
}

output "api_endpoints" {
  description = "API endpoints"
  value = {
    analyze_meal = "${aws_api_gateway_stage.prod.invoke_url}/analyze-meal"
    meals        = "${aws_api_gateway_stage.prod.invoke_url}/meals"
    register     = "${aws_api_gateway_stage.prod.invoke_url}/register"
    login        = "${aws_api_gateway_stage.prod.invoke_url}/login"
    chat_meals   = "${aws_api_gateway_stage.prod.invoke_url}/chat-meals"
  }
}

# Frontend infrastructure outputs
output "s3_bucket_name" {
  description = "Name of the S3 bucket hosting the frontend"
  value       = aws_s3_bucket.frontend.bucket
}

output "s3_bucket_arn" {
  description = "ARN of the S3 bucket hosting the frontend"
  value       = aws_s3_bucket.frontend.arn
}

output "cloudfront_distribution_id" {
  description = "ID of the CloudFront distribution"
  value       = aws_cloudfront_distribution.frontend.id
}

output "cloudfront_distribution_arn" {
  description = "ARN of the CloudFront distribution"
  value       = aws_cloudfront_distribution.frontend.arn
}

output "website_url" {
  description = "URL of the website"
  value       = "https://nutrits.composition9.com"
}

output "acm_certificate_arn" {
  description = "ARN of the ACM certificate for CloudFront"
  value       = aws_acm_certificate.frontend.arn
}

output "acm_certificate_validation_records" {
  description = "DNS validation records for ACM certificate"
  value = [
    for record in aws_acm_certificate.frontend.domain_validation_options : {
      name  = record.resource_record_name
      type  = record.resource_record_type
      value = record.resource_record_value
    }
  ]
}

output "frontend_deploy_access_key_id" {
  description = "Access key ID for frontend deployment (stored in SSM)"
  value       = aws_iam_access_key.frontend_deploy.id
  sensitive   = true
}

output "deployment_info" {
  description = "Deployment information"
  value = {
    frontend_url    = "https://nutrits.composition9.com"
    api_url         = aws_api_gateway_stage.prod.invoke_url
    s3_bucket       = aws_s3_bucket.frontend.bucket
    cloudfront_id   = aws_cloudfront_distribution.frontend.id
  }
}

# Bastion outputs
output "bastion_instance_id" {
  description = "Instance ID of the database bastion"
  value       = aws_instance.bastion.id
}

output "bastion_public_ip" {
  description = "Public IP of the database bastion"
  value       = aws_instance.bastion.public_ip
}

output "database_access_instructions" {
  description = "Instructions for accessing the database via bastion"
  value       = <<-EOT
    Database Access via Bastion
    ============================

    Step 1: SSH to the bastion
    ---------------------------
    ssh ec2-user@${aws_instance.bastion.public_ip}

    Or via AWS Systems Manager:
    aws ssm start-session --target ${aws_instance.bastion.id}


    Step 2: Connect to the database
    --------------------------------
    Get credentials from Secrets Manager (run locally):
    aws secretsmanager get-secret-value --secret-id ${aws_secretsmanager_secret.db_password.id} --query SecretString --output text | jq -r '.username, .password'

    Then on the bastion, run:
    psql -h ${aws_rds_cluster.aurora_cluster.endpoint} -U ${var.db_username} -d ${var.db_name}
    # Enter the password when prompted

    Or use PGPASSWORD:
    PGPASSWORD='<password>' psql -h ${aws_rds_cluster.aurora_cluster.endpoint} -U ${var.db_username} -d ${var.db_name}


    Database Connection Details:
    ----------------------------
    Endpoint: ${aws_rds_cluster.aurora_cluster.endpoint}
    Port: 5432
    Database: ${var.db_name}
    Username: ${var.db_username}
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