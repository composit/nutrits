variable "aws_region" {
  description = "AWS region for all resources"
  type        = string
  default     = "us-east-1"
}

variable "project_name" {
  description = "Name of the project, used for resource naming"
  type        = string
  default     = "nutrits"
}

variable "environment" {
  description = "Environment name (e.g., dev, staging, prod)"
  type        = string
  default     = "prod"
}

variable "domain_name" {
  description = "Primary domain for the environment (e.g., nutrits.composition9.com)"
  type        = string
  default     = "nutrits.composition9.com"
}

variable "db_schema" {
  description = "PostgreSQL schema for data isolation between environments"
  type        = string
  default     = "public"
}

variable "vpc_cidr" {
  description = "CIDR block for VPC"
  type        = string
  default     = "10.0.0.0/16"
}

variable "availability_zones" {
  description = "List of availability zones"
  type        = list(string)
  default     = ["us-east-1a"]
}

variable "db_name" {
  description = "Name of the database"
  type        = string
  default     = "nutritsdb"
}

variable "db_username" {
  description = "Username for the database"
  type        = string
  default     = "dbadmin"
}

variable "skip_final_snapshot" {
  description = "Skip final snapshot when destroying RDS cluster"
  type        = bool
  default     = true
}

variable "db_password" {
  description = "Password for the database (retrieve from pass password manager)"
  type        = string
  sensitive   = true
}

variable "jwt_secret" {
  description = "Secret key for JWT token signing"
  type        = string
  sensitive   = true
}

variable "usda_api_key" {
  description = "API key for USDA Food Data Central"
  type        = string
  sensitive   = true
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

variable "invite_code" {
  description = "Invite code required for user registration"
  type        = string
  sensitive   = true
}

variable "cors_allowed_origin" {
  description = "Allowed origin for CORS (e.g., https://nutrits.com)"
  type        = string
  default     = "https://nutrits.composition9.com"
}
