# Install cert-manager in infracore cluster
resource "helm_release" "cert_manager" {
  provider   = helm.infracore
  name       = "cert-manager"
  repository = "https://charts.jetstack.io"
  chart      = "cert-manager"
  namespace  = "cert-manager"
  version    = "v1.18.2"

  create_namespace = true

  set = [
    {
      name  = "crds.enabled"
      value = "true"
    }
  ]

  depends_on = [helm_release.infracore_ingress]
}

# Wait for cert-manager to be ready
resource "null_resource" "wait_for_cert_manager" {
  depends_on = [helm_release.cert_manager]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      kubectl -n cert-manager wait --for=condition=available deployment/cert-manager --timeout=300s
      kubectl -n cert-manager wait --for=condition=available deployment/cert-manager-webhook --timeout=300s
      kubectl -n cert-manager wait --for=condition=available deployment/cert-manager-cainjector --timeout=300s
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}

# Create self-signed ClusterIssuer
resource "null_resource" "selfsigned_issuer" {
  depends_on = [null_resource.wait_for_cert_manager]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      kubectl apply -f ${path.module}/../self-signed-issuer.yml
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}

# Install Netmaker in infracore cluster
resource "helm_release" "netmaker" {
  provider         = helm.infracore
  name             = "netmaker"
  repository       = "https://gravitl.github.io/netmaker-helm/"
  chart            = "netmaker"
  namespace        = "netmaker"
  create_namespace = true

  values = [
    file("${path.module}/../netmaker.yml")
  ]

  depends_on = [
    null_resource.selfsigned_issuer
  ]

  timeout = 600
}

# Wait for Netmaker deployment to be ready
resource "null_resource" "wait_for_netmaker" {
  depends_on = [helm_release.netmaker]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      kubectl -n netmaker wait --for=condition=available deployment/netmaker-netmaker --timeout=600s || true
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}
