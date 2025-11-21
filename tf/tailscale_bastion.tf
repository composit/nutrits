# Security group for Tailscale bastion
resource "aws_security_group" "tailscale_bastion_sg" {
  name        = "${var.project_name}-tailscale-bastion-sg"
  description = "Security group for Tailscale bastion host"
  vpc_id      = aws_vpc.main.id

  # Allow SSH from anywhere (only for emergency access - Tailscale is primary)
  ingress {
    from_port   = 22
    to_port     = 22
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
    description = "SSH for emergency access"
  }

  # Allow Tailscale UDP
  ingress {
    from_port   = 41641
    to_port     = 41641
    protocol    = "udp"
    cidr_blocks = ["0.0.0.0/0"]
    description = "Tailscale"
  }

  # Allow all outbound traffic
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = {
    Name = "${var.project_name}-tailscale-bastion-sg"
  }
}

# Update Aurora security group to allow access from Tailscale bastion
resource "aws_security_group_rule" "aurora_from_tailscale" {
  type                     = "ingress"
  from_port                = 5432
  to_port                  = 5432
  protocol                 = "tcp"
  source_security_group_id = aws_security_group.tailscale_bastion_sg.id
  security_group_id        = aws_security_group.aurora_sg.id
  description              = "Allow PostgreSQL access from Tailscale bastion"
}

# IAM role for bastion instance
resource "aws_iam_role" "tailscale_bastion_role" {
  name = "${var.project_name}-tailscale-bastion-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Action = "sts:AssumeRole"
        Effect = "Allow"
        Principal = {
          Service = "ec2.amazonaws.com"
        }
      }
    ]
  })

  tags = {
    Name = "${var.project_name}-tailscale-bastion-role"
  }
}

# Attach SSM policy for Systems Manager access
resource "aws_iam_role_policy_attachment" "tailscale_bastion_ssm" {
  role       = aws_iam_role.tailscale_bastion_role.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

# Instance profile for bastion
resource "aws_iam_instance_profile" "tailscale_bastion_profile" {
  name = "${var.project_name}-tailscale-bastion-profile"
  role = aws_iam_role.tailscale_bastion_role.name
}

# Get latest Amazon Linux 2023 AMI
data "aws_ami" "amazon_linux_2023" {
  most_recent = true
  owners      = ["amazon"]

  filter {
    name   = "name"
    values = ["al2023-ami-*-x86_64"]
  }

  filter {
    name   = "virtualization-type"
    values = ["hvm"]
  }
}

# Tailscale bastion EC2 instance
resource "aws_instance" "tailscale_bastion" {
  ami                    = data.aws_ami.amazon_linux_2023.id
  instance_type          = "t3.micro"
  subnet_id              = aws_subnet.public[0].id
  vpc_security_group_ids = [aws_security_group.tailscale_bastion_sg.id]
  iam_instance_profile   = aws_iam_instance_profile.tailscale_bastion_profile.name
  key_name               = "jokey"

  user_data = <<-EOF
    #!/bin/bash
    set -e

    # Update system
    yum update -y

    # Install and start SSM agent for Amazon Linux 2023
    yum install -y amazon-ssm-agent
    systemctl enable amazon-ssm-agent
    systemctl start amazon-ssm-agent

    # Install Tailscale
    curl -fsSL https://tailscale.com/install.sh | sh

    # Install PostgreSQL client for testing
    yum install -y postgresql15

    # Enable IP forwarding for subnet routing
    echo 'net.ipv4.ip_forward = 1' | tee -a /etc/sysctl.conf
    echo 'net.ipv6.conf.all.forwarding = 1' | tee -a /etc/sysctl.conf
    sysctl -p /etc/sysctl.conf

    # Create setup instructions file
    cat > /home/ec2-user/SETUP_INSTRUCTIONS.txt << 'INSTRUCTIONS'
    Tailscale Bastion Setup Instructions
    =====================================

    1. Connect to this instance via Systems Manager Session Manager or SSH

    2. Authenticate with Tailscale (run as root or with sudo):
       sudo tailscale up --advertise-routes=${var.vpc_cidr} --accept-routes

    3. Follow the authentication URL provided

    4. In the Tailscale admin console (https://login.tailscale.com/admin/machines):
       - Find this machine
       - Click "Edit route settings"
       - Enable "Subnet routes" for ${var.vpc_cidr}

    5. Test the connection from your local machine:
       - Ensure Tailscale is running on your local machine
       - Try to connect to the Aurora endpoint

    Aurora Connection Details:
    - Get endpoint: aws rds describe-db-clusters --query 'DBClusters[?DBClusterIdentifier==`${var.project_name}-aurora-cluster`].Endpoint' --output text
    - Port: 5432
    - Database: ${var.db_name}
    - Username: (stored in Secrets Manager)

    To get database credentials:
    aws secretsmanager get-secret-value --secret-id ${var.project_name}-db-password-* --query SecretString --output text | jq -r '.username, .password'
    INSTRUCTIONS

    chown ec2-user:ec2-user /home/ec2-user/SETUP_INSTRUCTIONS.txt
  EOF

  tags = {
    Name = "${var.project_name}-tailscale-bastion"
  }

  lifecycle {
    ignore_changes = [user_data]
  }
}

# Note: SSM VPC Endpoints are not needed for bastion in public subnet
# The bastion will reach SSM through the internet gateway
# If you add resources in private subnets that need SSM, uncomment these:
#
# resource "aws_vpc_endpoint" "ssm" {
#   vpc_id              = aws_vpc.main.id
#   service_name        = "com.amazonaws.${var.aws_region}.ssm"
#   vpc_endpoint_type   = "Interface"
#   subnet_ids          = aws_subnet.private[*].id
#   security_group_ids  = [aws_security_group.vpc_endpoint_sg.id]
#   private_dns_enabled = true
#
#   tags = {
#     Name = "${var.project_name}-ssm-endpoint"
#   }
# }
#
# resource "aws_vpc_endpoint" "ssmmessages" {
#   vpc_id              = aws_vpc.main.id
#   service_name        = "com.amazonaws.${var.aws_region}.ssmmessages"
#   vpc_endpoint_type   = "Interface"
#   subnet_ids          = aws_subnet.private[*].id
#   security_group_ids  = [aws_security_group.vpc_endpoint_sg.id]
#   private_dns_enabled = true
#
#   tags = {
#     Name = "${var.project_name}-ssmmessages-endpoint"
#   }
# }
#
# resource "aws_vpc_endpoint" "ec2messages" {
#   vpc_id              = aws_vpc.main.id
#   service_name        = "com.amazonaws.${var.aws_region}.ec2messages"
#   vpc_endpoint_type   = "Interface"
#   subnet_ids          = aws_subnet.private[*].id
#   security_group_ids  = [aws_security_group.vpc_endpoint_sg.id]
#   private_dns_enabled = true
#
#   tags = {
#     Name = "${var.project_name}-ec2messages-endpoint"
#   }
# }
