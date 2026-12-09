terraform {
  required_version = ">= 1.0"

  required_providers {
    aws = {

      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

provider "aws" {
  region  = "us-east-1"
  profile = "admin-emc"
}
locals {
  name = "${var.name}-${var.environment}"
  tags = merge(var.tags, {
    Project     = var.name
    Environment = var.environment
    ManagedBy   = "terraform"
  })

  # Determine which resources to use (created or existing)
  create_cluster        = var.ecs_cluster_arn == ""
  create_security_group = length(var.security_group_ids) == 0
  create_execution_role = var.execution_role_arn == ""
  create_task_role      = var.task_role_arn == ""
  create_log_group      = var.existing_log_group == ""

  # ECR repository URL
  ecr_repository_url = var.create_ecr_repository ? aws_ecr_repository.main[0].repository_url : ""

  # Resolved container image: use explicit var, or ECR URL with :latest tag
  container_image = var.container_image != "" ? var.container_image : "${local.ecr_repository_url}:latest"

  # Secrets configuration
  use_external_admin_secret   = var.admin_password_secret_arn != ""
  use_external_catalog_secret = var.catalog_secret_arn != ""
  create_config_secret        = !local.use_external_admin_secret || !local.use_external_catalog_secret

  # Secret valueFrom references for ECS task
  admin_password_secret_ref = local.use_external_admin_secret ? "${var.admin_password_secret_arn}:password::" : "${aws_secretsmanager_secret.config[0].arn}:admin_password::"
  catalog_secret_ref        = local.use_external_catalog_secret ? "${var.catalog_secret_arn}:connection_string::" : "${aws_secretsmanager_secret.config[0].arn}:catalog_connection_string::"

  # All secret ARNs that need IAM access
  secret_arns = distinct(compact([
    local.create_config_secret ? aws_secretsmanager_secret.config[0].arn : null,
    local.use_external_admin_secret ? var.admin_password_secret_arn : null,
    local.use_external_catalog_secret ? var.catalog_secret_arn : null,
  ]))

  # Resolved resource references
  cluster_arn            = local.create_cluster ? aws_ecs_cluster.main[0].arn : var.ecs_cluster_arn
  cluster_name           = local.create_cluster ? aws_ecs_cluster.main[0].name : split("/", var.ecs_cluster_arn)[1]
  security_group_ids     = local.create_security_group ? [aws_security_group.ecs[0].id] : var.security_group_ids
  execution_role_arn     = local.create_execution_role ? aws_iam_role.execution[0].arn : var.execution_role_arn
  task_role_arn          = local.create_task_role ? aws_iam_role.task[0].arn : var.task_role_arn
  log_group_name         = local.create_log_group ? aws_cloudwatch_log_group.main[0].name : var.existing_log_group
  use_capacity_providers = length(var.capacity_provider_strategy) > 0
}

# Data sources
data "aws_region" "current" {}
data "aws_caller_identity" "current" {}

# ECR Repository
resource "aws_ecr_repository" "main" {
  count = var.create_ecr_repository ? 1 : 0

  name                 = var.ecr_repository_name != "" ? var.ecr_repository_name : local.name
  image_tag_mutability = var.ecr_image_tag_mutability

  image_scanning_configuration {
    scan_on_push = var.ecr_scan_on_push
  }

  encryption_configuration {
    encryption_type = "AES256"
  }

  tags = local.tags
}

# ECR Lifecycle Policy - keep last N images
resource "aws_ecr_lifecycle_policy" "main" {
  count = var.create_ecr_repository ? 1 : 0

  repository = aws_ecr_repository.main[0].name

  policy = jsonencode({
    rules = [
      {
        rulePriority = 1
        description  = "Keep last ${var.ecr_image_retention_count} images"
        selection = {
          tagStatus   = "any"
          countType   = "imageCountMoreThan"
          countNumber = var.ecr_image_retention_count
        }
        action = {
          type = "expire"
        }
      }
    ]
  })
}

# Get AWS Organization info for cross-account access
data "aws_organizations_organization" "current" {
  count = var.create_ecr_repository && var.ecr_allow_organization_access ? 1 : 0
}

# ECR Repository Policy - allow organization-wide access
resource "aws_ecr_repository_policy" "org_access" {
  count = var.create_ecr_repository && var.ecr_allow_organization_access ? 1 : 0

  repository = aws_ecr_repository.main[0].name

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "AllowOrganizationPull"
        Effect    = "Allow"
        Principal = "*"
        Action = [
          "ecr:GetDownloadUrlForLayer",
          "ecr:BatchGetImage",
          "ecr:BatchCheckLayerAvailability",
          "ecr:DescribeRepositories",
          "ecr:DescribeImages",
          "ecr:ListImages"
        ]
        Condition = {
          StringEquals = {
            "aws:PrincipalOrgID" = data.aws_organizations_organization.current[0].id
          }
        }
      },
      {
        Sid       = "AllowOrganizationPush"
        Effect    = "Allow"
        Principal = "*"
        Action = [
          "ecr:GetDownloadUrlForLayer",
          "ecr:BatchGetImage",
          "ecr:BatchCheckLayerAvailability",
          "ecr:PutImage",
          "ecr:InitiateLayerUpload",
          "ecr:UploadLayerPart",
          "ecr:CompleteLayerUpload"
        ]
        Condition = {
          StringEquals = {
            "aws:PrincipalOrgID" = data.aws_organizations_organization.current[0].id
          }
        }
      }
    ]
  })
}

