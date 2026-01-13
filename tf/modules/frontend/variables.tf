# Frontend Module Variables

variable "environment" {
  description = "Environment name (prod, staging)"
  type        = string
}

variable "project_name" {
  description = "Project name for resource naming"
  type        = string
  default     = "nutrits"
}

variable "domain_name" {
  description = "Domain name for the frontend"
  type        = string
}
