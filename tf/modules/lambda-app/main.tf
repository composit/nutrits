# Lambda App Module
# Contains: Lambda functions, API Gateway, DynamoDB, and related IAM roles

# ============================================================================
# DynamoDB Table for async job tracking
# ============================================================================

resource "aws_dynamodb_table" "jobs" {
  name         = "${var.project_name}-${var.environment}-jobs"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "job_id"

  attribute {
    name = "job_id"
    type = "S"
  }

  attribute {
    name = "user_id"
    type = "N"
  }

  global_secondary_index {
    name            = "user_id-index"
    hash_key        = "user_id"
    projection_type = "ALL"
  }

  ttl {
    attribute_name = "expires_at"
    enabled        = true
  }

  tags = {
    Name        = "${var.project_name}-${var.environment}-jobs"
    Environment = var.environment
    Project     = var.project_name
  }
}

# ============================================================================
# IAM Roles and Policies
# ============================================================================

# IAM Role for main Lambda
resource "aws_iam_role" "bedrock_lambda_role" {
  name = "${var.project_name}-${var.environment}-bedrock-lambda-role"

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

resource "aws_iam_role_policy" "bedrock_invoke_policy" {
  name = "${var.project_name}-${var.environment}-bedrock-invoke-policy"
  role = aws_iam_role.bedrock_lambda_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "bedrock:InvokeModel",
          "bedrock:InvokeModelWithResponseStream"
        ]
        Resource = "*"
      },
      {
        Effect = "Allow"
        Action = [
          "bedrock:InvokeInlineAgent",
          "bedrock:GetFoundationModel",
          "bedrock:GetInferenceProfile",
          "bedrock:ListFoundationModels"
        ]
        Resource = "*"
      },
      {
        Effect   = "Allow"
        Action   = ["lambda:InvokeFunction"]
        Resource = aws_lambda_function.usda_mcp.arn
      },
      # Allow Lambda to invoke itself for async meal processing
      {
        Effect   = "Allow"
        Action   = ["lambda:InvokeFunction"]
        Resource = aws_lambda_function.bedrock_processor.arn
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "lambda_basic_execution" {
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
  role       = aws_iam_role.bedrock_lambda_role.name
}

resource "aws_iam_role_policy_attachment" "lambda_vpc_execution" {
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"
  role       = aws_iam_role.bedrock_lambda_role.name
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
          var.aurora_cluster_arn,
          "arn:aws:rds:${var.aws_region}:${var.aws_account_id}:cluster-instance:${var.project_name}-*"
        ]
      },
      {
        Effect   = "Allow"
        Action   = ["secretsmanager:GetSecretValue"]
        Resource = var.db_secret_arn
      }
    ]
  })
}

resource "aws_iam_role_policy" "lambda_dynamodb_policy" {
  name = "${var.project_name}-${var.environment}-lambda-dynamodb-policy"
  role = aws_iam_role.bedrock_lambda_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "dynamodb:PutItem",
          "dynamodb:GetItem",
          "dynamodb:UpdateItem",
          "dynamodb:Query"
        ]
        Resource = [
          aws_dynamodb_table.jobs.arn,
          "${aws_dynamodb_table.jobs.arn}/index/*"
        ]
      }
    ]
  })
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

