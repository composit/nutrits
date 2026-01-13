# Observability Module
# Contains: Loki forwarder Lambda, CloudWatch log groups, log subscriptions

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

# Permission for CloudWatch Logs to invoke the Loki forwarder (Lambda logs)
resource "aws_lambda_permission" "allow_cloudwatch_logs_lambda" {
  statement_id  = "AllowExecutionFromCloudWatchLogsLambda"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.loki_forwarder.function_name
  principal     = "logs.amazonaws.com"
  source_arn    = "${aws_cloudwatch_log_group.bedrock_processor_logs.arn}:*"
}

# Permission for CloudWatch Logs to invoke the Loki forwarder (API Gateway logs)
resource "aws_lambda_permission" "allow_cloudwatch_logs_api_gateway" {
  statement_id  = "AllowExecutionFromCloudWatchLogsAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.loki_forwarder.function_name
  principal     = "logs.amazonaws.com"
  source_arn    = "${var.api_gateway_log_group_arn}:*"
}

# Permission for CloudWatch Logs to invoke the Loki forwarder (USDA MCP logs)
resource "aws_lambda_permission" "allow_cloudwatch_logs_usda_mcp" {
  statement_id  = "AllowExecutionFromCloudWatchLogsUSDAMCP"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.loki_forwarder.function_name
  principal     = "logs.amazonaws.com"
  source_arn    = "${aws_cloudwatch_log_group.usda_mcp_logs.arn}:*"
}

# CloudWatch Logs subscription filter for Lambda logs
resource "aws_cloudwatch_log_subscription_filter" "lambda_to_loki" {
  name            = "${var.project_name}-${var.environment}-lambda-to-loki"
  log_group_name  = aws_cloudwatch_log_group.bedrock_processor_logs.name
  filter_pattern  = ""
  destination_arn = aws_lambda_function.loki_forwarder.arn

  depends_on = [aws_lambda_permission.allow_cloudwatch_logs_lambda]
}

# CloudWatch Logs subscription filter for API Gateway logs
resource "aws_cloudwatch_log_subscription_filter" "api_gateway_to_loki" {
  name            = "${var.project_name}-${var.environment}-api-gateway-to-loki"
  log_group_name  = var.api_gateway_log_group_name
  filter_pattern  = ""
  destination_arn = aws_lambda_function.loki_forwarder.arn

  depends_on = [aws_lambda_permission.allow_cloudwatch_logs_api_gateway]
}

# CloudWatch Logs subscription filter for USDA MCP logs
resource "aws_cloudwatch_log_subscription_filter" "usda_mcp_to_loki" {
  name            = "${var.project_name}-${var.environment}-usda-mcp-to-loki"
  log_group_name  = aws_cloudwatch_log_group.usda_mcp_logs.name
  filter_pattern  = ""
  destination_arn = aws_lambda_function.loki_forwarder.arn

  depends_on = [aws_lambda_permission.allow_cloudwatch_logs_usda_mcp]
}