# ECS Cluster (conditional)
resource "aws_ecs_cluster" "main" {
  count = local.create_cluster ? 1 : 0

  name = local.name

  setting {
    name  = "containerInsights"
    value = "enabled"
  }

  tags = local.tags
}

resource "aws_ecs_cluster_capacity_providers" "main" {
  count = local.create_cluster ? 1 : 0

  cluster_name = aws_ecs_cluster.main[0].name

  capacity_providers = ["FARGATE", "FARGATE_SPOT"]

  default_capacity_provider_strategy {
    base              = 1
    weight            = 100
    capacity_provider = "FARGATE"
  }
}

# CloudWatch Log Group (conditional)
resource "aws_cloudwatch_log_group" "main" {
  count = local.create_log_group ? 1 : 0

  name              = "/ecs/${local.name}"
  retention_in_days = var.log_retention_days
  tags              = local.tags
}

# Security Group (conditional)
resource "aws_security_group" "ecs" {
  count = local.create_security_group ? 1 : 0

  name        = "${local.name}-ecs"
  description = "Security group for ducklingaling ECS tasks"
  vpc_id      = var.vpc_id

  # PostgreSQL wire protocol
  ingress {
    from_port   = 5432
    to_port     = 5432
    protocol    = "tcp"
    cidr_blocks = var.allowed_cidr_blocks
    description = "PostgreSQL"
  }

  # Admin UI
  ingress {
    from_port   = 8080
    to_port     = 8080
    protocol    = "tcp"
    cidr_blocks = var.allowed_cidr_blocks
    description = "Admin UI"
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
    description = "Allow all outbound"
  }

  tags = local.tags
}

# IAM Role for ECS Task Execution (conditional)
resource "aws_iam_role" "execution" {
  count = local.create_execution_role ? 1 : 0

  name = "${local.name}-execution"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Action = "sts:AssumeRole"
      Effect = "Allow"
      Principal = {
        Service = "ecs-tasks.amazonaws.com"
      }
    }]
  })

  tags = local.tags
}

resource "aws_iam_role_policy_attachment" "execution" {
  count = local.create_execution_role ? 1 : 0

  role       = aws_iam_role.execution[0].name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

# IAM Role for ECS Task - S3 access (conditional)
resource "aws_iam_role" "task" {
  count = local.create_task_role ? 1 : 0

  name = "${local.name}-task"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Action = "sts:AssumeRole"
      Effect = "Allow"
      Principal = {
        Service = "ecs-tasks.amazonaws.com"
      }
    }]
  })

  tags = local.tags
}

resource "aws_iam_role_policy" "task_s3" {
  count = local.create_task_role ? 1 : 0

  name = "${local.name}-s3-access"
  role = aws_iam_role.task[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "s3:GetObject",
          "s3:PutObject",
          "s3:DeleteObject",
          "s3:ListBucket"
        ]
        Resource = [
          "arn:aws:s3:::${var.s3_bucket}",
          "arn:aws:s3:::${var.s3_bucket}/${var.s3_prefix}*"
        ]
      }
    ]
  })
}

# Secrets Manager for sensitive config (only created if not using all external secrets)
resource "aws_secretsmanager_secret" "config" {
  count = local.create_config_secret ? 1 : 0

  name = "${local.name}-config"
  tags = local.tags
}

