# Observability Module Outputs

output "loki_forwarder_function_arn" {
  description = "ARN of the Loki forwarder Lambda function"
  value       = aws_lambda_function.loki_forwarder.arn
}

output "loki_forwarder_function_name" {
  description = "Name of the Loki forwarder Lambda function"
  value       = aws_lambda_function.loki_forwarder.function_name
}

output "bedrock_processor_log_group_name" {
  description = "Name of the bedrock processor CloudWatch log group"
  value       = aws_cloudwatch_log_group.bedrock_processor_logs.name
}

output "usda_mcp_log_group_name" {
  description = "Name of the USDA MCP CloudWatch log group"
  value       = aws_cloudwatch_log_group.usda_mcp_logs.name
}
