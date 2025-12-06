resource "aws_api_gateway_rest_api" "nutrits_api" {
  name        = "${var.project_name}-${var.environment}-api"
  description = "Nutrits meal analysis API"
  
  endpoint_configuration {
    types = ["REGIONAL"]
  }
}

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

# Jobs endpoint for async polling
resource "aws_api_gateway_resource" "jobs" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_rest_api.nutrits_api.root_resource_id
  path_part   = "jobs"
}

resource "aws_api_gateway_resource" "job_id" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  parent_id   = aws_api_gateway_resource.jobs.id
  path_part   = "{jobId}"
}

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

resource "aws_api_gateway_integration" "analyze_meal_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_post.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "meals_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_get.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "meals_delete_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_delete.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "register_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_post.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "login_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_post.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "chat_meals_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_post.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_api_gateway_integration" "job_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_get.http_method

  integration_http_method = "POST"
  type                    = "AWS_PROXY"
  uri                     = aws_lambda_function.bedrock_processor.invoke_arn
}

resource "aws_lambda_permission" "api_gateway_lambda" {
  statement_id  = "AllowExecutionFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.bedrock_processor.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_api_gateway_rest_api.nutrits_api.execution_arn}/*/*"
}

resource "aws_api_gateway_deployment" "nutrits_deployment" {
  depends_on = [
    aws_api_gateway_integration.analyze_meal_integration,
    aws_api_gateway_integration.meals_integration,
    aws_api_gateway_integration.meals_delete_integration,
    aws_api_gateway_integration.register_integration,
    aws_api_gateway_integration.login_integration,
    aws_api_gateway_integration.chat_meals_integration,
    aws_api_gateway_integration.job_integration,
  ]

  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id

  triggers = {
    redeployment = sha1(jsonencode([
      aws_api_gateway_resource.analyze_meal.id,
      aws_api_gateway_resource.meals.id,
      aws_api_gateway_resource.register.id,
      aws_api_gateway_resource.login.id,
      aws_api_gateway_resource.chat_meals.id,
      aws_api_gateway_resource.jobs.id,
      aws_api_gateway_resource.job_id.id,
      aws_api_gateway_method.analyze_meal_post.id,
      aws_api_gateway_method.meals_get.id,
      aws_api_gateway_method.meals_delete.id,
      aws_api_gateway_method.register_post.id,
      aws_api_gateway_method.login_post.id,
      aws_api_gateway_method.chat_meals_post.id,
      aws_api_gateway_method.job_get.id,
      aws_api_gateway_integration.analyze_meal_integration.id,
      aws_api_gateway_integration.meals_integration.id,
      aws_api_gateway_integration.meals_delete_integration.id,
      aws_api_gateway_integration.register_integration.id,
      aws_api_gateway_integration.login_integration.id,
      aws_api_gateway_integration.chat_meals_integration.id,
      aws_api_gateway_integration.job_integration.id,
      aws_api_gateway_method_response.analyze_meal_post_response.id,
      aws_api_gateway_method_response.meals_get_response.id,
      aws_api_gateway_method_response.meals_delete_response.id,
      aws_api_gateway_method_response.register_post_response.id,
      aws_api_gateway_method_response.login_post_response.id,
      aws_api_gateway_method_response.chat_meals_post_response.id,
      aws_api_gateway_method_response.job_get_response.id,
      aws_api_gateway_integration_response.analyze_meal_post_integration_response.id,
      aws_api_gateway_integration_response.meals_get_integration_response.id,
      aws_api_gateway_integration_response.meals_delete_integration_response.id,
      aws_api_gateway_integration_response.register_post_integration_response.id,
      aws_api_gateway_integration_response.login_post_integration_response.id,
      aws_api_gateway_integration_response.chat_meals_post_integration_response.id,
      aws_api_gateway_integration_response.job_get_integration_response.id,
    ]))
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_api_gateway_stage" "prod" {
  deployment_id = aws_api_gateway_deployment.nutrits_deployment.id
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  stage_name    = var.environment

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

# API Gateway throttling via method settings
resource "aws_api_gateway_method_settings" "all" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = aws_api_gateway_stage.prod.stage_name
  method_path = "*/*"

  settings {
    # Throttling settings
    throttling_burst_limit = 100  # Max concurrent requests
    throttling_rate_limit  = 50   # Requests per second

    # Logging settings
    logging_level      = "INFO"
    data_trace_enabled = false  # Don't log request/response bodies
    metrics_enabled    = true
  }
}

# Stricter throttling for auth endpoints to prevent brute force
resource "aws_api_gateway_method_settings" "login" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = aws_api_gateway_stage.prod.stage_name
  method_path = "login/POST"

  settings {
    throttling_burst_limit = 20   # Lower burst for auth
    throttling_rate_limit  = 10   # 10 requests per second max
    logging_level          = "INFO"
    metrics_enabled        = true
  }
}

resource "aws_api_gateway_method_settings" "register" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = aws_api_gateway_stage.prod.stage_name
  method_path = "register/POST"

  settings {
    throttling_burst_limit = 10   # Very low burst for registration
    throttling_rate_limit  = 5    # 5 requests per second max
    logging_level          = "INFO"
    metrics_enabled        = true
  }
}

resource "aws_api_gateway_account" "main" {
  cloudwatch_role_arn = aws_iam_role.api_gateway_cloudwatch_role.arn
}

resource "aws_cloudwatch_log_group" "api_gateway_logs" {
  name              = "/aws/apigateway/${var.project_name}-${var.environment}-api"
  retention_in_days = 14
}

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

resource "aws_api_gateway_integration" "analyze_meal_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_options.http_method

  type = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "meals_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_options.http_method

  type = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "register_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.register.id
  http_method = aws_api_gateway_method.register_options.http_method

  type = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "login_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.login.id
  http_method = aws_api_gateway_method.login_options.http_method

  type = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

resource "aws_api_gateway_integration" "chat_meals_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.chat_meals.id
  http_method = aws_api_gateway_method.chat_meals_options.http_method

  type = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
  }
}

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

# Method responses for actual HTTP methods (for CORS headers)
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

# Integration responses for actual HTTP methods (to set CORS headers)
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

# Jobs endpoint CORS and responses
resource "aws_api_gateway_method" "job_options" {
  rest_api_id   = aws_api_gateway_rest_api.nutrits_api.id
  resource_id   = aws_api_gateway_resource.job_id.id
  http_method   = "OPTIONS"
  authorization = "NONE"
}

resource "aws_api_gateway_integration" "job_options_integration" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_options.http_method

  type = "MOCK"
  request_templates = {
    "application/json" = "{\"statusCode\": 200}"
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

resource "aws_api_gateway_method_response" "job_get_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.job_id.id
  http_method = aws_api_gateway_method.job_get.http_method
  status_code = "200"

  response_parameters = {
    "method.response.header.Access-Control-Allow-Origin" = true
  }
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