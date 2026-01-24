# Observability Module
# Contains: Loki forwarder Lambda, CloudWatch log groups, log subscriptions

# ============================================================================
# Local Variables for Log Subscriptions
# ============================================================================

locals {
  # Map of log subscriptions for Loki forwarding
  log_subscriptions = {
    lambda = {
      name_suffix    = "lambda"
      log_group_name = aws_cloudwatch_log_group.bedrock_processor_logs.name
      log_group_arn  = aws_cloudwatch_log_group.bedrock_processor_logs.arn
    }
    api_gateway = {
      name_suffix    = "api-gateway"
      log_group_name = var.api_gateway_log_group_name
      log_group_arn  = var.api_gateway_log_group_arn
    }
    usda_mcp = {
      name_suffix    = "usda-mcp"
      log_group_name = aws_cloudwatch_log_group.usda_mcp_logs.name
      log_group_arn  = aws_cloudwatch_log_group.usda_mcp_logs.arn
    }
  }
}

# ============================================================================
# IAM and Lambda
# ============================================================================

# IAM role for Loki forwarder Lambda
resource "aws_iam_role" "loki_forwarder_role" {
  name = "${var.project_name}-${var.environment}-loki-forwarder-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Action = "sts:AssumeRole"
        Effect = "Allow"
        Principal = {
          Service = "lambda.amazonaws.com"
        }
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "loki_forwarder_basic_execution" {
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
  role       = aws_iam_role.loki_forwarder_role.name
}

# Loki forwarder Lambda function
resource "aws_lambda_function" "loki_forwarder" {
  filename         = var.loki_forwarder_source_path
  function_name    = "${var.project_name}-${var.environment}-loki-forwarder"
  role             = aws_iam_role.loki_forwarder_role.arn
  handler          = "loki_forwarder.handler"
  runtime          = "python3.12"
  timeout          = 30
  memory_size      = 128
  source_code_hash = filebase64sha256(var.loki_forwarder_source_path)

  environment {
    variables = {
      LOKI_URL      = var.grafana_loki_url
      LOKI_USERNAME = var.grafana_loki_username
      LOKI_API_KEY  = var.grafana_loki_api_key
      ENVIRONMENT   = var.environment
    }
  }
}

# CloudWatch log group for bedrock_processor Lambda
resource "aws_cloudwatch_log_group" "bedrock_processor_logs" {
  name              = "/aws/lambda/${var.bedrock_processor_function_name}"
  retention_in_days = 14
}

# CloudWatch log group for USDA MCP Lambda
resource "aws_cloudwatch_log_group" "usda_mcp_logs" {
  name              = "/aws/lambda/${var.usda_mcp_function_name}"
  retention_in_days = 14
}

# Permission for CloudWatch Logs to invoke the Loki forwarder (consolidated with for_each)
resource "aws_lambda_permission" "allow_cloudwatch_logs" {
  for_each      = local.log_subscriptions
  statement_id  = "AllowExecutionFromCloudWatchLogs${title(replace(each.key, "_", ""))}"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.loki_forwarder.function_name
  principal     = "logs.amazonaws.com"
  source_arn    = "${each.value.log_group_arn}:*"
}

# CloudWatch Logs subscription filters (consolidated with for_each)
resource "aws_cloudwatch_log_subscription_filter" "to_loki" {
  for_each        = local.log_subscriptions
  name            = "${var.project_name}-${var.environment}-${each.value.name_suffix}-to-loki"
  log_group_name  = each.value.log_group_name
  filter_pattern  = ""
  destination_arn = aws_lambda_function.loki_forwarder.arn

  depends_on = [aws_lambda_permission.allow_cloudwatch_logs]
}
