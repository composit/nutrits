resource "aws_lambda_function" "bedrock_processor" {
  filename         = "${path.module}/lambda_function.zip"
  function_name    = "${var.project_name}-bedrock-processor"
  role            = aws_iam_role.bedrock_lambda_role.arn
  handler         = "bootstrap"
  runtime         = "provided.al2023"
  timeout         = 30
  memory_size     = 512
  source_code_hash = filebase64sha256("${path.module}/lambda_function.zip")

  vpc_config {
    subnet_ids         = aws_subnet.private[*].id
    security_group_ids = [aws_security_group.lambda_sg.id]
  }

  environment {
    variables = {
      DB_HOST     = aws_rds_cluster.aurora_cluster.endpoint
      DB_NAME     = aws_rds_cluster.aurora_cluster.database_name
      DB_USER     = aws_rds_cluster.aurora_cluster.master_username
      DB_PORT     = aws_rds_cluster.aurora_cluster.port
      DB_SECRET_ARN = aws_secretsmanager_secret.db_password.arn
      BEDROCK_MODEL_ID = "anthropic.claude-3-5-sonnet-20240620-v1:0"
      JWT_SECRET  = var.jwt_secret
    }
  }

  depends_on = [
    aws_iam_role_policy_attachment.lambda_basic_execution,
    aws_iam_role_policy_attachment.lambda_vpc_execution,
  ]
}

resource "aws_iam_role_policy" "lambda_rds_policy" {
  name = "${var.project_name}-lambda-rds-policy"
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
        Resource = "*"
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
