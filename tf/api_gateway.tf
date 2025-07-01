resource "aws_api_gateway_rest_api" "nutrits_api" {
  name        = "${var.project_name}-api"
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
  ]

  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  stage_name  = "prod"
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

resource "aws_api_gateway_integration_response" "analyze_meal_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.analyze_meal.id
  http_method = aws_api_gateway_method.analyze_meal_options.http_method
  status_code = aws_api_gateway_method_response.analyze_meal_options_response.status_code

  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token'"
    "method.response.header.Access-Control-Allow-Methods" = "'GET,OPTIONS,POST,PUT'"
    "method.response.header.Access-Control-Allow-Origin"  = "'*'"
  }
}

resource "aws_api_gateway_integration_response" "meals_options_integration_response" {
  rest_api_id = aws_api_gateway_rest_api.nutrits_api.id
  resource_id = aws_api_gateway_resource.meals.id
  http_method = aws_api_gateway_method.meals_options.http_method
  status_code = aws_api_gateway_method_response.meals_options_response.status_code

  response_parameters = {
    "method.response.header.Access-Control-Allow-Headers" = "'Content-Type,X-Amz-Date,Authorization,X-Api-Key,X-Amz-Security-Token'"
    "method.response.header.Access-Control-Allow-Methods" = "'GET,OPTIONS,POST,PUT'"
    "method.response.header.Access-Control-Allow-Origin"  = "'*'"
  }
}