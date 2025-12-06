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

# Install Headscale Operator in seed1 cluster from Scaleway registry
resource "helm_release" "seed1_headscale_operator" {
  provider   = helm.seed1
  name       = "headscale-operator"
  repository = "oci://ghcr.io/infradohq/headscale-operator/charts"
  chart      = "headscale-operator"
  namespace  = "headscale-operator-system"
  version    = "0.1.3"

  create_namespace = true

  depends_on = [
    null_resource.wait_for_seed1,
  ]
}
