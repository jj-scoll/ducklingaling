# Ducklingaling ECS Deployment

Terraform module for deploying ducklingaling on AWS ECS Fargate with S3 storage.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                           VPC                                │
│  ┌─────────────────┐              ┌─────────────────────┐   │
│  │  Public Subnets │              │   Private Subnets   │   │
│  │                 │              │                     │   │
│  │  ┌───────────┐  │              │  ┌───────────────┐  │   │
│  │  │    NLB    │──┼──────────────┼─▶│ ECS Fargate   │  │   │
│  │  │  :5432    │  │              │  │ ducklingaling │  │   │
│  │  └───────────┘  │              │  └───────┬───────┘  │   │
│  │                 │              │          │          │   │
│  │  ┌───────────┐  │              │          │          │   │
│  │  │    ALB    │──┼──────────────┼──────────┘          │   │
│  │  │  :80/443  │  │              │                     │   │
│  │  └───────────┘  │              └─────────────────────┘   │
│  └─────────────────┘                                        │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────┐
              │            AWS                 │
              │  ┌─────────┐  ┌─────────────┐ │
              │  │   S3    │  │     RDS     │ │
              │  │  Data   │  │   Catalog   │ │
              │  └─────────┘  └─────────────┘ │
              └───────────────────────────────┘
```

## Prerequisites

- AWS account with appropriate permissions
- Terraform >= 1.0
- Existing VPC with subnets
- S3 bucket for DuckLake data
- (Optional) RDS PostgreSQL for catalog

## Quick Start

### Option 1: Create All Resources

Deploy ducklingaling with new ECS cluster, load balancers, and IAM roles:

```bash
cp example.tfvars terraform.tfvars
# Edit terraform.tfvars with your VPC and S3 settings
terraform init
terraform plan
terraform apply
```

### Option 2: Integrate with Existing Infrastructure

Deploy into an existing ECS cluster with existing load balancer target groups:

```hcl
# terraform.tfvars
vpc_id     = "vpc-existing"
subnet_ids = ["subnet-private-a", "subnet-private-b"]

# Use existing cluster
ecs_cluster_arn = "arn:aws:ecs:us-east-1:123456789012:cluster/my-cluster"

# Use existing security groups
security_group_ids = ["sg-existing"]

# Use existing IAM roles
execution_role_arn = "arn:aws:iam::123456789012:role/ecsTaskExecutionRole"
task_role_arn      = "arn:aws:iam::123456789012:role/ecsTaskRole"

# Use existing target groups instead of creating load balancers
create_load_balancers = false
nlb_target_group_arn  = "arn:aws:elasticloadbalancing:us-east-1:123456789012:targetgroup/pg-tg/xxxx"
alb_target_group_arn  = "arn:aws:elasticloadbalancing:us-east-1:123456789012:targetgroup/admin-tg/xxxx"

# Use existing log group
existing_log_group = "/ecs/my-apps"

