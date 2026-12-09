#!/usr/bin/env python3
"""
Auto-discover AWS networking/roles and emit terraform.tfvars-style output.

Environment variables:
  AWS_REGION / AWS_DEFAULT_REGION - required (or --region flag)
  AWS_PROFILE - optional (or --profile flag)
  VPC_ID - optional (skip discovery)
  VPC_FILTER - optional substring match against VPC ID or Name tag
  SUBNET_FILTER - optional substring match against subnet ID or Name tag
  SG_FILTER - optional substring match for security groups
  EXEC_ROLE_FILTER / TASK_ROLE_FILTER - substring match for IAM roles
"""

import argparse
import json
import os
import sys
from typing import Optional

try:
    import boto3
except ImportError:
    print("Missing dependency: boto3. Install with: pip install boto3", file=sys.stderr)
    sys.exit(1)


def get_name_tag(tags: list[dict] | None) -> str:
    """Extract Name tag value from AWS tags list."""
    if not tags:
        return ""
    for tag in tags:
        if tag.get("Key") == "Name":
            return tag.get("Value", "")
    return ""


def matches_filter(item_id: str, item_name: str, filter_str: str) -> bool:
    """Check if item matches the filter substring."""
    if not filter_str:
        return True
    return filter_str in item_id or filter_str in (item_name or "")


def pick_interactive(items: list[dict], title: str, id_field: str, label_field: str, allow_multi: bool = False) -> list[str]:
    """Interactive picker for AWS resources."""
    if not items:
        return []

    print(f"\n# {title}")
    for idx, item in enumerate(items):
        label = item.get(label_field, "")
        print(f"  {idx}: {item[id_field]}  ({label})")

    if allow_multi:
        response = input("Enter comma-separated indexes (or blank for default): ").strip()
        if not response:
            return []
        try:
            indexes = [int(x.strip()) for x in response.split(",")]
            return [items[i][id_field] for i in indexes if 0 <= i < len(items)]
        except (ValueError, IndexError):
            return []
    else:
        response = input(f"Choose index [0-{len(items)-1}] (or blank to skip): ").strip()
        if not response:
            return []
        try:
            idx = int(response)
            if 0 <= idx < len(items):
                return [items[idx][id_field]]
        except (ValueError, IndexError):
            pass
        return []


class AWSDiscovery:
    def __init__(self, region: str, profile: Optional[str] = None, interactive: bool = False):
        self.region = region
        self.interactive = interactive

        session_kwargs = {"region_name": region}
        if profile:
            session_kwargs["profile_name"] = profile

        self.session = boto3.Session(**session_kwargs)
        self.ec2 = self.session.client("ec2")
        self.iam = self.session.client("iam")

    def discover_vpc(self, vpc_id: Optional[str] = None, vpc_filter: str = "") -> str:
        """Discover VPC ID."""
        if vpc_id:
            return vpc_id

        response = self.ec2.describe_vpcs()
        vpcs = []
        for vpc in response.get("Vpcs", []):
            vpcs.append({
                "id": vpc["VpcId"],
                "name": get_name_tag(vpc.get("Tags")),
                "is_default": vpc.get("IsDefault", False),
            })

        if not vpcs:
            print("No VPCs found.", file=sys.stderr)
            sys.exit(1)

        if self.interactive:
            chosen = pick_interactive(vpcs, "VPCs", "id", "name", allow_multi=False)
            if not chosen:
                print("No VPC selected.", file=sys.stderr)
                sys.exit(1)
            return chosen[0]

        # Filter or pick first
        for vpc in vpcs:
            if matches_filter(vpc["id"], vpc["name"], vpc_filter):
                return vpc["id"]

        print(f"No VPC found (filter={vpc_filter or '<none>'})", file=sys.stderr)
        sys.exit(1)

    def discover_subnets(self, vpc_id: str, subnet_filter: str = "") -> list[str]:
        """Discover subnet IDs, preferring private subnets."""
        response = self.ec2.describe_subnets(Filters=[{"Name": "vpc-id", "Values": [vpc_id]}])

        subnets = []
        for subnet in response.get("Subnets", []):
            subnets.append({
                "id": subnet["SubnetId"],
                "name": get_name_tag(subnet.get("Tags")),
                "az": subnet["AvailabilityZone"],
                "map_public": subnet.get("MapPublicIpOnLaunch", False),
            })

        # Apply filter
        if subnet_filter:
            subnets = [s for s in subnets if matches_filter(s["id"], s["name"], subnet_filter)]

        if not subnets:
            print(f"No subnets found in VPC {vpc_id} (filter={subnet_filter or '<none>'})", file=sys.stderr)
            sys.exit(1)

        if self.interactive:
            print(f"\n# Subnets (VPC {vpc_id})")
            for idx, s in enumerate(subnets):
                print(f"  {idx}: {s['id']} ({s['name']}) az={s['az']} public={s['map_public']}")

            response = input("Enter comma-separated indexes (default: first two private): ").strip()
            if response:
                try:
                    indexes = [int(x.strip()) for x in response.split(",")]
                    return [subnets[i]["id"] for i in indexes if 0 <= i < len(subnets)]
                except (ValueError, IndexError):
                    pass

        # Prefer private subnets
        private = [s for s in subnets if not s["map_public"]]
        if private:
            return [s["id"] for s in private[:2]]
        return [s["id"] for s in subnets[:2]]

    def discover_security_group(self, vpc_id: str, sg_filter: str = "") -> Optional[str]:
        """Discover security group ID."""
        response = self.ec2.describe_security_groups(Filters=[{"Name": "vpc-id", "Values": [vpc_id]}])

        sgs = []
        for sg in response.get("SecurityGroups", []):
            sgs.append({
                "id": sg["GroupId"],
                "name": sg["GroupName"],
                "desc": sg.get("Description", ""),
            })

        if not sgs:
            return None

        if self.interactive:
            chosen = pick_interactive(sgs, f"Security Groups (VPC {vpc_id})", "id", "name", allow_multi=False)
            return chosen[0] if chosen else None

        # Filter or return None (let Terraform create one)
        if sg_filter:
            for sg in sgs:
                if matches_filter(sg["id"], sg["name"], sg_filter):
                    return sg["id"]
        return None

    def discover_role(self, role_filter: str) -> Optional[str]:
        """Discover IAM role ARN."""
        paginator = self.iam.get_paginator("list_roles")

        roles = []
        for page in paginator.paginate():
            for role in page.get("Roles", []):
                roles.append({
                    "name": role["RoleName"],
                    "arn": role["Arn"],
                })

        if not roles:
            return None

        if self.interactive:
            chosen = pick_interactive(roles, "IAM Roles", "arn", "name", allow_multi=False)
            return chosen[0] if chosen else None

        # Filter
        for role in roles:
            if matches_filter(role["arn"], role["name"], role_filter):
                return role["arn"]
        return None


