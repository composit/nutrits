# Lambda App Module Outputs

output "lambda_function_arn" {
  description = "ARN of the main Lambda function"
  value       = aws_lambda_function.bedrock_processor.arn
}

output "lambda_function_name" {
  description = "Name of the main Lambda function"
  value       = aws_lambda_function.bedrock_processor.function_name
}

output "usda_mcp_function_arn" {
  description = "ARN of the USDA MCP Lambda function"
  value       = aws_lambda_function.usda_mcp.arn
}

output "usda_mcp_function_name" {
  description = "Name of the USDA MCP Lambda function"
  value       = aws_lambda_function.usda_mcp.function_name
}

output "api_gateway_url" {
  description = "Base URL of the API Gateway"
  value       = aws_api_gateway_stage.main.invoke_url
}

output "api_gateway_id" {
  description = "ID of the API Gateway"
  value       = aws_api_gateway_rest_api.nutrits_api.id
}

output "api_gateway_execution_arn" {
  description = "Execution ARN of the API Gateway"
  value       = aws_api_gateway_rest_api.nutrits_api.execution_arn
}

output "api_endpoints" {
  description = "API endpoints"
  value = {
    analyze_meal = "${aws_api_gateway_stage.main.invoke_url}/analyze-meal"
    meals        = "${aws_api_gateway_stage.main.invoke_url}/meals"
    register     = "${aws_api_gateway_stage.main.invoke_url}/register"
    login        = "${aws_api_gateway_stage.main.invoke_url}/login"
    chat_meals   = "${aws_api_gateway_stage.main.invoke_url}/chat-meals"
  }
}

output "dynamodb_table_name" {
  description = "Name of the DynamoDB jobs table"
  value       = aws_dynamodb_table.jobs.name
}

output "dynamodb_table_arn" {
  description = "ARN of the DynamoDB jobs table"
  value       = aws_dynamodb_table.jobs.arn
}

output "api_gateway_log_group_name" {
  description = "Name of the API Gateway CloudWatch log group"
  value       = aws_cloudwatch_log_group.api_gateway_logs.name
}

output "api_gateway_log_group_arn" {
  description = "ARN of the API Gateway CloudWatch log group"
  value       = aws_cloudwatch_log_group.api_gateway_logs.arn
}