# Required settings
s3_bucket      = "my-bucket"
admin_password = "secure-password"
```

## Variables

### Required

| Name             | Description                      |
| ---------------- | -------------------------------- |
| `vpc_id`         | VPC ID for ECS tasks             |
| `subnet_ids`     | Private subnet IDs for ECS tasks |
| `s3_bucket`      | S3 bucket for DuckLake data      |
| `admin_password` | Admin user password              |

### Existing Infrastructure (Optional)

| Name                 | Description                        | Default           |
| -------------------- | ---------------------------------- | ----------------- |
| `ecs_cluster_arn`    | Existing ECS cluster ARN           | `""` (create new) |
| `security_group_ids` | Existing security group IDs        | `[]` (create new) |
| `execution_role_arn` | Existing ECS execution role ARN    | `""` (create new) |
| `task_role_arn`      | Existing ECS task role ARN         | `""` (create new) |
| `existing_log_group` | Existing CloudWatch log group name | `""` (create new) |

### Load Balancer (Optional)

| Name                    | Description                              | Default |
| ----------------------- | ---------------------------------------- | ------- |
| `create_load_balancers` | Create NLB/ALB for the service           | `true`  |
| `nlb_target_group_arn`  | Existing NLB target group for PostgreSQL | `""`    |
| `alb_target_group_arn`  | Existing ALB target group for Admin UI   | `""`    |
| `public_subnet_ids`     | Public subnet IDs for load balancer      | `[]`    |

### Container Settings

| Name                         | Description                                          | Default                                 |
| ---------------------------- | ---------------------------------------------------- | --------------------------------------- |
| `cpu`                        | CPU units (1024 = 1 vCPU)                            | `2048`                                  |
| `memory`                     | Memory in MB                                         | `8192`                                  |
| `desired_count`              | Number of tasks to run                               | `1`                                     |
| `capacity_provider_strategy` | Capacity provider strategy (set to use FARGATE_SPOT) | `[]`                                    |
| `assign_public_ip`           | Assign public IP to tasks                            | `false`                                 |
| `enable_execute_command`     | Enable ECS Exec (required for port-forward helper)   | `false`                                 |
| `container_image`            | Docker image                                         | `ghcr.io/jj-scoll/ducklingaling:latest` |

### Storage & Catalog

| Name                        | Description                  | Default          |
| --------------------------- | ---------------------------- | ---------------- |
| `s3_prefix`                 | S3 key prefix for data       | `ducklingaling/` |
| `s3_region`                 | S3 bucket region             | `us-east-1`      |
| `catalog_type`              | sqlite or postgres           | `postgres`       |
| `catalog_connection_string` | PostgreSQL connection string | `""`             |

## Outputs

| Name                         | Description                 |
| ---------------------------- | --------------------------- |
| `cluster_name`               | ECS cluster name            |
| `cluster_arn`                | ECS cluster ARN             |
| `service_name`               | ECS service name            |
| `postgres_endpoint`          | NLB endpoint for PostgreSQL |
| `admin_url`                  | Admin UI URL                |
| `cloudwatch_log_group`       | Log group name              |
| `task_role_arn`              | IAM role ARN for ECS task   |
| `security_group_ids`         | Security group IDs          |
| `secrets_manager_secret_arn` | Secrets Manager ARN         |

## IAM Requirements for Existing Roles

If using existing IAM roles, ensure they have the required permissions:

### Execution Role

- `AmazonECSTaskExecutionRolePolicy` managed policy

### Task Role

- S3 access to your data bucket:
  ```json
  {
    "Effect": "Allow",
    "Action": [
      "s3:GetObject",
      "s3:PutObject",
      "s3:DeleteObject",
      "s3:ListBucket"
    ],
    "Resource": ["arn:aws:s3:::YOUR_BUCKET", "arn:aws:s3:::YOUR_BUCKET/*"]
  }
  ```

Note: The module will automatically attach a Secrets Manager policy to read the configuration secret.

## Security

- PostgreSQL traffic goes through NLB (Layer 4)
- Admin UI goes through ALB (Layer 7)
- Secrets stored in AWS Secrets Manager
- ECS task role has minimal S3 permissions
- Security groups restrict access to `allowed_cidr_blocks`

## Scaling

For horizontal scaling with multiple tasks:

```hcl
desired_count = 2
```

Note: Multiple tasks require PostgreSQL catalog (not SQLite) for coordination.

### Fargate Spot

To place tasks on Fargate Spot, set a capacity provider strategy:

```hcl
capacity_provider_strategy = [
  { capacity_provider = "FARGATE_SPOT", weight = 1, base = 0 }
]
```

If the module creates the ECS cluster, FARGATE_SPOT is attached automatically. For existing clusters, ensure the capacity provider is associated before enabling.

## Monitoring

View logs:

```bash
aws logs tail /ecs/ducklingaling-prod --follow
```

## Dev/Admin: ECS Exec Port Forward

- Enable ECS Exec: set `enable_execute_command = true` and `terraform apply`
- Requirements: AWS CLI v2, session-manager-plugin, at least one running task
- Usage:
  ```bash
  ./scripts/ecs-port-forward.sh
  # override defaults
  LOCAL_PORT=15432 CONTAINER_PORT=5432 CONTAINER_NAME=ducklingaling ./scripts/ecs-port-forward.sh
  ```
- What it does: fetches cluster/service/task/runtimeId from Terraform outputs and starts `aws ssm start-session` with port forwarding `localhost:<LOCAL_PORT>` -> container `CONTAINER_PORT`
- Intended for development/admin only (not for production client traffic)

## Discover Existing AWS Infra (VPC/Subnets/SG/Roles)

Prereqs: AWS CLI, jq; set `AWS_PROFILE` (optional) and `AWS_REGION` or `AWS_DEFAULT_REGION`.

```bash
# HCL snippet (default). Pass profile/region via env or flags.
AWS_PROFILE=dev AWS_REGION=us-east-1 ./scripts/discover-ecs-env.sh
# or
./scripts/discover-ecs-env.sh --profile dev --region us-east-1

# Interactive picking of VPC, subnets, SG, and roles
./scripts/discover-ecs-env.sh --profile dev --region us-east-1 --interactive

# JSON output
OUTPUT=json AWS_REGION=us-east-1 ./scripts/discover-ecs-env.sh

# Filters (substring match)
VPC_FILTER=prod SUBNET_FILTER=private SG_FILTER=ecs \
EXEC_ROLE_FILTER=ecsTaskExecutionRole TASK_ROLE_FILTER=ecsTaskRole \
AWS_REGION=us-east-1 ./scripts/discover-ecs-env.sh
```

What it does:

- Picks a VPC (by filter or first found), picks two subnets (prefers private), optional SG reuse, suggests execution/task roles by name filter.
- Emits a ready-to-paste `terraform.tfvars` snippet or JSON.
- Does not create resources; only discovers.

## Connecting

```bash
# Get outputs
terraform output

# Connect via psql (if load balancers created)
psql -h $(terraform output -raw nlb_dns_name) -p 5432 -U admin -d main

# Access admin UI (if load balancers created)
open $(terraform output -raw admin_url)
```

## Cleanup

```bash
terraform destroy
```
