#!/usr/bin/env bash

set -ex

# Parse arguments
REBUILD_INFRACORE=false
while [[ $# -gt 0 ]]; do
  case $1 in
    --rebuild-infracore)
      REBUILD_INFRACORE=true
      shift
      ;;
    *)
      echo "Unknown option: $1"
      echo "Usage: $0 [--rebuild-infracore]"
      exit 1
      ;;
  esac
done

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

check_installed_tools() {
  local tool=$1
  if command -v "$tool" &> /dev/null; then
    echo "$tool is already installed"
    return 0
  else
    echo "Error: $tool is not installed. Please install $tool before running this script."
    exit 1
  fi
}

HOST_IP=$(get_host_ip)

if [ -z "$HOST_IP" ]; then
  echo "Error: Could not determine host IP address"
  exit 1
fi

# Check required tools
check_installed_tools helm
check_installed_tools psql

# If rebuild flag is set, only rebuild and exit
if [ "$REBUILD_INFRACORE" = true ]; then
  echo "Rebuilding infracore..."
  eval $(minikube --profile infracore docker-env)
  docker build -t infracore:latest ../..
  
  echo "Deleting infracore pods (excluding postgresql)..."
  kubectl --context infracore -n infracore rollout restart deployment infracore
  
  # Wait for infracore deployment to be ready again
  kubectl --context infracore -n infracore wait --for=condition=available deployment/infracore --timeout=300s
  
  echo "Rebuild complete!"
  exit 0
fi


# Start core cluster
minikube start --driver=docker -p infracore --cpus=4
INFRACORE_IP=$(minikube --profile infracore ip)
# enable ingress in infracore cluster
minikube --profile infracore addons enable ingress

# Start seed1 cluster
minikube start --driver=docker -p seed1 --cpus=4

# Delete namespaces first to clean up all resources if they exist
kubectl --context infracore delete namespace infracore --ignore-not-found=true
kubectl --context infracore delete namespace seed-cluster-seed1 --ignore-not-found=true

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
kubectl --context seed1 delete namespace traefik --ignore-not-found=true
helm upgrade --install --kube-context seed1 -n traefik --create-namespace traefik oci://ghcr.io/traefik/helm/traefik -f ../traefik-values.yml

# Deploy cert-manager in infracore cluster
helm upgrade --install --kube-context infracore -n cert-manager --create-namespace cert-manager oci://quay.io/jetstack/charts/cert-manager:v1.19.1 --set crds.enabled=true

# Deploy self-signed issuer in infracore cluster
kubectl --context infracore -n cert-manager apply -f ../self-signed-issuer.yml

# Deploy netmaker in infracore cluster
helm repo add netmaker https://gravitl.github.io/netmaker-helm/
helm repo update
helm upgrade --install --create-namespace --kube-context infracore -n netmaker netmaker netmaker/netmaker -f ../netmaker.yml

# build infracore in minikube infracore cluster (always on first run)
eval $(minikube --profile infracore docker-env)
docker build -t infracore:latest ../..

# Deploy infracore in infracore cluster
helm dependency update ../../deployments/charts/infracore
helm upgrade --install --kube-context infracore -n infracore --create-namespace infracore ../../deployments/charts/infracore -f infracore-values.yml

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
  psql "postgresql://user:pass@localhost:5432/infracore?sslmode=disable" -f ../test.sql
  # Kill port-forward
  kill $PF_PID 2>/dev/null || true
else
  # Linux: Use NodePort directly
  psql "postgresql://user:pass@${INFRACORE_IP}:30273/infracore?sslmode=disable" -f ../test.sql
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