# IAM Role for API Gateway CloudWatch logging
resource "aws_iam_role" "api_gateway_cloudwatch_role" {
  name = "${var.project_name}-${var.environment}-api-gateway-cloudwatch-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Action = "sts:AssumeRole"
        Effect = "Allow"
        Principal = {
          Service = "apigateway.amazonaws.com"
        }
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "api_gateway_cloudwatch" {
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonAPIGatewayPushToCloudWatchLogs"
  role       = aws_iam_role.api_gateway_cloudwatch_role.name
}

# ============================================================================
# Lambda Functions
# ============================================================================

resource "aws_lambda_function" "bedrock_processor" {
  filename         = var.lambda_source_path
  function_name    = "${var.project_name}-${var.environment}-bedrock-processor"
  role             = aws_iam_role.bedrock_lambda_role.arn
  handler          = "bootstrap"
  runtime          = "provided.al2023"
  timeout          = 120
  memory_size      = 512
  source_code_hash = filebase64sha256(var.lambda_source_path)

  vpc_config {
    subnet_ids         = var.private_subnet_ids
    security_group_ids = [var.lambda_security_group_id]
  }

  environment {
    variables = {
      DB_HOST             = var.aurora_endpoint
      DB_NAME             = var.aurora_database_name
      DB_USER             = var.aurora_username
      DB_PORT             = var.aurora_port
      DB_SECRET_ARN       = var.db_secret_arn
      DB_SCHEMA           = var.db_schema
      BEDROCK_MODEL_ID    = var.bedrock_model_id
      JWT_SECRET          = var.jwt_secret
      AWS_ACCOUNT_ID      = var.aws_account_id
      PROJECT_NAME        = var.project_name
      ENVIRONMENT         = var.environment
      AGENT_INSTRUCTION   = var.agent_instruction
      JOBS_TABLE_NAME     = aws_dynamodb_table.jobs.name
      INVITE_CODE         = var.invite_code
      CORS_ALLOWED_ORIGIN = var.cors_allowed_origin
    }
  }

  depends_on = [
    aws_iam_role_policy_attachment.lambda_basic_execution,
    aws_iam_role_policy_attachment.lambda_vpc_execution,
  ]
}

resource "aws_lambda_function" "usda_mcp" {
  filename         = var.usda_mcp_source_path
  function_name    = "${var.project_name}-${var.environment}-usda-nutrition-mcp"
  role             = aws_iam_role.usda_mcp_lambda_role.arn
  handler          = "bootstrap"
  runtime          = "provided.al2023"
  timeout          = 30
  memory_size      = 256
  source_code_hash = filebase64sha256(var.usda_mcp_source_path)

  environment {
    variables = {
      USDA_API_KEY = var.usda_api_key
    }
  }

  depends_on = [
    aws_iam_role_policy_attachment.usda_mcp_lambda_basic_execution,
  ]
}

# Allow Bedrock to invoke the USDA MCP Lambda function
# Inline agents use ARN pattern: arn:aws:bedrock:{region}:{account}:agent-alias/INLINE_AGENT/*
resource "aws_lambda_permission" "allow_bedrock" {
  statement_id  = "AllowBedrockInvoke"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.usda_mcp.function_name
  principal     = "bedrock.amazonaws.com"
  source_arn    = "arn:aws:bedrock:${var.aws_region}:${var.aws_account_id}:agent-alias/*"
}

# ============================================================================
# API Gateway
# ============================================================================

resource "aws_api_gateway_rest_api" "nutrits_api" {
  name        = "${var.project_name}-${var.environment}-api"
  description = "Nutrits meal analysis API"

  endpoint_configuration {
    types = ["REGIONAL"]
  }
}

# CloudWatch log group for API Gateway
resource "aws_cloudwatch_log_group" "api_gateway_logs" {
  name              = "/aws/apigateway/${var.project_name}-${var.environment}-api"
  retention_in_days = 14
}

resource "aws_api_gateway_account" "main" {
  cloudwatch_role_arn = aws_iam_role.api_gateway_cloudwatch_role.arn
}

# API Resources
resource "aws_api_gateway_resource" "analyze_meal" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "analyze-meal"
}

resource "aws_api_gateway_resource" "meals" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "meals"
}

resource "aws_api_gateway_resource" "meals_reanalyze" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_resource.meals.id
  path_part   = "reanalyze"
}

resource "aws_api_gateway_resource" "register" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "register"
}

resource "aws_api_gateway_resource" "login" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "login"
}

resource "aws_api_gateway_resource" "chat_meals" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "chat-meals"
}

resource "aws_api_gateway_resource" "jobs" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "jobs"
}

resource "aws_api_gateway_resource" "user" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "user"
}

resource "aws_api_gateway_resource" "user_goals" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_resource.user.id
  path_part   = "goals"
}

