#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")"/.. && pwd)"

LOCAL_PORT="${LOCAL_PORT:-5432}"
CONTAINER_PORT="${CONTAINER_PORT:-5432}"
CONTAINER_NAME="${CONTAINER_NAME:-ducklingaling}"

AWS_CLI="${AWS_CLI:-aws}"
TERRAFORM_CLI="${TERRAFORM_CLI:-terraform}"

require() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing dependency: $1" >&2
    exit 1
  fi
}

require "$AWS_CLI"
require "$TERRAFORM_CLI"

cd "$ROOT_DIR"

cluster_name="$($TERRAFORM_CLI output -raw cluster_name)"
service_name="$($TERRAFORM_CLI output -raw service_name)"

if [[ -z "${cluster_name:-}" || -z "${service_name:-}" ]]; then
  echo "Failed to read cluster_name/service_name from terraform outputs." >&2
  exit 1
fi

task_arn="$($AWS_CLI ecs list-tasks --cluster "$cluster_name" --service-name "$service_name" --desired-status RUNNING --query 'taskArns[0]' --output text)"

if [[ -z "${task_arn:-}" || "$task_arn" == "None" ]]; then
  echo "No running tasks found for service $service_name in cluster $cluster_name." >&2
  exit 1
fi

task_id="${task_arn##*/}"
runtime_id="$($AWS_CLI ecs describe-tasks --cluster "$cluster_name" --tasks "$task_arn" --query "tasks[0].containers[?name=='$CONTAINER_NAME'].runtimeId" --output text)"

if [[ -z "${runtime_id:-}" || "$runtime_id" == "None" ]]; then
  echo "Could not fetch runtimeId for container $CONTAINER_NAME in task $task_id." >&2
  exit 1
fi

target="ecs:${cluster_name}_${task_id}_${runtime_id}"

cmd=(
  "$AWS_CLI" ssm start-session
  --target "$target"
  --document-name AWS-StartPortForwardingSessionToRemoteHost
  --parameters "{\"host\":[\"127.0.0.1\"],\"portNumber\":[\"$CONTAINER_PORT\"],\"localPortNumber\":[\"$LOCAL_PORT\"]}"
)

echo "Starting port forward: localhost:${LOCAL_PORT} -> ${CONTAINER_NAME}:${CONTAINER_PORT} (task $task_id)"
echo "Target: $target"
echo "Command: ${cmd[*]}"
echo
"${cmd[@]}"

