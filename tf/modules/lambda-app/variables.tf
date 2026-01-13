# Lambda App Module Variables

variable "environment" {
  description = "Environment name (prod, staging)"
  type        = string
}

variable "project_name" {
  description = "Project name for resource naming"
  type        = string
  default     = "nutrits"
}

variable "aws_region" {
  description = "AWS region"
  type        = string
  default     = "us-east-1"
}

variable "aws_account_id" {
  description = "AWS Account ID"
  type        = string
}

# VPC Configuration (from shared infrastructure)
variable "vpc_id" {
  description = "ID of the shared VPC"
  type        = string
}

variable "private_subnet_ids" {
  description = "IDs of the private subnets"
  type        = list(string)
}

variable "lambda_security_group_id" {
  description = "ID of the Lambda security group"
  type        = string
}

# Database Configuration
variable "aurora_endpoint" {
  description = "Aurora cluster endpoint"
  type        = string
}

variable "aurora_port" {
  description = "Aurora cluster port"
  type        = number
  default     = 5432
}

variable "aurora_database_name" {
  description = "Aurora database name"
  type        = string
}

variable "aurora_username" {
  description = "Aurora master username"
  type        = string
}

variable "aurora_cluster_arn" {
  description = "Aurora cluster ARN"
  type        = string
}

variable "db_secret_arn" {
  description = "ARN of the database password secret"
  type        = string
}

variable "db_schema" {
  description = "Database schema for this environment"
  type        = string
}

# Application Configuration
variable "jwt_secret" {
  description = "Secret for JWT token signing"
  type        = string
  sensitive   = true
}

variable "invite_code" {
  description = "Invite code for user registration"
  type        = string
  sensitive   = true
}

variable "cors_allowed_origin" {
  description = "Allowed origin for CORS"
  type        = string
}

variable "usda_api_key" {
  description = "USDA Food Data Central API key"
  type        = string
  sensitive   = true
}

variable "bedrock_model_id" {
  description = "Bedrock model ID to use"
  type        = string
  default     = "us.anthropic.claude-sonnet-4-5-20250929-v1:0"
}

variable "agent_instruction" {
  description = "Instructions for the Bedrock inline agent"
  type        = string
  default     = <<-EOT
    You are a nutrition analysis agent with access to the USDA Food Data Central database.
    Analyze meal descriptions and provide accurate nutritional information using the available tools.

    IMPORTANT: If a getFoodDetails call fails or times out, try ONE alternative approach:
    - Search for a simpler or more generic version of the food (e.g., "chicken" instead of "grilled chicken breast")
    - Use a different fdcId from the search results
    Do not retry more than once. If the second attempt also fails, provide an estimate based on common nutritional values and note that exact data was unavailable.
  EOT
}

# Lambda source paths
variable "lambda_source_path" {
  description = "Path to the main Lambda function zip"
  type        = string
}

variable "usda_mcp_source_path" {
  description = "Path to the USDA MCP Lambda function zip"
  type        = string
}