resource "aws_secretsmanager_secret_version" "config" {
  count = local.create_config_secret ? 1 : 0

  secret_id = aws_secretsmanager_secret.config[0].id
  secret_string = jsonencode(merge(
    local.use_external_admin_secret ? {} : { admin_password = var.admin_password },
    local.use_external_catalog_secret ? {} : { catalog_connection_string = var.catalog_connection_string }
  ))
}

# Secrets access policy - attach to created role or as standalone policy for existing role
resource "aws_iam_role_policy" "task_secrets" {
  count = local.create_task_role ? 1 : 0

  name = "${local.name}-secrets-access"
  role = aws_iam_role.task[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "secretsmanager:GetSecretValue"
        ]
        Resource = local.secret_arns
      }
    ]
  })
}

# If using existing task role, create a policy attachment instead
resource "aws_iam_policy" "task_secrets_standalone" {
  count = local.create_task_role ? 0 : 1

  name = "${local.name}-secrets-access"

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "secretsmanager:GetSecretValue"
        ]
        Resource = local.secret_arns
      }
    ]
  })

  tags = local.tags
}

resource "aws_iam_role_policy_attachment" "task_secrets_standalone" {
  count = local.create_task_role ? 0 : 1

  role       = split("/", var.task_role_arn)[1]
  policy_arn = aws_iam_policy.task_secrets_standalone[0].arn
}

# ECS Task Definition
resource "aws_ecs_task_definition" "main" {
  family                   = local.name
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = var.cpu
  memory                   = var.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  ephemeral_storage {
    size_in_gib = var.ephemeral_storage_gib
  }

  container_definitions = jsonencode([
    {
      name      = "ducklingaling"
      image     = local.container_image
      essential = true

      # Entrypoint generates config from env vars and starts server

      portMappings = [
        {
          containerPort = 5432
          protocol      = "tcp"
        },
        {
          containerPort = 8080
          protocol      = "tcp"
        }
      ]

      environment = [
        { name = "DUCKLINGALING_SERVER_PORT", value = "5432" },
        { name = "DUCKLINGALING_SERVER_HOST", value = "0.0.0.0" },
        { name = "DUCKLINGALING_ADMIN_PORT", value = "8080" },
        { name = "DUCKLINGALING_ADMIN_HOST", value = "0.0.0.0" },
        { name = "DUCKLINGALING_STORAGE_TYPE", value = "s3" },
        { name = "DUCKLINGALING_S3_BUCKET", value = var.s3_bucket },
        { name = "DUCKLINGALING_S3_PREFIX", value = var.s3_prefix },
        { name = "DUCKLINGALING_S3_REGION", value = var.s3_region },
        { name = "DUCKLINGALING_CATALOG_TYPE", value = var.catalog_type },
        { name = "DUCKLINGALING_CACHE_MAX_MEMORY", value = "50GB" },
        { name = "DUCKLINGALING_CACHE_PATH", value = "/app/cache.db" },
        { name = "DUCKLINGALING_CACHE_ENABLED", value = "true" },
        { name = "DUCKLINGALING_CACHE_SQLITE_PATH", value = "/app/cache.db" },
        { name = "DUCKLINGALING_CACHE_SQLITE_PRAGMA", value = "journal_mode=WAL" },
        { name = "DUCKLINGALING_CACHE_SQLITE_PRAGMA", value = "synchronous=NORMAL" },
        { name = "DUCKLINGALING_CACHE_SQLITE_PRAGMA", value = "journal_mode=WAL" },
      ]

      secrets = [
        {
          name      = "DUCKLINGALING_ADMIN_PASSWORD"
          valueFrom = local.admin_password_secret_ref
        },
        {
          name      = "DUCKLINGALING_CATALOG_CONNECTION_STRING"
          valueFrom = local.catalog_secret_ref
        }
      ]

      logConfiguration = {
        logDriver = "awslogs"
        options = {
          "awslogs-group"         = local.log_group_name
          "awslogs-region"        = data.aws_region.current.name
          "awslogs-stream-prefix" = "ecs"
        }
      }

      healthCheck = {
        command     = ["CMD-SHELL", "curl -f http://localhost:8080/health || exit 1"]
        interval    = 30
        timeout     = 5
        retries     = 3
        startPeriod = 60
      }
    }
  ])

  tags = local.tags
}