def format_hcl(vpc_id: str, subnet_ids: list[str], sg_id: Optional[str],
               exec_role: Optional[str], task_role: Optional[str]) -> str:
    """Format output as HCL (terraform.tfvars style)."""
    lines = [
        f'vpc_id     = "{vpc_id}"',
        f'subnet_ids = [{", ".join(f'"{s}"' for s in subnet_ids)}]',
    ]
    if sg_id:
        lines.append(f'security_group_ids = ["{sg_id}"]')
    if exec_role:
        lines.append(f'execution_role_arn = "{exec_role}"')
    if task_role:
        lines.append(f'task_role_arn = "{task_role}"')
    return "\n".join(lines)


def format_json(vpc_id: str, subnet_ids: list[str], sg_id: Optional[str],
                exec_role: Optional[str], task_role: Optional[str]) -> str:
    """Format output as JSON."""
    result = {
        "vpc_id": vpc_id,
        "subnet_ids": subnet_ids,
    }
    if sg_id:
        result["security_group_ids"] = [sg_id]
    if exec_role:
        result["execution_role_arn"] = exec_role
    if task_role:
        result["task_role_arn"] = task_role
    return json.dumps(result, indent=2)


def main():
    parser = argparse.ArgumentParser(
        description="Auto-discover AWS networking/roles for ECS Terraform deployment"
    )
    parser.add_argument("--profile", help="AWS profile name")
    parser.add_argument("--region", "-r", help="AWS region")
    parser.add_argument("--output", "-o", choices=["hcl", "json"], default="hcl",
                        help="Output format (default: hcl)")
    parser.add_argument("--interactive", "-i", action="store_true",
                        help="Interactive mode for resource selection")
    args = parser.parse_args()

    # Determine region
    region = args.region or os.environ.get("AWS_REGION") or os.environ.get("AWS_DEFAULT_REGION")
    if not region:
        print("Set AWS_REGION or use --region flag.", file=sys.stderr)
        sys.exit(1)

    # Get filters from environment
    vpc_id = os.environ.get("VPC_ID")
    vpc_filter = os.environ.get("VPC_FILTER", "")
    subnet_filter = os.environ.get("SUBNET_FILTER", "")
    sg_filter = os.environ.get("SG_FILTER", "")
    exec_role_filter = os.environ.get("EXEC_ROLE_FILTER", "ecsTaskExecutionRole")
    task_role_filter = os.environ.get("TASK_ROLE_FILTER", "ecsTaskRole")

    # Discover resources
    discovery = AWSDiscovery(
        region=region,
        profile=args.profile or os.environ.get("AWS_PROFILE"),
        interactive=args.interactive,
    )

    vpc_id = discovery.discover_vpc(vpc_id, vpc_filter)
    subnet_ids = discovery.discover_subnets(vpc_id, subnet_filter)
    sg_id = discovery.discover_security_group(vpc_id, sg_filter)
    exec_role = discovery.discover_role(exec_role_filter)
    task_role = discovery.discover_role(task_role_filter)

    # Output
    if args.output == "json":
        print(format_json(vpc_id, subnet_ids, sg_id, exec_role, task_role))
    else:
        print(format_hcl(vpc_id, subnet_ids, sg_id, exec_role, task_role))


if __name__ == "__main__":
    main()
