# CloudWatch Logs Resources and User Management

# Standalone managed policy that can be attached to users
resource "aws_iam_policy" "cloudwatch_logs_reader_policy" {
  name        = "${var.project_name}-${var.environment}-cloudwatch-logs-reader-policy"
  description = "Policy to allow reading CloudWatch logs and metrics"

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "logs:DescribeLogGroups",
          "logs:DescribeLogStreams",
          "logs:GetLogEvents",
          "logs:FilterLogEvents",
          "logs:StartQuery",
          "logs:StopQuery",
          "logs:DescribeQueries",
          "logs:GetQueryResults"
        ]
        Resource = "*"
      },
      {
        Effect = "Allow"
        Action = [
          "cloudwatch:DescribeAlarmsForMetric",
          "cloudwatch:DescribeAlarmHistory",
          "cloudwatch:DescribeAlarms",
          "cloudwatch:ListMetrics",
          "cloudwatch:GetMetricStatistics",
          "cloudwatch:GetMetricData"
        ]
        Resource = "*"
      },
      {
        Effect = "Allow"
        Action = [
          "ec2:DescribeTags",
          "ec2:DescribeInstances",
          "ec2:DescribeRegions",
          "tag:GetResources"
        ]
        Resource = "*"
      }
    ]
  })
}

# Create a user for Grafana to read CloudWatch logs
resource "aws_iam_user" "grafana_cloudwatch_reader" {
  name = "${var.project_name}-${var.environment}-grafana-logs-reader"
  path = "/"

  tags = {
    Project = var.project_name
    Purpose = "Grafana CloudWatch Integration"
  }
}

# Attach the CloudWatch logs reader policy to the user
resource "aws_iam_user_policy_attachment" "grafana_logs_reader_attachment" {
  user       = aws_iam_user.grafana_cloudwatch_reader.name
  policy_arn = aws_iam_policy.cloudwatch_logs_reader_policy.arn
}

# Create access key for programmatic access (needed by Grafana)
resource "aws_iam_access_key" "grafana_cloudwatch_key" {
  user = aws_iam_user.grafana_cloudwatch_reader.name
}

# Output the access key ID
output "grafana_access_key_id" {
  value       = aws_iam_access_key.grafana_cloudwatch_key.id
  description = "Access key ID for Grafana CloudWatch integration"
}

# Sensitive output for the secret key
output "grafana_secret_access_key" {
  value       = aws_iam_access_key.grafana_cloudwatch_key.secret
  sensitive   = true
  description = "Secret access key for Grafana CloudWatch integration"
}

# Create a user for CLI access to CloudWatch logs
resource "aws_iam_user" "cloudwatch_cli_reader" {
  name = "${var.project_name}-${var.environment}-cloudwatch-cli-reader"
  path = "/"

  tags = {
    Project = var.project_name
    Purpose = "CLI CloudWatch Logs Access"
  }
}

# Attach the CloudWatch logs reader policy to the CLI user
resource "aws_iam_user_policy_attachment" "cli_logs_reader_attachment" {
  user       = aws_iam_user.cloudwatch_cli_reader.name
  policy_arn = aws_iam_policy.cloudwatch_logs_reader_policy.arn
}

# Create access key for CLI access
resource "aws_iam_access_key" "cloudwatch_cli_key" {
  user = aws_iam_user.cloudwatch_cli_reader.name
}

# Output the CLI access key ID
output "cloudwatch_cli_access_key_id" {
  value       = aws_iam_access_key.cloudwatch_cli_key.id
  description = "Access key ID for CloudWatch CLI access"
}

# Sensitive output for the CLI secret key
output "cloudwatch_cli_secret_access_key" {
  value       = aws_iam_access_key.cloudwatch_cli_key.secret
  sensitive   = true
  description = "Secret access key for CloudWatch CLI access"
}