resource "aws_api_gateway_resource" "job_id" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_resource.jobs.id
  path_part   = "{jobId}"
}

# API Methods - POST/GET/DELETE
resource "aws_api_gateway_method" "analyze_meal_post" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.analyze_meal.id
  http_method   = "POST"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "meals_get" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.meals.id
  http_method   = "GET"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "meals_delete" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.meals.id
  http_method   = "DELETE"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "meals_reanalyze_post" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.meals_reanalyze.id
  http_method   = "POST"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "register_post" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.register.id
  http_method   = "POST"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "login_post" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.login.id
  http_method   = "POST"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "chat_meals_post" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.chat_meals.id
  http_method   = "POST"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "job_get" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.job_id.id
  http_method   = "GET"
  authorization = "NONE"

  request_parameters = {
    "method.request.path.jobId" = true
  }
}

resource "aws_api_gateway_method" "user_goals_get" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.user_goals.id
  http_method   = "GET"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "user_goals_put" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.user_goals.id
  http_method   = "PUT"
  authorization = "NONE"
}

# API Integrations
resource "aws_api_gateway_integration" "analyze_meal_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.analyze_meal.id
  http_method             = aws_api_gateway_method.analyze_meal_post.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
  timeout_milliseconds    = 29000 # API Gateway max is 29 seconds
}

resource "aws_api_gateway_integration" "meals_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.meals.id
  http_method             = aws_api_gateway_method.meals_get.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "meals_delete_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.meals.id
  http_method             = aws_api_gateway_method.meals_delete.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "meals_reanalyze_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.meals_reanalyze.id
  http_method             = aws_api_gateway_method.meals_reanalyze_post.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
  timeout_milliseconds    = 29000 # API Gateway max is 29 seconds
}

resource "aws_api_gateway_integration" "register_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.register.id
  http_method             = aws_api_gateway_method.register_post.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "login_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.login.id
  http_method             = aws_api_gateway_method.login_post.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "chat_meals_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.chat_meals.id
  http_method             = aws_api_gateway_method.chat_meals_post.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "job_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.job_id.id
  http_method             = aws_api_gateway_method.job_get.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "user_goals_get_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.user_goals.id
  http_method             = aws_api_gateway_method.user_goals_get.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "user_goals_put_integration" {
  rest_api_id             = aws_api_gateway_rest_api.nutrits_api.id
  resource_id             = aws_api_gateway_resource.user_goals.id
  http_method             = aws_api_gateway_method.user_goals_put.http_method
  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

# Lambda permission for API Gateway
resource "aws_lambda_permission" "api_gateway_lambda" {
  statement_id  = "AllowExecutionFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.bedrock_processor.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_api_gateway_rest_api.nutrits_api.execution_arn}/*/*"
}

# OPTIONS methods for CORS
resource "aws_api_gateway_method" "analyze_meal_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.analyze_meal.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "meals_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.meals.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "meals_reanalyze_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.meals_reanalyze.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "register_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.register.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "login_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.login.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "chat_meals_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.chat_meals.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "job_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.job_id.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_method" "user_goals_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.user_goals.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

# OPTIONS integrations (MOCK)
resource "aws_api_gateway_integration" "analyze_meal_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "meals_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "meals_reanalyze_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals_reanalyze.id
  http_method = aws_api_gateway_method.meals_reanalyze_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "register_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "login_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "chat_meals_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "job_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "user_goals_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_options.http_method
  type        = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

# Method responses for OPTIONS
resource "aws_api_gateway_method_response" "analyze_meal_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "meals_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "meals_reanalyze_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals_reanalyze.id
  http_method = aws_api_gateway_method.meals_reanalyze_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "register_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "login_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "chat_meals_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "job_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

resource "aws_api_gateway_method_response" "user_goals_options_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_options.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = true
    "method.response.header.Access-Control-Allow-Methods" = true
    "method.response.header.Access-Control-Allow-Origin"  = true
  }
}

