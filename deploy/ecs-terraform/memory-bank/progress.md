# Progress

- Works: deploys ECS Fargate service with optional ALB/NLB, Secrets Manager, IAM roles/log group.
- Added capacity_provider_strategy variable so service can run on FARGATE_SPOT when configured.
- Pending: document/enable ECS Exec option and add port-forward helper script for dev/admin access.
