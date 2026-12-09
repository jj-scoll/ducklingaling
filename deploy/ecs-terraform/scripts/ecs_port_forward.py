#!/usr/bin/env python3
"""
Port forward to an ECS Fargate container using SSM.

Reads cluster/service names from Terraform outputs, finds a running task,
and starts an SSM port forwarding session.

Usage:
    ./ecs_port_forward.py [--local-port 5432] [--container-port 5432] [--container ducklingaling]

Environment variables:
    AWS_PROFILE - AWS profile to use
    LOCAL_PORT - Local port (default: 5432)
    CONTAINER_PORT - Container port (default: 5432)
    CONTAINER_NAME - Container name (default: ducklingaling)
"""

import argparse
import json
import os
import subprocess
import sys
from pathlib import Path

try:
    import boto3
except ImportError:
    print("Missing dependency: boto3. Install with: pip install boto3", file=sys.stderr)
    sys.exit(1)


def get_terraform_output(key: str, terraform_dir: Path) -> str:
    """Get a value from Terraform outputs."""
    try:
        result = subprocess.run(
            ["terraform", "output", "-raw", key],
            cwd=terraform_dir,
            capture_output=True,
            text=True,
            check=True,
        )
        return result.stdout.strip()
    except subprocess.CalledProcessError as e:
        print(f"Failed to get terraform output '{key}': {e.stderr}", file=sys.stderr)
        return ""
    except FileNotFoundError:
        print("terraform CLI not found. Please install Terraform.", file=sys.stderr)
        sys.exit(1)


def find_running_task(ecs_client, cluster_name: str, service_name: str) -> str | None:
    """Find the first running task ARN for a service."""
    response = ecs_client.list_tasks(
        cluster=cluster_name,
        serviceName=service_name,
        desiredStatus="RUNNING",
    )
    task_arns = response.get("taskArns", [])
    return task_arns[0] if task_arns else None


def get_container_runtime_id(
    ecs_client, cluster_name: str, task_arn: str, container_name: str
) -> str | None:
    """Get the runtime ID for a specific container in a task."""
    response = ecs_client.describe_tasks(cluster=cluster_name, tasks=[task_arn])
    tasks = response.get("tasks", [])
    if not tasks:
        return None

    for container in tasks[0].get("containers", []):
        if container.get("name") == container_name:
            return container.get("runtimeId")
    return None


def start_port_forward(
    target: str,
    local_port: int,
    container_port: int,
    profile: str | None = None,
) -> None:
    """Start SSM port forwarding session."""
    cmd = [
        "aws",
        "ssm",
        "start-session",
        "--target",
        target,
        "--document-name",
        "AWS-StartPortForwardingSessionToRemoteHost",
        "--parameters",
        json.dumps(
            {
                "host": [
                "emc-uat-aurora-postgres-cluster.cluster-c90eug6o45x3.us-east-1.rds.amazonaws.com"
                    ],
                "portNumber": [str(container_port)],
                "localPortNumber": [str(local_port)],
            }
        ),
    ]

    if profile:
        cmd.extend(["--profile", profile])

    print(
        f"Starting port forward: localhost:{local_port} -> container:{container_port}"
    )
    print(f"Target: {target}")
    print(f"Command: {' '.join(cmd)}")
    print()

    # Replace current process with SSM session
    os.execvp("aws", cmd)


def main():
    parser = argparse.ArgumentParser(
        description="Port forward to an ECS Fargate container using SSM"
    )
    parser.add_argument(
        "--cluster",
        "-C",
        default=os.environ.get("ECS_CLUSTER"),
        help="ECS cluster name (overrides terraform output)",
    )
    parser.add_argument(
        "--service",
        "-S",
        default=os.environ.get("ECS_SERVICE"),
        help="ECS service name (overrides terraform output)",
    )
    parser.add_argument(
        "--local-port",
        "-l",
        type=int,
        default=None,
        help="Local port to forward from (default: 5432, or 8080 with --admin)",
    )
    parser.add_argument(
        "--container-port",
        "-p",
        type=int,
        default=None,
        help="Container port to forward to (default: 5432, or 8080 with --admin)",
    )
    parser.add_argument(
        "--container",
        "-c",
        default=os.environ.get("CONTAINER_NAME", "ducklingaling"),
        help="Container name (default: ducklingaling)",
    )
    parser.add_argument(
        "--profile",
        default=os.environ.get("AWS_PROFILE"),
        help="AWS profile to use",
    )
    parser.add_argument(
        "--terraform-dir",
        "-d",
        type=Path,
        default=None,
        help="Terraform directory (default: parent of script directory)",
    )
    parser.add_argument(
        "--admin",
        "-a",
        action="store_true",
        help="Forward admin UI port (8080) instead of PostgreSQL (5432)",
    )
    parser.add_argument(
        "--postgres",
        "--pg",
        action="store_true",
        help="Forward PostgreSQL port (5432) - this is the default",
    )

    args = parser.parse_args()

    # Determine ports based on flags
    if args.admin:
        default_port = 8080
    else:
        default_port = 5432

    # Allow explicit overrides
    local_port = args.local_port or int(os.environ.get("LOCAL_PORT", str(default_port)))
    container_port = args.container_port or int(
        os.environ.get("CONTAINER_PORT", str(default_port))
    )

    # Determine terraform directory
    if args.terraform_dir:
        terraform_dir = args.terraform_dir
    else:
        script_dir = Path(__file__).parent
        terraform_dir = script_dir.parent

    # Get cluster and service names (CLI/env overrides > terraform outputs)
    cluster_name = args.cluster or get_terraform_output("cluster_name", terraform_dir)
    service_name = args.service or get_terraform_output("service_name", terraform_dir)

    if not cluster_name or not service_name:
        print(
            "Failed to read cluster_name/service_name from terraform outputs.",
            file=sys.stderr,
        )
        sys.exit(1)

    print(f"Cluster: {cluster_name}")
    print(f"Service: {service_name}")

    # Create boto3 session
    session_kwargs = {}
    if args.profile:
        session_kwargs["profile_name"] = args.profile

    session = boto3.Session(**session_kwargs)
    ecs = session.client("ecs")

    # Find running task
    task_arn = find_running_task(ecs, cluster_name, service_name)
    if not task_arn:
        print(
            f"No running tasks found for service {service_name} in cluster {cluster_name}.",
            file=sys.stderr,
        )
        sys.exit(1)

    task_id = task_arn.split("/")[-1]
    print(f"Task: {task_id}")

    # Get container runtime ID
    runtime_id = get_container_runtime_id(ecs, cluster_name, task_arn, args.container)
    if not runtime_id:
        print(
            f"Could not fetch runtimeId for container {args.container} in task {task_id}.",
            file=sys.stderr,
        )
        sys.exit(1)

    print(f"Container: {args.container} (runtime: {runtime_id})")

    # Build SSM target
    target = f"ecs:{cluster_name}_{task_id}_{runtime_id}"

    # Start port forwarding
    start_port_forward(
        target=target,
        local_port=local_port,
        container_port=container_port,
        profile=args.profile,
    )


if __name__ == "__main__":
    main()
