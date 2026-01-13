resource "aws_lambda_function" "bedrock_processor" {
  filename         = "${path.module}/lambda_function.zip"
  function_name    = "${var.project_name}-${var.environment}-bedrock-processor"
  role            = aws_iam_role.bedrock_lambda_role.arn
  handler         = "bootstrap"
  runtime         = "provided.al2023"
  timeout         = 120
  memory_size     = 512
  source_code_hash = filebase64sha256("${path.module}/lambda_function.zip")

  vpc_config {
    subnet_ids         = aws_subnet.private[*].id
    security_group_ids = [aws_security_group.lambda_sg.id]
  }

  environment {
    variables = {
      DB_HOST          = aws_rds_cluster.aurora_cluster.endpoint
      DB_NAME          = aws_rds_cluster.aurora_cluster.database_name
      DB_USER          = aws_rds_cluster.aurora_cluster.master_username
      DB_PORT          = aws_rds_cluster.aurora_cluster.port
      DB_SECRET_ARN    = aws_secretsmanager_secret.db_password.arn
      BEDROCK_MODEL_ID = "us.anthropic.claude-sonnet-4-5-20250929-v1:0"

      JWT_SECRET          = var.jwt_secret
      AWS_ACCOUNT_ID      = data.aws_caller_identity.current.account_id
      PROJECT_NAME        = var.project_name
      AGENT_INSTRUCTION   = var.agent_instruction
      JOBS_TABLE_NAME     = aws_dynamodb_table.jobs.name
      INVITE_CODE         = var.invite_code
      CORS_ALLOWED_ORIGIN = var.cors_allowed_origin
      DB_SCHEMA           = var.db_schema
    }
  }

  depends_on = [
    aws_iam_role_policy_attachment.lambda_basic_execution,
    aws_iam_role_policy_attachment.lambda_vpc_execution,
  ]
}

# USDA MCP Lambda Function (no VPC - only calls external API)
resource "aws_lambda_function" "usda_mcp" {
  filename         = "${path.module}/usda_mcp_function.zip"
  function_name    = "${var.project_name}-${var.environment}-usda-nutrition-mcp"
  role            = aws_iam_role.usda_mcp_lambda_role.arn
  handler         = "bootstrap"
  runtime         = "provided.al2023"
  timeout         = 30
  memory_size     = 256
  source_code_hash = filebase64sha256("${path.module}/usda_mcp_function.zip")

  environment {
    variables = {
      USDA_API_KEY = var.usda_api_key
    }
  }

  depends_on = [
    aws_iam_role_policy_attachment.usda_mcp_lambda_basic_execution,
  ]
}

# IAM Role for USDA MCP Lambda
resource "aws_iam_role" "usda_mcp_lambda_role" {
  name = "${var.project_name}-${var.environment}-usda-mcp-lambda-role"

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

resource "aws_iam_role_policy_attachment" "usda_mcp_lambda_basic_execution" {
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
  role       = aws_iam_role.usda_mcp_lambda_role.name
}

# Allow Bedrock to invoke the USDA MCP Lambda function
# Inline agents use ARN pattern: arn:aws:bedrock:{region}:{account}:agent-alias/INLINE_AGENT/*
resource "aws_lambda_permission" "allow_bedrock" {
  statement_id  = "AllowBedrockInvoke"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.usda_mcp.function_name
  principal     = "bedrock.amazonaws.com"
  source_arn    = "arn:aws:bedrock:${var.aws_region}:${data.aws_caller_identity.current.account_id}:agent-alias/*"
}

resource "aws_iam_role_policy" "lambda_rds_policy" {
  name = "${var.project_name}-${var.environment}-lambda-rds-policy"
  role = aws_iam_role.bedrock_lambda_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "rds:DescribeDBClusters",
          "rds:DescribeDBInstances"
        ]
        Resource = [
          aws_rds_cluster.aurora_cluster.arn,
          "arn:aws:rds:${var.aws_region}:${data.aws_caller_identity.current.account_id}:cluster-instance:${var.project_name}-*"
        ]
      },
      {
        Effect = "Allow"
        Action = [
          "secretsmanager:GetSecretValue"
        ]
        Resource = aws_secretsmanager_secret.db_password.arn
      }
    ]
  })
}
