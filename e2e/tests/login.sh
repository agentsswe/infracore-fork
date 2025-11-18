#!/usr/bin/env bash

set -e

# Login and extract access_token from JSON response
response=$(curl -s http://us-east-1.api.infrado.com/v1/login \
  --request POST \
  --header 'Content-Type: application/json' \
  --data '{
  "email": "testuser@example.com",
  "password": "testpass"
}')

# Extract access_token using jq
access_token=$(echo "$response" | jq -r '.access_token // empty')

if [ -z "$access_token" ]; then
  echo "Error: Failed to extract access_token" >&2
  echo "Response: $response" >&2
  exit 1
fi

# Output only the token so it can be captured
echo "$access_token"
