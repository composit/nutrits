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
  value       = "${aws_api_gateway_deployment.nutrits_deployment.invoke_url}"
}

output "api_endpoints" {
  description = "API endpoints"
  value = {
    analyze_meal = "${aws_api_gateway_deployment.nutrits_deployment.invoke_url}/analyze-meal"
    meals        = "${aws_api_gateway_deployment.nutrits_deployment.invoke_url}/meals"
  }
}