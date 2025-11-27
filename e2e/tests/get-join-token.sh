#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[get-join-token] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Get workspace_uuid from argument, environment variable, or by fetching
workspace_uuid="${2:-${WORKSPACE_UUID}}"

if [ -z "$workspace_uuid" ]; then
  echo "[get-join-token] No workspace UUID provided, fetching..." >&2
  workspace_uuid=$("$SCRIPT_DIR/get-workspaces.sh" "$access_token")
fi

# Get cluster_uuid from argument, environment variable, or by fetching
cluster_uuid="${3:-${CLUSTER_UUID}}"

if [ -z "$cluster_uuid" ]; then
  echo "[get-join-token] No cluster UUID provided, fetching first cluster..." >&2
  cluster_uuid=$("$SCRIPT_DIR/list-clusters.sh" "$access_token" "$workspace_uuid")
fi

echo "[get-join-token] Listing join tokens for cluster $cluster_uuid..." >&2

# List join tokens
response=$(curl -s http://us-east-1.api.infrado.com/v1/workspaces/$workspace_uuid/clusters/$cluster_uuid/join-tokens \
  --header "Authorization: Bearer $access_token")

# Extract the first token name
token_name=$(echo "$response" | jq -r '.tokens[0].name // empty')

if [ -z "$token_name" ]; then
  echo "[get-join-token] No tokens found" >&2
  echo "$response" | jq '.' || echo "$response"
  exit 1
fi

echo "[get-join-token] Getting join token: $token_name..." >&2

# Get specific join token
token_response=$(curl -s http://us-east-1.api.infrado.com/v1/workspaces/$workspace_uuid/clusters/$cluster_uuid/join-token/$token_name \
  --header "Authorization: Bearer $access_token")

# Output the response
echo "$token_response" | jq '.' || echo "$token_response"

