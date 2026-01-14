# Shared IAM Resources
# CloudWatch/Grafana users that don't need to be per-environment

# Standalone managed policy for CloudWatch logs access
resource "aws_iam_policy" "cloudwatch_logs_reader_policy" {
  name        = "${var.project_name}-shared-cloudwatch-logs-reader-policy"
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

# Grafana CloudWatch reader user (shared across environments)
resource "aws_iam_user" "grafana_cloudwatch_reader" {
  name = "${var.project_name}-shared-grafana-logs-reader"
  path = "/"

  tags = {
    Project = var.project_name
    Purpose = "Grafana CloudWatch Integration"
  }
}

resource "aws_iam_user_policy_attachment" "grafana_logs_reader_attachment" {
  user       = aws_iam_user.grafana_cloudwatch_reader.name
  policy_arn = aws_iam_policy.cloudwatch_logs_reader_policy.arn
}

resource "aws_iam_access_key" "grafana_cloudwatch_key" {
  user = aws_iam_user.grafana_cloudwatch_reader.name
}

# CLI CloudWatch reader user (shared across environments)
resource "aws_iam_user" "cloudwatch_cli_reader" {
  name = "${var.project_name}-shared-cloudwatch-cli-reader"
  path = "/"

  tags = {
    Project = var.project_name
    Purpose = "CLI CloudWatch Logs Access"
  }
}

resource "aws_iam_user_policy_attachment" "cli_logs_reader_attachment" {
  user       = aws_iam_user.cloudwatch_cli_reader.name
  policy_arn = aws_iam_policy.cloudwatch_logs_reader_policy.arn
}

resource "aws_iam_access_key" "cloudwatch_cli_key" {
  user = aws_iam_user.cloudwatch_cli_reader.name
}
