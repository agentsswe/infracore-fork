#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[list-clusters] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Get workspace_uuid from argument, environment variable, or by fetching
workspace_uuid="${2:-${WORKSPACE_UUID}}"

if [ -z "$workspace_uuid" ]; then
  echo "[list-clusters] No workspace UUID provided, fetching..." >&2
  workspace_uuid=$("$SCRIPT_DIR/get-workspaces.sh" "$access_token")
fi

# Fetch clusters
response=$(curl -s http://us-east-1.api.infrado.com/v1/workspaces/$workspace_uuid/clusters \
  --header "Authorization: Bearer $access_token")

# Extract first cluster UUID using jq
cluster_uuid=$(echo "$response" | jq -r '.clusters[0].uuid // empty')

if [ -z "$cluster_uuid" ]; then
  echo "Error: Failed to extract cluster UUID" >&2
  echo "Response: $response" >&2
  exit 1
fi

# Output only the cluster UUID
echo "$cluster_uuid"