# Integration responses for OPTIONS
resource "aws_api_gateway_integration_response" "analyze_meal_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_options.http_method
  status_code = aws_api_gateway_method_response.analyze_meal_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'GET,OPTIONS,POST,PUT'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "meals_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_options.http_method
  status_code = aws_api_gateway_method_response.meals_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'DELETE,GET,OPTIONS,POST,PUT'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "meals_reanalyze_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals_reanalyze.id
  http_method = aws_api_gateway_method.meals_reanalyze_options.http_method
  status_code = aws_api_gateway_method_response.meals_reanalyze_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'OPTIONS,POST'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "register_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_options.http_method
  status_code = aws_api_gateway_method_response.register_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'OPTIONS,POST'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "login_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_options.http_method
  status_code = aws_api_gateway_method_response.login_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'OPTIONS,POST'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "chat_meals_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_options.http_method
  status_code = aws_api_gateway_method_response.chat_meals_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'OPTIONS,POST'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "job_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_options.http_method
  status_code = aws_api_gateway_method_response.job_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'GET,OPTIONS'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

resource "aws_api_gateway_integration_response" "user_goals_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_options.http_method
  status_code = aws_api_gateway_method_response.user_goals_options_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token,X-Correlation-ID'"
    "method.response.header.Access-Control-Allow-Methods" = "'GET,PUT,OPTIONS'"
    "method.response.header.Access-Control-Allow-Origin"  = "'${var.cors_allowed_origin}'"
  }
}

# Method responses for actual methods
resource "aws_api_gateway_method_response" "analyze_meal_post_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_post.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "meals_get_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_get.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "meals_delete_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_delete.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "register_post_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_post.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "login_post_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_post.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "chat_meals_post_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_post.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "job_get_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_get.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "user_goals_get_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_get.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

resource "aws_api_gateway_method_response" "user_goals_put_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_put.http_method
  status_code = "200"
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
}

# Integration responses for actual methods
resource "aws_api_gateway_integration_response" "analyze_meal_post_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_post.http_method
  status_code = aws_api_gateway_method_response.analyze_meal_post_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.analyze_meal_integration]
}

resource "aws_api_gateway_integration_response" "meals_get_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_get.http_method
  status_code = aws_api_gateway_method_response.meals_get_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.meals_integration]
}

resource "aws_api_gateway_integration_response" "meals_delete_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_delete.http_method
  status_code = aws_api_gateway_method_response.meals_delete_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.meals_delete_integration]
}

resource "aws_api_gateway_integration_response" "register_post_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_post.http_method
  status_code = aws_api_gateway_method_response.register_post_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.register_integration]
}

resource "aws_api_gateway_integration_response" "login_post_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_post.http_method
  status_code = aws_api_gateway_method_response.login_post_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.login_integration]
}

resource "aws_api_gateway_integration_response" "chat_meals_post_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_post.http_method
  status_code = aws_api_gateway_method_response.chat_meals_post_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.chat_meals_integration]
}

resource "aws_api_gateway_integration_response" "job_get_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_get.http_method
  status_code = aws_api_gateway_method_response.job_get_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.job_integration]
}

resource "aws_api_gateway_integration_response" "user_goals_get_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_get.http_method
  status_code = aws_api_gateway_method_response.user_goals_get_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.user_goals_get_integration]
}

resource "aws_api_gateway_integration_response" "user_goals_put_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.user_goals.id
  http_method = aws_api_gateway_method.user_goals_put.http_method
  status_code = aws_api_gateway_method_response.user_goals_put_response.status_code
  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = "'*'"
  }
  depends_on = [aws_api_gateway_integration.user_goals_put_integration]
}

