# Observability Module Variables

variable "environment" {
  description = "Environment name (prod, staging)"
  type        = string
}

variable "project_name" {
  description = "Project name for resource naming"
  type        = string
  default     = "nutrits"
}

variable "grafana_loki_url" {
  description = "Grafana Cloud Loki endpoint URL"
  type        = string
  sensitive   = true
}

variable "grafana_loki_username" {
  description = "Grafana Cloud Loki username"
  type        = string
  sensitive   = true
}

variable "grafana_loki_api_key" {
  description = "Grafana Cloud Loki API key"
  type        = string
  sensitive   = true
}

variable "loki_forwarder_source_path" {
  description = "Path to the Loki forwarder Lambda zip"
  type        = string
}

variable "bedrock_processor_function_name" {
  description = "Name of the bedrock processor Lambda function"
  type        = string
}

variable "usda_mcp_function_name" {
  description = "Name of the USDA MCP Lambda function"
  type        = string
}

variable "api_gateway_log_group_arn" {
  description = "ARN of the API Gateway CloudWatch log group"
  type        = string
}

variable "api_gateway_log_group_name" {
  description = "Name of the API Gateway CloudWatch log group"
  type        = string
}
