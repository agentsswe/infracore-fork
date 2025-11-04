# Scaleway Container Registry
resource "scaleway_registry_namespace" "infracore" {
  name        = "${local.resource_prefix}-infracore-e2e"
  description = "Container registry for InfraDo e2e testing"
  is_public   = false
}

# Build and push Docker image
resource "null_resource" "build_and_push_image" {
  triggers = {
    # Rebuild when source code changes
    dockerfile_hash = filemd5("${path.module}/../../Dockerfile")
    go_mod_hash     = filemd5("${path.module}/../../go.mod")
    # Force rebuild on every apply to ensure latest code
    always_run = timestamp()
  }

  provisioner "local-exec" {
    command     = <<-EOT
      set -e
      
      # Get registry endpoint
      REGISTRY_ENDPOINT="${scaleway_registry_namespace.infracore.endpoint}"
      IMAGE_NAME="$REGISTRY_ENDPOINT/infracore:${var.docker_image_tag}"
      
      echo "Authenticating with Scaleway Container Registry..."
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
        echo "Please set SCW_SECRET_KEY environment variable or configure scw CLI"
        echo "You can get your secret key from: https://console.scaleway.com/iam/api-keys"
        exit 1
      fi
      
      # Login to Scaleway Container Registry
      echo "$SCW_SECRET" | docker login "$REGISTRY_ENDPOINT" -u nologin --password-stdin
      
      echo "Building Docker image..."
      cd ${path.module}/../..
      docker build --platform linux/amd64 -t "$IMAGE_NAME" -f Dockerfile .
      
      echo "Pushing image to Scaleway registry..."
      docker push "$IMAGE_NAME"
      
      echo "Image pushed successfully: $IMAGE_NAME"
    EOT
    interpreter = ["/bin/bash", "-c"]
  }

  depends_on = [scaleway_registry_namespace.infracore]
}

# Output the full image name to use in deployments
output "infracore_image" {
  value       = "${scaleway_registry_namespace.infracore.endpoint}/infracore:${var.docker_image_tag}"
  description = "Full Docker image name in Scaleway registry"
}
