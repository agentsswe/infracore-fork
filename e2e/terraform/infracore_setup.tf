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

# Install Traefik ingress controller in infracore cluster
resource "helm_release" "infracore_ingress" {
  provider   = helm.infracore
  name       = "traefik"
  repository = "oci://ghcr.io/traefik/helm"
  chart      = "traefik"
  namespace  = "traefik"
  version    = "37.3.0"

  create_namespace = true

  set = concat(
    [
      {
        name  = "service.externalTrafficPolicy"
        value = "Local"
      }
    ],
    # FIXME: https://console.scaleway.com/support/tickets/1542154
    # [
    #   for idx, ip in local.allowed_ips : {
    #     name  = "service.loadBalancerSourceRanges[${idx}]"
    #     value = ip
    #   }
    # ]
  )

  depends_on = [null_resource.wait_for_infracore]
}

# Data source to fetch ingress controller LoadBalancer service
data "kubernetes_service" "infracore_ingress" {
  provider = kubernetes.infracore

  metadata {
    name      = "traefik"
    namespace = "traefik"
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
