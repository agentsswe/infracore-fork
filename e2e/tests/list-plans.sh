#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[list-plans] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Fetch available cluster plans
response=$(curl -s 'http://us-east-1.api.infrado.com/v1/cluster/plans?limit=100&offset=0' \
  --header "Authorization: Bearer $access_token")

# Extract first plan UUID using jq
plan_uuid=$(echo "$response" | jq -r '.plans[0].uuid // empty')

if [ -z "$plan_uuid" ]; then
  echo "Error: Failed to extract plan UUID" >&2
  echo "Response: $response" >&2
  exit 1
fi

# Output only the plan UUID
echo "$plan_uuid"
