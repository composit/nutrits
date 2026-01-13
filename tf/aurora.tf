resource "aws_secretsmanager_secret" "db_password" {
  name = "${var.project_name}-db-password-${random_string.suffix.result}"
}

resource "aws_secretsmanager_secret_version" "db_password" {
  secret_id = aws_secretsmanager_secret.db_password.id
  secret_string = jsonencode({
    username            = var.db_username
    password            = var.db_password
    engine              = "aurora-postgresql"
    host                = aws_rds_cluster.aurora_cluster.endpoint
    port                = aws_rds_cluster.aurora_cluster.port
    dbClusterIdentifier = aws_rds_cluster.aurora_cluster.cluster_identifier
  })
}

# Use legacy names for prod (without environment prefix) to avoid destroying existing resources
locals {
  aurora_name_prefix = var.environment == "prod" ? var.project_name : "${var.project_name}-${var.environment}"
}

resource "aws_db_subnet_group" "aurora_subnet_group" {
  name       = "${local.aurora_name_prefix}-aurora-subnet-group"
  subnet_ids = aws_subnet.private[*].id

  tags = {
    Name = "${local.aurora_name_prefix} Aurora DB subnet group"
  }
}

resource "aws_rds_cluster" "aurora_cluster" {
  cluster_identifier      = "${local.aurora_name_prefix}-aurora-cluster"
  engine                  = "aurora-postgresql"
  engine_mode             = "provisioned"
  engine_version          = "15"
  database_name           = var.db_name
  master_username         = var.db_username
  master_password         = var.db_password
  db_subnet_group_name    = aws_db_subnet_group.aurora_subnet_group.name
  vpc_security_group_ids  = [aws_security_group.aurora_sg.id]
  
  backup_retention_period = 7
  preferred_backup_window = "07:00-09:00"
  skip_final_snapshot     = var.skip_final_snapshot
  enable_http_endpoint    = true

  serverlessv2_scaling_configuration {
    max_capacity = 2
    min_capacity = 0
  }

  tags = {
    Name = "${var.project_name} Aurora Cluster"
  }
}

resource "aws_rds_cluster_instance" "aurora_instance" {
  identifier         = "${local.aurora_name_prefix}-aurora-instance-1"
  cluster_identifier = aws_rds_cluster.aurora_cluster.id
  instance_class     = "db.serverless"
  engine             = aws_rds_cluster.aurora_cluster.engine
  engine_version     = aws_rds_cluster.aurora_cluster.engine_version

  tags = {
    Name = "${var.project_name} Aurora Instance 1"
  }
}

resource "random_string" "suffix" {
  length  = 8
  special = false
  upper   = false
}
