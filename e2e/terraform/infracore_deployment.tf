# Deploy infracore using Helm
resource "helm_release" "infracore" {
  provider  = helm.infracore
  name      = "infracore"
  chart     = "${path.module}/../../deployments/charts/infracore"
  namespace = kubernetes_namespace.infracore.metadata[0].name

  # Build and update helm dependencies first
  provisioner "local-exec" {
    command = <<-EOT
      cd ${path.module}/../../deployments/charts/infracore
      helm dependency update
    EOT
    when    = create
  }

  set = [
    {
      name  = "image.repository"
      value = "${data.scaleway_registry_namespace.infracore.endpoint}/infracore"
    },
    {
      name  = "image.tag"
      value = local.docker_image_tag
    },
    {
      name  = "image.pullPolicy"
      value = "Always"
    },
    {
      name  = "imagePullSecrets[0].name"
      value = "scaleway-registry"
    },
    {
      name  = "postgresql.auth.username"
      value = var.postgres_user
    },
    {
      name  = "postgresql.auth.password"
      value = var.postgres_password
    },
    {
      name  = "postgresql.auth.database"
      value = var.postgres_database
    },
    {
      name  = "config.kubernetes.workload.headscale.api_key_manager_image"
      value = "${data.scaleway_registry_namespace.infracore.endpoint}/api-key-manager:${var.headscale_operator_version}"
    }
  ]

  # Wait for PostgreSQL and image to be ready
  depends_on = [
    null_resource.create_registry_secret
  ]

  timeout = 600
}

# Wait for infracore deployment to be ready
resource "null_resource" "wait_for_infracore_deployment" {
  depends_on = [helm_release.infracore]

  provisioner "local-exec" {
    command     = <<-EOT
      export KUBECONFIG=${path.module}/out/infracore-kubeconfig.yaml
      echo '${scaleway_k8s_cluster.infracore.kubeconfig[0].config_file}' > $KUBECONFIG
      kubectl -n ${kubernetes_namespace.infracore.metadata[0].name} wait --for=condition=available deployment/infracore --timeout=300s || true
    EOT
    interpreter = ["/bin/bash", "-c"]
  }
}
