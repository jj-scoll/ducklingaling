output "cluster_name" {
  description = "ECS cluster name"
  value       = local.cluster_name
}

output "cluster_arn" {
  description = "ECS cluster ARN"
  value       = local.cluster_arn
}

output "service_name" {
  description = "ECS service name"
  value       = aws_ecs_service.main.name
}

output "postgres_endpoint" {
  description = "PostgreSQL connection endpoint (NLB)"
  value       = var.create_load_balancers ? "${aws_lb.nlb[0].dns_name}:5432" : "Use your existing NLB endpoint"
}

output "admin_url" {
  description = "Admin UI URL"
  value       = var.create_load_balancers ? "http://${aws_lb.alb[0].dns_name}/admin" : "Use your existing ALB endpoint"
}

output "connection_string" {
  description = "PostgreSQL connection string"
  value       = var.create_load_balancers ? "postgres://admin:PASSWORD@${aws_lb.nlb[0].dns_name}:5432/main" : "postgres://admin:PASSWORD@YOUR_NLB_ENDPOINT:5432/main"
  sensitive   = true
}

output "cloudwatch_log_group" {
  description = "CloudWatch log group name"
  value       = local.log_group_name
}

output "task_role_arn" {
  description = "IAM role ARN for ECS task"
  value       = local.task_role_arn
}

output "execution_role_arn" {
  description = "IAM role ARN for ECS task execution"
  value       = local.execution_role_arn
}

output "security_group_ids" {
  description = "Security group IDs for ECS tasks"
  value       = local.security_group_ids
}

output "nlb_dns_name" {
  description = "NLB DNS name (if created)"
  value       = var.create_load_balancers ? aws_lb.nlb[0].dns_name : null
}

output "alb_dns_name" {
  description = "ALB DNS name (if created)"
  value       = var.create_load_balancers ? aws_lb.alb[0].dns_name : null
}

output "postgres_target_group_arn" {
  description = "PostgreSQL target group ARN"
  value       = local.has_postgres_target_group ? local.postgres_target_group_arn : null
}

output "admin_target_group_arn" {
  description = "Admin UI target group ARN"
  value       = local.has_admin_target_group ? local.admin_target_group_arn : null
}

output "secrets_manager_secret_arn" {
  description = "Secrets Manager secret ARN for configuration (if created)"
  value       = local.create_config_secret ? aws_secretsmanager_secret.config[0].arn : null
}

output "secret_arns_in_use" {
  description = "All Secrets Manager ARNs used by the ECS task"
  value       = local.secret_arns
}

# ECR Outputs
output "ecr_repository_url" {
  description = "ECR repository URL for pushing images"
  value       = var.create_ecr_repository ? aws_ecr_repository.main[0].repository_url : null
}

output "ecr_repository_name" {
  description = "ECR repository name"
  value       = var.create_ecr_repository ? aws_ecr_repository.main[0].name : null
}

output "ecr_registry_id" {
  description = "ECR registry ID (AWS account ID)"
  value       = var.create_ecr_repository ? aws_ecr_repository.main[0].registry_id : null
}

output "docker_login_command" {
  description = "AWS CLI command to authenticate Docker with ECR"
  value       = var.create_ecr_repository ? "aws ecr get-login-password --region ${data.aws_region.current.name} | docker login --username AWS --password-stdin ${aws_ecr_repository.main[0].repository_url}" : null
}

output "docker_push_commands" {
  description = "Commands to build, tag, and push your Docker image"
  value = var.create_ecr_repository ? join("\n", [
    "# Build your image",
    "docker build -t ducklingaling .",
    "",
    "# Tag for ECR",
    "docker tag ducklingaling:latest ${aws_ecr_repository.main[0].repository_url}:latest",
    "",
    "# Push to ECR",
    "docker push ${aws_ecr_repository.main[0].repository_url}:latest"
  ]) : null
}
