output "infracore_cluster_id" {
  description = "ID of the infracore cluster"
  value       = scaleway_k8s_cluster.infracore.id
}

output "infracore_cluster_url" {
  description = "URL of the infracore cluster"
  value       = scaleway_k8s_cluster.infracore.apiserver_url
}

output "seed1_cluster_id" {
  description = "ID of the seed1 cluster"
  value       = scaleway_k8s_cluster.seed1.id
}

output "seed1_cluster_url" {
  description = "URL of the seed1 cluster"
  value       = scaleway_k8s_cluster.seed1.apiserver_url
}

output "infracore_ingress_ip" {
  description = "Ingress IP for infracore cluster"
  value       = try(data.kubernetes_service.infracore_ingress.status[0].load_balancer[0].ingress[0].ip, "pending")
}

output "allowed_ips" {
  description = "List of IP addresses allowed to access the nginx load balancer"
  value       = local.allowed_ips
}

output "kubeconfig_infracore" {
  description = "Kubeconfig for infracore cluster"
  value       = scaleway_k8s_cluster.infracore.kubeconfig[0].config_file
  sensitive   = true
}

output "kubeconfig_seed1" {
  description = "Kubeconfig for seed1 cluster"
  value       = scaleway_k8s_cluster.seed1.kubeconfig[0].config_file
  sensitive   = true
}

output "test_user_credentials" {
  description = "Test user credentials"
  value = {
    email    = var.test_user_email
    password = var.test_user_password
  }
  sensitive = true
}

output "setup_complete" {
  description = "Setup completion status"
  value       = "E2E environment is ready! Use 'terraform output -json' to see all details."
  depends_on  = [null_resource.create_test_user]
}

output "seed1_vpn_domain" {
  description = "Wildcard VPN domain for seed1"
  value       = cloudflare_dns_record.seed1_vpn_wildcard.name
}

output "seed1_traefik_ip" {
  description = "Traefik LoadBalancer IP for seed1"
  value       = try(data.kubernetes_service.seed1_traefik.status[0].load_balancer[0].ingress[0].ip, "pending")
}
