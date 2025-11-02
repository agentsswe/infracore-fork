#!/usr/bin/env bash

set -ex

get_host_ip() {
  # Try Linux first
  local ip=$(ip route get 1.1.1.1 2>/dev/null | awk '/src/ {print $7; exit}')
  if [ -n "$ip" ]; then
    echo "$ip"
    return
  fi
  
  # Fallback to macOS - get the interface used for default route, then get its IP
  local iface=$(route -n get default 2>/dev/null | awk '/interface:/{print $2}')
  if [ -n "$iface" ]; then
    ipconfig getifaddr "$iface" 2>/dev/null
  fi
}

HOST_IP=$(get_host_ip)

if [ -z "$HOST_IP" ]; then
  echo "Error: Could not determine host IP address"
  exit 1
fi

# Start core cluster
minikube start --driver=docker -p infracore
INFRACORE_IP=$(minikube --profile infracore ip)
# enable ingress in infracore cluster
minikube --profile infracore addons enable ingress

# Start seed1 cluster
minikube start --driver=docker -p seed1

# Create namespace seed1 in infracore cluster
kubectl --context infracore create namespace seed-cluster-seed1

# Add seed1 kubeconfig to infracore cluster
mkdir -p out
kubectl --context seed1 config view --minify --flatten --raw > out/seed1.kubeconfig
# update server address in kubeconfig with http://<host-ip>:8001
sed -i.bak "s/https:\/\/.*/http:\/\/$HOST_IP:8001/g" out/seed1.kubeconfig && rm out/seed1.kubeconfig.bak
kubectl --context infracore -n seed-cluster-seed1 create secret generic seed1-kubeconfig --from-file=value=./out/seed1.kubeconfig

# Download clusterctl
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case $ARCH in
  x86_64)
    ARCH="amd64"
    ;;
  aarch64|arm64)
    ARCH="arm64"
    ;;
esac
wget https://github.com/kubernetes-sigs/cluster-api/releases/download/v1.10.7/clusterctl-${OS}-${ARCH} -O ./out/clusterctl
chmod +x ./out/clusterctl
./out/clusterctl init --kubeconfig-context seed1 --bootstrap k0sproject-k0smotron --control-plane k0sproject-k0smotron --infrastructure k0sproject-k0smotron

# Deploy traefik in seed1 cluster
helm install --kube-context seed1 -n traefik --create-namespace traefik oci://ghcr.io/traefik/helm/traefik -f traefik-values.yml

# build infracore in minikube infracore cluster
eval $(minikube --profile infracore docker-env)
docker build -t infracore:latest ..

# Deploy infracore in infracore cluster
helm dependency update ../deployments/charts/infracore
helm upgrade --install --kube-context infracore -n infracore --create-namespace infracore ../deployments/charts/infracore

# Wait for infracore deployment to be ready
kubectl --context infracore -n infracore wait --for=condition=available deployment/infracore --timeout=300s

# Apply test data
if [[ "$OSTYPE" == "darwin"* ]]; then
  # macOS: Use port-forwarding
  kubectl --context infracore -n infracore port-forward svc/infracore-postgresql 5432:5432 &
  PF_PID=$!
  # Wait a moment for port-forward to establish
  sleep 3
  # Run psql via port-forward
  psql "postgresql://user:pass@localhost:5432/infracore?sslmode=disable" -f test.sql
  # Kill port-forward
  kill $PF_PID 2>/dev/null || true
else
  # Linux: Use NodePort directly
  psql "postgresql://user:pass@${INFRACORE_IP}:30273/infracore?sslmode=disable" -f test.sql
fi

# Create user in infracore
if [[ "$OSTYPE" == "darwin"* ]]; then
  # macOS: Use port-forwarding for infracore service
  kubectl --context infracore -n infracore port-forward svc/infracore 8080:8080 &
  PF_PID=$!
  # Wait a moment for port-forward to establish
  sleep 3
  # Create user via port-forward
  curl -X POST -H "Host: us-east-1.api.infrado.com" "http://localhost:8080/v1/signup" -H "Content-Type: application/json" -d '{"email":"testuser@example.com", "password":"testpass", "first_name":"Test", "last_name":"User"}'
  # Login user to get token
  curl -s -X POST -H "Host: us-east-1.api.infrado.com" "http://localhost:8080/v1/login" -H "Content-Type: application/json" -d '{"email":"testuser@example.com", "password":"testpass"}' | jq
  # Kill port-forward
  kill $PF_PID 2>/dev/null || true
else
  # Linux: Use ingress directly
  curl -X POST --resolve us-east-1.api.infrado.com:80:${INFRACORE_IP} "http://us-east-1.api.infrado.com/v1/signup" -H "Content-Type: application/json" -d '{"email":"testuser@example.com", "password":"testpass", "first_name":"Test", "last_name":"User"}'
  # Login user to get token
  curl -s -X POST --resolve us-east-1.api.infrado.com:80:${INFRACORE_IP} "http://us-east-1.api.infrado.com/v1/login" -H "Content-Type: application/json" -d '{"email":"testuser@example.com", "password":"testpass"}' | jq
fi
