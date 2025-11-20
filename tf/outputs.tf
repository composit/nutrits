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

output "eic_endpoint_id" {
  description = "ID of the EC2 Instance Connect Endpoint"
  value       = aws_ec2_instance_connect_endpoint.main.id
}

output "aurora_instance_endpoint" {
  description = "Endpoint of the Aurora instance"
  value       = aws_rds_cluster_instance.aurora_instance.endpoint
}

output "aurora_instance_id" {
  description = "Identifier of the Aurora instance"
  value       = aws_rds_cluster_instance.aurora_instance.identifier
}

output "aurora_security_group_id" {
  description = "Security group ID for Aurora"
  value       = aws_security_group.aurora_sg.id
}

output "db_subnet_ids" {
  description = "Subnet IDs for the database"
  value       = aws_db_subnet_group.aurora_subnet_group.subnet_ids
}

output "bastion_instance_id" {
  description = "Instance ID of the bastion host"
  value       = aws_instance.bastion.id
}