# API Deployment and Stage
resource "aws_api_gateway_deployment" "nutrits_deployment" {
  depends_on = [
    aws_api_gateway_integration.analyze_meal_integration,
    aws_api_gateway_integration.meals_integration,
    aws_api_gateway_integration.meals_delete_integration,
    aws_api_gateway_integration.meals_reanalyze_integration,
    aws_api_gateway_integration.register_integration,
    aws_api_gateway_integration.login_integration,
    aws_api_gateway_integration.chat_meals_integration,
    aws_api_gateway_integration.job_integration,
    aws_api_gateway_integration.user_goals_get_integration,
    aws_api_gateway_integration.user_goals_put_integration,
    # OPTIONS integrations for CORS
    aws_api_gateway_integration.analyze_meal_options_integration,
    aws_api_gateway_integration.meals_options_integration,
    aws_api_gateway_integration.meals_reanalyze_options_integration,
    aws_api_gateway_integration.register_options_integration,
    aws_api_gateway_integration.login_options_integration,
    aws_api_gateway_integration.chat_meals_options_integration,
    aws_api_gateway_integration.job_options_integration,
    aws_api_gateway_integration.user_goals_options_integration,
  ]

  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id

  triggers = {
    redeployment = sha1(jsonencode([
      aws_api_gateway_resource.analyze_meal.id,
      aws_api_gateway_resource.meals.id,
      aws_api_gateway_resource.meals_reanalyze.id,
      aws_api_gateway_resource.register.id,
      aws_api_gateway_resource.login.id,
      aws_api_gateway_resource.chat_meals.id,
      aws_api_gateway_resource.jobs.id,
      aws_api_gateway_resource.job_id.id,
      aws_api_gateway_resource.user.id,
      aws_api_gateway_resource.user_goals.id,
      aws_api_gateway_method.analyze_meal_post.id,
      aws_api_gateway_method.meals_get.id,
      aws_api_gateway_method.meals_delete.id,
      aws_api_gateway_method.meals_reanalyze_post.id,
      aws_api_gateway_method.register_post.id,
      aws_api_gateway_method.login_post.id,
      aws_api_gateway_method.chat_meals_post.id,
      aws_api_gateway_method.job_get.id,
      aws_api_gateway_method.user_goals_get.id,
      aws_api_gateway_method.user_goals_put.id,
      # OPTIONS methods for CORS preflight
      aws_api_gateway_method.analyze_meal_options.id,
      aws_api_gateway_method.meals_options.id,
      aws_api_gateway_method.meals_reanalyze_options.id,
      aws_api_gateway_method.register_options.id,
      aws_api_gateway_method.login_options.id,
      aws_api_gateway_method.chat_meals_options.id,
      aws_api_gateway_method.job_options.id,
      aws_api_gateway_method.user_goals_options.id,
    ]))
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_api_gateway_stage" "main" {
  deployment_id        = aws_api_gateway_deployment.nutrits_deployment.id
  rest_api_id          = aws_api_gateway_rest_api.nutrits_api.id
  stage_name           = var.environment
  xray_tracing_enabled = true

  depends_on = [aws_api_gateway_account.main]

  access_log_settings {
    destination_arn = aws_cloudwatch_log_group.api_gateway_logs.arn
    format = jsonencode({
      requestId      = "$context.requestId"
      ip             = "$context.identity.sourceIp"
      caller         = "$context.identity.caller"
      user           = "$context.identity.user"
      requestTime    = "$context.requestTime"
      httpMethod     = "$context.httpMethod"
      resourcePath   = "$context.resourcePath"
      status         = "$context.status"
      protocol       = "$context.protocol"
      responseLength = "$context.responseLength"
    })
  }
}

# API Gateway throttling
resource "aws_api_gateway_method_settings" "all" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = aws_api_gateway_stage.main.stage_name
  method_path = "*/*"

  settings {
    throttling_burst_limit = 100
    throttling_rate_limit  = 50
    logging_level          = "INFO"
    data_trace_enabled     = false
    metrics_enabled        = true
  }
}

resource "aws_api_gateway_method_settings" "login" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = aws_api_gateway_stage.main.stage_name
  method_path = "login/POST"

  settings {
    throttling_burst_limit = 20
    throttling_rate_limit  = 10
    logging_level          = "INFO"
    metrics_enabled        = true
  }
}

resource "aws_api_gateway_method_settings" "register" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = aws_api_gateway_stage.main.stage_name
  method_path = "register/POST"

  settings {
    throttling_burst_limit = 10
    throttling_rate_limit  = 5
    logging_level          = "INFO"
    metrics_enabled        = true
  }
}
