# Production Environment Configuration
# Uses shared infrastructure and instantiates environment-specific modules

terraform {
  required_version = ">= 1.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}

provider "aws" {
  region = var.aws_region
}

# Reference shared infrastructure state
data "terraform_remote_state" "shared" {
  backend = "s3"
  config = {
    bucket = "nutrits-terraform-state"
    key    = "v2/shared/terraform.tfstate"
    region = "us-east-1"
  }
}

# Lambda App Module
module "app" {
  source = "../../modules/lambda-app"

  environment              = var.environment
  project_name             = var.project_name
  aws_region               = var.aws_region
  aws_account_id           = data.terraform_remote_state.shared.outputs.aws_account_id
  vpc_id                   = data.terraform_remote_state.shared.outputs.vpc_id
  private_subnet_ids       = data.terraform_remote_state.shared.outputs.private_subnet_ids
  lambda_security_group_id = data.terraform_remote_state.shared.outputs.lambda_security_group_id
  aurora_endpoint          = data.terraform_remote_state.shared.outputs.aurora_cluster_endpoint
  aurora_port              = data.terraform_remote_state.shared.outputs.aurora_cluster_port
  aurora_database_name     = data.terraform_remote_state.shared.outputs.aurora_database_name
  aurora_username          = data.terraform_remote_state.shared.outputs.aurora_master_username
  aurora_cluster_arn       = data.terraform_remote_state.shared.outputs.aurora_cluster_arn
  db_secret_arn            = data.terraform_remote_state.shared.outputs.db_secret_arn
  db_schema                = var.db_schema
  jwt_secret               = var.jwt_secret
  invite_code              = var.invite_code
  cors_allowed_origin      = var.cors_allowed_origin
  usda_api_key             = var.usda_api_key
  lambda_source_path       = "${path.module}/../../lambda_function.zip"
  usda_mcp_source_path     = "${path.module}/../../usda_mcp_function.zip"
}

# Frontend Module
module "frontend" {
  source = "../../modules/frontend"

  environment  = var.environment
  project_name = var.project_name
  domain_name  = var.domain_name
}

# Observability Module
module "observability" {
  source = "../../modules/observability"

  environment                     = var.environment
  project_name                    = var.project_name
  grafana_loki_url                = var.grafana_loki_url
  grafana_loki_username           = var.grafana_loki_username
  grafana_loki_api_key            = var.grafana_loki_api_key
  loki_forwarder_source_path      = "${path.module}/../../loki_forwarder.zip"
  bedrock_processor_function_name = module.app.lambda_function_name
  usda_mcp_function_name          = module.app.usda_mcp_function_name
  api_gateway_log_group_arn       = module.app.api_gateway_log_group_arn
  api_gateway_log_group_name      = module.app.api_gateway_log_group_name
}
