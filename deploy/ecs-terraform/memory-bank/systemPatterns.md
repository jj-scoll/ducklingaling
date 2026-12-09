# System Patterns
- Conditional creation: cluster, roles, SGs, log group, LBs gated by empty/boolean vars.
- Load balancers: create when `create_load_balancers=true`; otherwise expect existing target groups.
- ECS service attaches load_balancer blocks only if target groups provided/created.
- Secrets in Secrets Manager; task definitions inject via secrets.

