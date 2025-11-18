#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[create-join-token] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Get workspace_uuid from argument, environment variable, or by fetching
workspace_uuid="${2:-${WORKSPACE_UUID}}"

if [ -z "$workspace_uuid" ]; then
  echo "[create-join-token] No workspace UUID provided, fetching..." >&2
  workspace_uuid=$("$SCRIPT_DIR/get-workspaces.sh" "$access_token")
fi

# Get cluster_uuid from argument, environment variable, or by fetching
cluster_uuid="${3:-${CLUSTER_UUID}}"

if [ -z "$cluster_uuid" ]; then
  echo "[create-join-token] No cluster UUID provided, fetching first cluster..." >&2
  cluster_uuid=$("$SCRIPT_DIR/list-clusters.sh" "$access_token" "$workspace_uuid")
fi

# Get optional parameters from environment or use defaults
key_name="${KEY_NAME:-test-key}"
expiration="${EXPIRATION:-24h}"
reusable="${REUSABLE:-true}"
ephemeral="${EPHEMERAL:-false}"

echo "[create-join-token] Creating join token for cluster $cluster_uuid..." >&2
echo "[create-join-token] Key name: $key_name, Expiration: $expiration, Reusable: $reusable, Ephemeral: $ephemeral" >&2

# Create join token
response=$(curl -s http://us-east-1.api.infrado.com/v1/workspaces/$workspace_uuid/clusters/$cluster_uuid/join-token \
  --request POST \
  --header 'Content-Type: application/json' \
  --header "Authorization: Bearer $access_token" \
  --data "{
  \"key_name\": \"$key_name\",
  \"expiration\": \"$expiration\",
  \"reusable\": $reusable,
  \"ephemeral\": $ephemeral
}")

# Output the response
echo "$response" | jq '.' || echo "$response"
