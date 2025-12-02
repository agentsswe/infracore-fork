# Create Cloudflare A record for *.vpn.seed1.infrado.cloud
resource "cloudflare_dns_record" "seed1_vpn_wildcard" {
  zone_id = var.cloudflare_zone_id
  name    = var.cloudflare_vpn_record_name
  type    = "A"
  content = data.kubernetes_service.seed1_traefik.status[0].load_balancer[0].ingress[0].ip
  ttl     = 60
  proxied = false

  depends_on = [helm_release.seed1_traefik]
}

# Pull headscale-operator controller image and push to Scaleway registry
resource "null_resource" "push_headscale_image" {
  triggers = {
    # Force repush when version changes
    version = var.headscale_operator_version
  }

  provisioner "local-exec" {
    command     = <<-EOT
      set -e
      
      # Get registry endpoint
      REGISTRY_ENDPOINT="${data.scaleway_registry_namespace.infracore.endpoint}"
      IMAGE_NAME="headscale-operator"
      IMAGE_TAG="${var.headscale_operator_version}"
      SOURCE_IMAGE="ghcr.io/infradohq/headscale-operator:$IMAGE_TAG"
      TARGET_IMAGE="$REGISTRY_ENDPOINT/$IMAGE_NAME:$IMAGE_TAG"
      
      echo "Authenticating with Scaleway Container Registry..."
      if [ -n "$SCW_SECRET_KEY" ]; then
        SCW_SECRET="$SCW_SECRET_KEY"
      elif command -v scw &> /dev/null; then
        SCW_SECRET=$(scw config get secret-key 2>/dev/null || echo "")
      else
        SCW_SECRET="${var.secret_key}"
      fi
      
      if [ -z "$SCW_SECRET" ]; then
        echo "ERROR: Scaleway secret key not found!"
        exit 1
      fi
      
      # Login to Scaleway Container Registry
      echo "$SCW_SECRET" | docker login "$REGISTRY_ENDPOINT" -u nologin --password-stdin || true
      
      # Pull image from ghcr.io (using local credentials)
      echo "Pulling image from $SOURCE_IMAGE..."
      docker pull "$SOURCE_IMAGE"
      
      # Tag and push to Scaleway registry
      echo "Tagging and pushing to Scaleway registry..."
      docker tag "$SOURCE_IMAGE" "$TARGET_IMAGE"
      docker push "$TARGET_IMAGE"
      
      echo "Image pushed successfully: $TARGET_IMAGE"
    EOT
    interpreter = ["/bin/bash", "-c"]
  }

  depends_on = [data.scaleway_registry_namespace.infracore]
}

# Pull apikey-manager image and push to Scaleway registry
resource "null_resource" "push_apikeymanager_image" {
  triggers = {
    # Force repush when version changes
    version = var.headscale_operator_version
  }

  provisioner "local-exec" {
    command     = <<-EOT
      set -e
      
      # Get registry endpoint
      REGISTRY_ENDPOINT="${data.scaleway_registry_namespace.infracore.endpoint}"
      IMAGE_NAME="apikey-manager"
      IMAGE_TAG="${var.headscale_operator_version}"
      SOURCE_IMAGE="ghcr.io/infradohq/headscale-operator/apikey-manager:$IMAGE_TAG"
      TARGET_IMAGE="$REGISTRY_ENDPOINT/$IMAGE_NAME:$IMAGE_TAG"
      
      echo "Authenticating with Scaleway Container Registry..."
      if [ -n "$SCW_SECRET_KEY" ]; then
        SCW_SECRET="$SCW_SECRET_KEY"
      elif command -v scw &> /dev/null; then
        SCW_SECRET=$(scw config get secret-key 2>/dev/null || echo "")
      else
        SCW_SECRET="${var.secret_key}"
      fi
      
      if [ -z "$SCW_SECRET" ]; then
        echo "ERROR: Scaleway secret key not found!"
        exit 1
      fi
      
      # Login to Scaleway Container Registry
      echo "$SCW_SECRET" | docker login "$REGISTRY_ENDPOINT" -u nologin --password-stdin || true
      
      # Pull image from ghcr.io (using local credentials)
      echo "Pulling image from $SOURCE_IMAGE..."
      docker pull "$SOURCE_IMAGE"
      
      # Tag and push to Scaleway registry
      echo "Tagging and pushing to Scaleway registry..."
      docker tag "$SOURCE_IMAGE" "$TARGET_IMAGE"
      docker push "$TARGET_IMAGE"
      
      echo "Image pushed successfully: $TARGET_IMAGE"
    EOT
    interpreter = ["/bin/bash", "-c"]
  }

  depends_on = [data.scaleway_registry_namespace.infracore]
}

# Install Headscale Operator in seed1 cluster from Scaleway registry
resource "helm_release" "seed1_headscale_operator" {
  provider  = helm.seed1
  name      = "headscale-operator"
  chart     = "${path.module}/../../../headscale-operator/helm"
  namespace = "headscale-operator-system"

  create_namespace = true

  # Override image to use from Scaleway registry
  values = [
    yamlencode({
      image = {
        repository = "${data.scaleway_registry_namespace.infracore.endpoint}/headscale-operator"
        tag        = var.headscale_operator_version
      }
    })
  ]

  depends_on = [
    null_resource.push_headscale_image,
    null_resource.push_apikeymanager_image,
  ]
}
