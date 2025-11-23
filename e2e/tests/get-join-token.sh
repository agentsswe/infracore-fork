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

echo "[get-join-token] Using cluster UUID: $cluster_uuid" >&2

# Apply the token manifests with the correct namespace (cluster UUID)
echo "[get-join-token] Applying token manifests in namespace $cluster_uuid..." >&2
sed "s/namespace: CLUSTER_UUID_PLACEHOLDER/namespace: $cluster_uuid/g" \
  "$SCRIPT_DIR/msnifests/token.yml" | kubectl --kubeconfig "$SCRIPT_DIR/../terraform/out/seed1-kubeconfig.yaml" apply -n "$cluster_uuid" -f -

# Wait a bit for the secrets to be created
echo "[get-join-token] Waiting for secrets to be created..." >&2
sleep 5

# Extract the Headscale token from the 'test' secret
echo "[get-join-token] Extracting Headscale token..." >&2
headscale_token=$(kubectl --kubeconfig "$SCRIPT_DIR/../terraform/out/seed1-kubeconfig.yaml" get secret test -n "$cluster_uuid" -o jsonpath='{.data.key}' | base64 -d)

if [ -z "$headscale_token" ]; then
  echo "Error: Failed to extract Headscale token from secret 'test'" >&2
  exit 1
fi

echo "[get-join-token] Headscale token: $headscale_token" >&2

# Construct the net_token (base64 encoded URL + headscale_token)
vpn_url="https://${cluster_uuid}.vpn.seed1.seed.us-east-1.infrado.cloud"
net_token=$(printf '%s\n%s' "$vpn_url" "$headscale_token" | base64 -w0)

echo "" >&2
echo "=== Headscale Net Token ===" >&2
echo "$net_token" >&2
echo "" >&2

# Extract the k0s token from the 'my-token' secret
echo "[get-join-token] Extracting k0s join token..." >&2
k0s_token=$(kubectl --kubeconfig "$SCRIPT_DIR/../terraform/out/seed1-kubeconfig.yaml" get secret my-token -n "$cluster_uuid" -o jsonpath='{.data.token}' | base64 -d)

if [ -z "$k0s_token" ]; then
  echo "Error: Failed to extract k0s token from secret 'my-token'" >&2
  exit 1
fi

echo "=== K0s Join Token ===" >&2
echo "$k0s_token" >&2
echo "" >&2

# Output both tokens as JSON for easy parsing
jq -n \
  --arg net_token "$net_token" \
  --arg k0s_token "$k0s_token" \
  --arg cluster_uuid "$cluster_uuid" \
  '{
    cluster_uuid: $cluster_uuid,
    net_token: $net_token,
    k0s_token: $k0s_token
  }'

