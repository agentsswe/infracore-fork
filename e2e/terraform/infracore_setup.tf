# Save infracore kubeconfig to out directory
resource "null_resource" "save_infracore_kubeconfig" {
  depends_on = [null_resource.wait_for_infracore]

  provisioner "local-exec" {
    command     = <<-EOT
      #!/bin/bash
      set -e
      
      # Save kubeconfig for infracore
      mkdir -p ${path.module}/out
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > ${path.module}/out/infracore-kubeconfig.yaml
      
      echo "Infracore kubeconfig saved to ${path.module}/out/infracore-kubeconfig.yaml"
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}

# Data source to get current public IP
data "http" "my_ip" {
  url = "https://api.ipify.org"
}

locals {
  my_ip       = trimspace(data.http.my_ip.response_body)
  allowed_ips = var.allowed_ips != null ? concat(var.allowed_ips, ["${local.my_ip}/32"]) : ["${local.my_ip}/32"]
}

# Create namespace for seed cluster in infracore
resource "kubernetes_namespace" "seed_cluster_seed1" {
  provider = kubernetes.infracore

  metadata {
    name = "seed-cluster-seed1"
  }

  depends_on = [null_resource.wait_for_infracore]
}

# Store seed1 kubeconfig in infracore cluster
resource "kubernetes_secret" "seed1_kubeconfig" {
  provider = kubernetes.infracore

  metadata {
    name      = "seed1-kubeconfig"
    namespace = kubernetes_namespace.seed_cluster_seed1.metadata[0].name
  }

  data = {
    value = scaleway_k8s_cluster.seed1.kubeconfig[0].config_file
  }

  type = "Opaque"
}

# Install nginx ingress controller in infracore cluster
resource "helm_release" "infracore_ingress" {
  provider   = helm.infracore
  name       = "ingress-nginx"
  repository = "https://kubernetes.github.io/ingress-nginx"
  chart      = "ingress-nginx"
  namespace  = "ingress-nginx"
  version    = "4.14.0"

  create_namespace = true

  set = concat(
    [
      {
        name  = "controller.service.type"
        value = "LoadBalancer"
      },
      {
        name  = "controller.service.externalTrafficPolicy"
        value = "Local"
      }
    ],
    [
      for idx, ip in local.allowed_ips : {
        name  = "controller.service.loadBalancerSourceRanges[${idx}]"
        value = ip
      }
    ]
  )

  depends_on = [null_resource.wait_for_infracore]
}

# Data source to fetch ingress controller LoadBalancer service
data "kubernetes_service" "infracore_ingress" {
  provider = kubernetes.infracore

  metadata {
    name      = "ingress-nginx-controller"
    namespace = "ingress-nginx"
  }

  depends_on = [helm_release.infracore_ingress]
}

# Create infracore namespace
resource "kubernetes_namespace" "infracore" {
  provider = kubernetes.infracore

  metadata {
    name = "infracore"
  }

  depends_on = [null_resource.wait_for_infracore]
}

# Create image pull secret for Scaleway registry using external script
resource "null_resource" "create_registry_secret" {
  provider = null

  triggers = {
    namespace  = kubernetes_namespace.infracore.metadata[0].name
    endpoint   = scaleway_registry_namespace.infracore.endpoint
    secret_key = var.secret_key
  }

  provisioner "local-exec" {
    command     = <<-EOT
      set -e
      
      # Get Scaleway secret key from environment or config
      if [ -n "$SCW_SECRET_KEY" ]; then
        SCW_SECRET="$SCW_SECRET_KEY"
      elif command -v scw &> /dev/null; then
        SCW_SECRET=$(scw config get secret-key 2>/dev/null || echo "")
      else
        SCW_SECRET="${var.secret_key}"
      fi
      
      if [ -z "$SCW_SECRET" ]; then
        echo "ERROR: Scaleway secret key not found!"
        echo "Please provide secret_key Terraform variable or set SCW_SECRET_KEY environment variable"
        exit 1
      fi
      
      # Create docker config JSON
      DOCKER_CONFIG=$(cat <<EOF
{
  "auths": {
    "${scaleway_registry_namespace.infracore.endpoint}": {
      "username": "nologin",
      "password": "$SCW_SECRET",
      "auth": "$(echo -n "nologin:$SCW_SECRET" | base64)"
    }
  }
}
EOF
)
      
      # Create the secret in Kubernetes
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      
      kubectl create secret docker-registry scaleway-registry \
        --docker-server="${scaleway_registry_namespace.infracore.endpoint}" \
        --docker-username="nologin" \
        --docker-password="$SCW_SECRET" \
        --namespace=${kubernetes_namespace.infracore.metadata[0].name} \
        --dry-run=client -o yaml | kubectl apply -f -
    EOT
    interpreter = ["/bin/bash", "-c"]
  }

  depends_on = [
    kubernetes_namespace.infracore,
    scaleway_registry_namespace.infracore,
    null_resource.save_infracore_kubeconfig
  ]
}
