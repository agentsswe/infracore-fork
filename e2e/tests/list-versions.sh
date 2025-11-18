#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Get access_token from argument, environment variable, or by logging in
access_token="${1:-${ACCESS_TOKEN}}"

if [ -z "$access_token" ]; then
  echo "[list-versions] No token provided, logging in..." >&2
  access_token=$("$SCRIPT_DIR/login.sh")
fi

# Fetch available cluster versions
response=$(curl -s 'http://us-east-1.api.infrado.com/v1/cluster/versions?available=true' \
  --header "Authorization: Bearer $access_token")

# Extract first version UUID using jq
version_uuid=$(echo "$response" | jq -r '.cluster_versions[0].uuid // empty')

if [ -z "$version_uuid" ]; then
  echo "Error: Failed to extract version UUID" >&2
  echo "Response: $response" >&2
  exit 1
fi

# Output only the version UUID
echo "$version_uuid"