# Network Load Balancer for PostgreSQL (conditional)
resource "aws_lb" "nlb" {
  count = var.create_load_balancers ? 1 : 0

  name               = "${local.name}-nlb"
  internal           = true
  load_balancer_type = "network"
  subnets            = length(var.public_subnet_ids) > 0 ? var.public_subnet_ids : var.subnet_ids

  enable_cross_zone_load_balancing = true

  tags = local.tags
}

resource "aws_lb_target_group" "postgres" {
  count = var.create_load_balancers ? 1 : 0

  name        = "${local.name}-pg"
  port        = 5432
  protocol    = "TCP"
  vpc_id      = var.vpc_id
  target_type = "ip"

  health_check {
    enabled             = true
    protocol            = "TCP"
    port                = "traffic-port"
    healthy_threshold   = 2
    unhealthy_threshold = 2
    interval            = 30
  }

  tags = local.tags
}

resource "aws_lb_listener" "postgres" {
  count = var.create_load_balancers ? 1 : 0

  load_balancer_arn = aws_lb.nlb[0].arn
  port              = 5432
  protocol          = "TCP"

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.postgres[0].arn
  }
}

# Application Load Balancer for Admin UI (conditional)
resource "aws_lb" "alb" {
  count = var.create_load_balancers ? 1 : 0

  name               = "${local.name}-alb"
  internal           = true
  load_balancer_type = "application"
  security_groups    = [aws_security_group.alb[0].id]
  subnets            = length(var.public_subnet_ids) > 0 ? var.public_subnet_ids : var.subnet_ids

  tags = local.tags
}

resource "aws_security_group" "alb" {
  count = var.create_load_balancers ? 1 : 0

  name        = "${local.name}-alb"
  description = "Security group for ALB"
  vpc_id      = var.vpc_id

  ingress {
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = var.allowed_cidr_blocks
    description = "HTTP"
  }

  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = var.allowed_cidr_blocks
    description = "HTTPS"
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = local.tags
}

resource "aws_lb_target_group" "admin" {
  count = var.create_load_balancers ? 1 : 0

  name        = "${local.name}-admin"
  port        = 8080
  protocol    = "HTTP"
  vpc_id      = var.vpc_id
  target_type = "ip"

  health_check {
    enabled             = true
    path                = "/health"
    protocol            = "HTTP"
    healthy_threshold   = 2
    unhealthy_threshold = 2
    interval            = 30
  }

  tags = local.tags
}

resource "aws_lb_listener" "admin" {
  count = var.create_load_balancers ? 1 : 0

  load_balancer_arn = aws_lb.alb[0].arn
  port              = 80
  protocol          = "HTTP"

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.admin[0].arn
  }
}

# Locals for resolved target group ARNs
locals {
  postgres_target_group_arn = var.create_load_balancers ? aws_lb_target_group.postgres[0].arn : var.nlb_target_group_arn
  admin_target_group_arn    = var.create_load_balancers ? aws_lb_target_group.admin[0].arn : var.alb_target_group_arn
  has_postgres_target_group = var.create_load_balancers || var.nlb_target_group_arn != ""
  has_admin_target_group    = var.create_load_balancers || var.alb_target_group_arn != ""
}

# ECS Service
resource "aws_ecs_service" "main" {
  force_new_deployment   = true
  name                   = local.name
  cluster                = local.cluster_arn
  task_definition        = aws_ecs_task_definition.main.arn
  desired_count          = var.desired_count
  launch_type            = local.use_capacity_providers ? null : "FARGATE"
  enable_execute_command = var.enable_execute_command

  dynamic "capacity_provider_strategy" {
    for_each = local.use_capacity_providers ? var.capacity_provider_strategy : []
    content {
      capacity_provider = capacity_provider_strategy.value.capacity_provider
      weight            = capacity_provider_strategy.value.weight
      base              = capacity_provider_strategy.value.base
    }
  }

  network_configuration {
    subnets          = var.subnet_ids
    security_groups  = local.security_group_ids
    assign_public_ip = var.assign_public_ip
  }

  dynamic "load_balancer" {
    for_each = local.has_postgres_target_group ? [1] : []
    content {
      target_group_arn = local.postgres_target_group_arn
      container_name   = "ducklingaling"
      container_port   = 5432
    }
  }

  dynamic "load_balancer" {
    for_each = local.has_admin_target_group ? [1] : []
    content {
      target_group_arn = local.admin_target_group_arn
      container_name   = "ducklingaling"
      container_port   = 8080
    }
  }

  tags = local.tags
}
