# Production Environment Outputs

# App outputs
output "lambda_function_arn" {
  description = "ARN of the Lambda function"
  value       = module.app.lambda_function_arn
}

output "lambda_function_name" {
  description = "Name of the Lambda function"
  value       = module.app.lambda_function_name
}

output "api_gateway_url" {
  description = "Base URL of the API Gateway"
  value       = module.app.api_gateway_url
}

output "api_endpoints" {
  description = "API endpoints"
  value       = module.app.api_endpoints
}

# Frontend outputs
output "s3_bucket_name" {
  description = "Name of the S3 bucket hosting the frontend"
  value       = module.frontend.s3_bucket_name
}

output "cloudfront_distribution_id" {
  description = "ID of the CloudFront distribution"
  value       = module.frontend.cloudfront_distribution_id
}

output "website_url" {
  description = "URL of the website"
  value       = module.frontend.website_url
}

output "acm_certificate_validation_records" {
  description = "DNS validation records for ACM certificate"
  value       = module.frontend.acm_certificate_validation_records
}

# Shared infrastructure references
output "vpc_id" {
  description = "ID of the shared VPC"
  value       = data.terraform_remote_state.shared.outputs.vpc_id
}

output "aurora_cluster_endpoint" {
  description = "Endpoint of the shared Aurora cluster"
  value       = data.terraform_remote_state.shared.outputs.aurora_cluster_endpoint
}

output "bastion_public_ip" {
  description = "Public IP of the shared bastion"
  value       = data.terraform_remote_state.shared.outputs.bastion_public_ip
}

output "database_access_instructions" {
  description = "Instructions for accessing the database"
  value       = data.terraform_remote_state.shared.outputs.database_access_instructions
}

# Deployment info
output "deployment_info" {
  description = "Deployment information"
  value = {
    environment     = var.environment
    frontend_url    = module.frontend.website_url
    api_url         = module.app.api_gateway_url
    s3_bucket       = module.frontend.s3_bucket_name
    cloudfront_id   = module.frontend.cloudfront_distribution_id
    db_schema       = var.db_schema
  }
}
