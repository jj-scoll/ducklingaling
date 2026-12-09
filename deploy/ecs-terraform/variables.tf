variable "name" {
  description = "Name prefix for resources"
  type        = string
  default     = "emc-pj-ducklingaling"
}

variable "environment" {
  description = "Environment name (dev, staging, prod)"
  type        = string
  default     = "pj"
}

# Existing infrastructure
variable "vpc_id" {
  description = "Existing VPC ID"
  type        = string
}

variable "subnet_ids" {
  description = "Existing subnet IDs for ECS tasks"
  type        = list(string)
}

variable "ecs_cluster_arn" {
  description = "Existing ECS cluster ARN (leave empty to create new)"
  type        = string
  default     = ""
}

variable "security_group_ids" {
  description = "Existing security group IDs to attach (leave empty to create new)"
  type        = list(string)
  default     = []
}

variable "execution_role_arn" {
  description = "Existing ECS execution role ARN (leave empty to create new)"
  type        = string
  default     = ""
}

variable "task_role_arn" {
  description = "Existing ECS task role ARN (leave empty to create new)"
  type        = string
  default     = ""
}

# Load balancer settings
variable "create_load_balancers" {
  description = "Create NLB/ALB for the service"
  type        = bool
  default     = false
}

variable "nlb_target_group_arn" {
  description = "Existing NLB target group ARN for PostgreSQL (if not creating LBs)"
  type        = string
  default     = ""
}

variable "alb_target_group_arn" {
  description = "Existing ALB target group ARN for Admin UI (if not creating LBs)"
  type        = string
  default     = ""
}

variable "public_subnet_ids" {
  description = "Public subnet IDs for load balancer (if creating LBs)"
  type        = list(string)
  default     = []
}

# Container settings
variable "cpu" {
  description = "CPU units for the task (1024 = 1 vCPU)"
  type        = number
  default     = 2048
}

variable "memory" {
  description = "Memory in MB for the task"
  type        = number
  default     = 8192
}

variable "ephemeral_storage_gib" {
  description = "Ephemeral storage in GiB for the task (21-200, default 21)"
  type        = number
  default     = 60
}

variable "desired_count" {
  description = "Number of tasks to run"
  type        = number
  default     = 1
}

variable "capacity_provider_strategy" {
  description = "Capacity provider strategy for the ECS service (set to use FARGATE_SPOT)"
  type = list(object({
    capacity_provider = string
    weight            = number
    base              = number
  }))
  default = []
}

variable "assign_public_ip" {
  description = "Assign public IP to tasks"
  type        = bool
  default     = false
}

variable "enable_execute_command" {
  description = "Enable ECS Exec for debugging/port-forwarding"
  type        = bool
  default     = false
}

# S3 Storage
variable "s3_bucket" {
  description = "S3 bucket for DuckLake data"
  type        = string
}

variable "s3_prefix" {
  description = "S3 key prefix for data"
  type        = string
  default     = "ducklingaling/"
}

variable "s3_region" {
  description = "S3 bucket region"
  type        = string
  default     = "us-east-1"
}

variable "s3_credential_source" {
  description = "S3 credential source: iam, sso, profile, env"
  type        = string
  default     = "iam"
}

variable "s3_profile" {
  description = "AWS profile name (if s3_credential_source=profile or sso)"
  type        = string
  default     = ""
}

# Catalog
variable "catalog_type" {
  description = "Catalog type: sqlite or postgres"
  type        = string
  default     = "postgres"
}

variable "catalog_connection_string" {
  description = "PostgreSQL connection string for catalog (ignored if catalog_secret_arn is set)"
  type        = string
  default     = ""
  sensitive   = true
}

variable "catalog_secret_arn" {
  description = "Existing Secrets Manager secret ARN containing the catalog connection string. Secret must have a key named 'connection_string'"
  type        = string
  default     = ""
}

# Authentication
variable "admin_password" {
  description = "Admin user password (ignored if admin_password_secret_arn is set)"
  type        = string
  default     = ""
  sensitive   = true
}

variable "admin_password_secret_arn" {
  description = "Existing Secrets Manager secret ARN containing the admin password. Secret must have a key named 'password'"
  type        = string
  default     = ""
}

# Container image
variable "container_image" {
  description = "Docker image for ducklingaling (leave empty to use ECR repository)"
  type        = string
  default     = ""
}

# ECR Repository
variable "create_ecr_repository" {
  description = "Create ECR repository for container images"
  type        = bool
  default     = true
}

variable "ecr_repository_name" {
  description = "ECR repository name (defaults to name-environment)"
  type        = string
  default     = ""
}

variable "ecr_image_tag_mutability" {
  description = "Image tag mutability: MUTABLE or IMMUTABLE"
  type        = string
  default     = "MUTABLE"
}

variable "ecr_scan_on_push" {
  description = "Enable image scanning on push"
  type        = bool
  default     = true
}

variable "ecr_image_retention_count" {
  description = "Number of images to retain in ECR"
  type        = number
  default     = 30
}

variable "ecr_allow_organization_access" {
  description = "Allow all accounts in the AWS Organization to pull/push images"
  type        = bool
  default     = true
}

# Networking access
variable "allowed_cidr_blocks" {
  description = "CIDR blocks allowed to connect (only used if creating new security group)"
  type        = list(string)
  default     = ["10.0.0.0/8"]
}

# Logging
variable "log_retention_days" {
  description = "CloudWatch log retention in days"
  type        = number
  default     = 30
}

variable "existing_log_group" {
  description = "Existing CloudWatch log group name (leave empty to create new)"
  type        = string
  default     = ""
}

# Tags
variable "tags" {
  description = "Tags to apply to all resources"
  type        = map(string)
  default     = {}
}
