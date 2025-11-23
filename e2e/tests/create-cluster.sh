#!/usr/bin/env bash

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Check for ACCESS_TOKEN, login if not provided
if [ -z "${ACCESS_TOKEN}" ]; then
  echo "Step 1: Logging in..."
  access_token=$("$SCRIPT_DIR/login.sh")
  echo "✓ Login successful"
else
  echo "Step 1: Using provided ACCESS_TOKEN"
  access_token="${ACCESS_TOKEN}"
fi

# Check for WORKSPACE_UUID, fetch if not provided
if [ -z "${WORKSPACE_UUID}" ]; then
  echo "Step 2: Getting workspace..."
  workspace_uuid=$("$SCRIPT_DIR/get-workspaces.sh" "$access_token")
  echo "✓ Workspace UUID: $workspace_uuid"
else
  echo "Step 2: Using provided WORKSPACE_UUID"
  workspace_uuid="${WORKSPACE_UUID}"
fi

# Check for VERSION_UUID, fetch if not provided
if [ -z "${VERSION_UUID}" ]; then
  echo "Step 3: Getting cluster version..."
  version_uuid=$("$SCRIPT_DIR/list-versions.sh" "$access_token")
  echo "✓ Version UUID: $version_uuid"
else
  echo "Step 3: Using provided VERSION_UUID"
  version_uuid="${VERSION_UUID}"
fi

# Check for PLAN_UUID, fetch if not provided
if [ -z "${PLAN_UUID}" ]; then
  echo "Step 4: Getting cluster plan..."
  plan_uuid=$("$SCRIPT_DIR/list-plans.sh" "$access_token")
  echo "✓ Plan UUID: $plan_uuid"
else
  echo "Step 4: Using provided PLAN_UUID"
  plan_uuid="${PLAN_UUID}"
fi

echo "Step 5: Creating cluster..."
response=$(curl -s http://us-east-1.api.infrado.com/v1/workspaces/$workspace_uuid/clusters \
  --request POST \
  --header 'Content-Type: application/json' \
  --header "Authorization: Bearer $access_token" \
  --data "{
  \"name\": \"test\",
  \"version_uuid\": \"$version_uuid\",
  \"pod_cidr\": \"192.168.0.0/16\",
  \"service_cidr\": \"10.96.0.0/12\",
  \"plan_uuid\": \"$plan_uuid\"
}")

echo "✓ Cluster created successfully"
echo ""
echo "Response:"
echo "$response" | jq . || echo "$response"

