# Install clusterctl in seed1 cluster
resource "null_resource" "install_clusterctl" {
  depends_on = [null_resource.wait_for_seed1]

  provisioner "local-exec" {
    command     = <<-EOT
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
        wget https://github.com/kubernetes-sigs/cluster-api/releases/download/v1.10.8/clusterctl-$${OS}-$${ARCH} -O ${path.module}/out/clusterctl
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

# Get seed1 Traefik LoadBalancer IP
data "kubernetes_service" "seed1_traefik" {
  provider = kubernetes.seed1

  metadata {
    name      = "traefik"
    namespace = "traefik"
  }

  depends_on = [helm_release.seed1_traefik]
}

# Create Cloudflare API token secret for cert-manager
resource "null_resource" "cloudflare_secret" {
  depends_on = [
    null_resource.install_clusterctl,
    helm_release.seed1_traefik,
  ]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/seed1-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.seed1.kubeconfig[0].config_file}' > $KUBECONFIG
      
      kubectl create secret generic cloudflare-api-token-secret \
        --from-literal=api-token=${var.cloudflare_api_token} \
        --namespace=cert-manager \
        --dry-run=client -o yaml | kubectl apply -f -
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}

# Create Let's Encrypt production ClusterIssuer with DNS-01 challenge
resource "null_resource" "letsencrypt_issuer" {
  depends_on = [
    null_resource.cloudflare_secret,
  ]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/seed1-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.seed1.kubeconfig[0].config_file}' > $KUBECONFIG
      
      cat <<EOF | kubectl apply -f -
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt-prod
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: ${var.letsencrypt_email}
    privateKeySecretRef:
      name: letsencrypt-prod
    solvers:
    - dns01:
        cloudflare:
          apiTokenSecretRef:
            name: cloudflare-api-token-secret
            key: api-token
EOF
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
  version    = "37.3.0"

  create_namespace = true

  values = [
    yamlencode({
      service = {
        externalTrafficPolicy = "Local"
      },
      tlsStore = {
        default = {
          defaultCertificate = {
            secretName = "headscale-tls-cert"
          }
        }
      },
      logs = {
        general = {
          level = "DEBUG"
        }
      }
    })
  ]

  depends_on = [null_resource.wait_for_seed1]
}

# Create Cloudflare A record for *.cluster.seed1.us-east-1.infrado.cloud pointing to Traefik LoadBalancer IP
resource "cloudflare_dns_record" "cluster_wildcard" {
  zone_id = var.cloudflare_zone_id
  name    = "*.cluster.seed1.seed.us-east-1.infrado.cloud"
  type    = "A"
  content = data.kubernetes_service.seed1_traefik.status[0].load_balancer[0].ingress[0].ip
  ttl     = 60
  proxied = false
  comment = "Traefik LoadBalancer IP"

  depends_on = [
    helm_release.seed1_traefik
  ]
}

# Create VPN Certificate in seed1 cluster
resource "null_resource" "seed1_vpn_certificate" {
  depends_on = [
    null_resource.letsencrypt_issuer,
    helm_release.seed1_traefik,
    cloudflare_dns_record.seed1_vpn_wildcard,
  ]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/seed1-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.seed1.kubeconfig[0].config_file}' > $KUBECONFIG

      cat <<EOF | kubectl apply -f -
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: vpn-wildcard-cert
  namespace: traefik
spec:
  secretName: headscale-tls-cert
  dnsNames:
    - "${var.cloudflare_vpn_record_name}"
  issuerRef:
    name: letsencrypt-prod
    kind: ClusterIssuer
EOF
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}
