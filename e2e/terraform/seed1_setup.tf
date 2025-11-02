# Install clusterctl in seed1 cluster
resource "null_resource" "install_clusterctl" {
  depends_on = [null_resource.wait_for_seed1]

  provisioner "local-exec" {
    command = <<-EOT
      #!/bin/bash
      set -e
      
      # Save kubeconfig for seed1
      mkdir -p ${path.module}/out
      echo '${scaleway_k8s_cluster.seed1.kubeconfig[0].config_file}' > ${path.module}/out/seed1-kubeconfig.yaml
      
      # Download clusterctl if not exists
      OS=$(uname -s | tr '[:upper:]' '[:lower:]')
      ARCH=$(uname -m)
      case $ARCH in
        x86_64) ARCH="amd64" ;;
        aarch64|arm64) ARCH="arm64" ;;
      esac
      
      if [ ! -f "${path.module}/out/clusterctl" ]; then
        wget https://github.com/kubernetes-sigs/cluster-api/releases/download/v1.10.7/clusterctl-$${OS}-$${ARCH} -O ${path.module}/out/clusterctl
        chmod +x ${path.module}/out/clusterctl
      fi
      
      # Initialize cluster API in seed1
      export KUBECONFIG=${path.module}/out/seed1-kubeconfig.yaml
      ${path.module}/out/clusterctl init \
        --bootstrap k0sproject-k0smotron \
        --control-plane k0sproject-k0smotron \
        --infrastructure k0sproject-k0smotron
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}

# Install Traefik in seed1 cluster
resource "helm_release" "seed1_traefik" {
  provider   = helm.seed1
  name       = "traefik"
  repository = "oci://ghcr.io/traefik/helm"
  chart      = "traefik"
  namespace  = "traefik"
  version    = "33.2.0"

  create_namespace = true

  values = [file("${path.module}/../traefik-values.yml")]

  depends_on = [null_resource.wait_for_seed1]
}

# Create LoadBalancer service to expose seed1 cluster
resource "kubernetes_service" "seed1_loadbalancer" {
  provider = kubernetes.seed1

  metadata {
    name      = "seed1-lb"
    namespace = "traefik"
  }

  spec {
    type = "LoadBalancer"
    
    selector = {
      "app.kubernetes.io/name" = "traefik"
    }

    port {
      name        = "k8s-api"
      port        = 30443
      target_port = 30443
      protocol    = "TCP"
    }

    port {
      name        = "konnectivity"
      port        = 30132
      target_port = 30132
      protocol    = "TCP"
    }
  }

  depends_on = [helm_release.seed1_traefik]
}
