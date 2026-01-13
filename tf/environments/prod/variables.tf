# Production Environment Variables

variable "environment" {
  description = "Environment name"
  type        = string
  default     = "prod"
}

variable "project_name" {
  description = "Project name"
  type        = string
  default     = "nutrits"
}

variable "aws_region" {
  description = "AWS region"
  type        = string
  default     = "us-east-1"
}

variable "domain_name" {
  description = "Domain name for the frontend"
  type        = string
}

variable "db_schema" {
  description = "Database schema for this environment"
  type        = string
  default     = "production"
}

variable "cors_allowed_origin" {
  description = "Allowed origin for CORS"
  type        = string
}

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

variable "usda_api_key" {
  description = "USDA Food Data Central API key"
  type        = string
  sensitive   = true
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
