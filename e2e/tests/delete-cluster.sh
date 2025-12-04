#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[delete-cluster] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Get workspace_uuid from argument, environment variable, or by fetching
workspace_uuid="${2:-${WORKSPACE_UUID}}"

if [ -z "$workspace_uuid" ]; then
  echo "[delete-cluster] No workspace UUID provided, fetching..." >&2
  workspace_uuid=$("$SCRIPT_DIR/get-workspaces.sh" "$access_token")
fi

# Get cluster_uuid from argument, environment variable, or by fetching
cluster_uuid="${3:-${CLUSTER_UUID}}"

if [ -z "$cluster_uuid" ]; then
  echo "[delete-cluster] No cluster UUID provided, fetching first cluster..." >&2
  cluster_uuid=$("$SCRIPT_DIR/list-clusters.sh" "$access_token" "$workspace_uuid")
fi

# Delete the cluster
response=$(curl -s -X DELETE http://us-east-1.api.infrado.com/v1/workspaces/$workspace_uuid/clusters/$cluster_uuid \
  --header "Authorization: Bearer $access_token")

# Output the response
echo "$response" | jq '.' || echo "$response"
