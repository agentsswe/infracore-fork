#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[get-workspaces] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Fetch workspaces
response=$(curl -s http://us-east-1.api.infrado.com/v1/workspaces \
  --header "Authorization: Bearer $access_token")

# Extract first workspace UUID using jq
workspace_uuid=$(echo "$response" | jq -r '.workspaces[0].uuid // empty')

if [ -z "$workspace_uuid" ]; then
  echo "Error: Failed to extract workspace UUID" >&2
  echo "Response: $response" >&2
  exit 1
fi

# Output only the workspace UUID
echo "$workspace_uuid"
