# Scaleway Container Registry - use existing registry
data "scaleway_registry_namespace" "infracore" {
  name = var.registry_namespace_name
}

# Output the full image name to use in deployments
output "infracore_image" {
  value       = "${data.scaleway_registry_namespace.infracore.endpoint}/infracore:${local.docker_image_tag}"
  description = "Full Docker image name in Scaleway registry"
}
