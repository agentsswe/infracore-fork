resource "scaleway_vpc" "vpc01" {
  name = "infrado"
  tags = ["environment:e2e", "purpose:infracore"]
}

# Private Network for Infracore cluster
resource "scaleway_vpc_private_network" "infracore_pn" {
  name   = "${local.resource_prefix}-${var.infracore_cluster_name}-pn"
  tags   = ["environment:e2e", "purpose:infracore"]
  vpc_id = scaleway_vpc.vpc01.id
}

# Infracore Kubernetes Cluster
resource "scaleway_k8s_cluster" "infracore" {
  name               = "${local.resource_prefix}-${var.infracore_cluster_name}"
  version            = var.k8s_version
  cni                = "cilium"
  description        = "InfraDo core cluster for e2e testing"
  private_network_id = scaleway_vpc_private_network.infracore_pn.id

  tags = ["environment:e2e", "purpose:infracore"]

  delete_additional_resources = true

  autoscaler_config {
    disable_scale_down              = false
    scale_down_delay_after_add      = "5m"
    estimator                       = "binpacking"
    expander                        = "random"
    ignore_daemonsets_utilization   = true
    balance_similar_node_groups     = true
    expendable_pods_priority_cutoff = -5
  }

  auto_upgrade {
    enable                        = false
    maintenance_window_start_hour = 3
    maintenance_window_day        = "sunday"
  }
}

resource "scaleway_k8s_pool" "infracore_pool" {
  cluster_id  = scaleway_k8s_cluster.infracore.id
  name        = "${local.resource_prefix}-infracore-pool"
  node_type   = var.infracore_node_type
  size        = var.infracore_node_count
  min_size    = var.infracore_node_count
  max_size    = var.infracore_node_count + 2
  autoscaling = true
  autohealing = true

  tags = ["environment:e2e", "pool:infracore-main"]
}

# Wait for infracore cluster to be ready
resource "null_resource" "wait_for_infracore" {
  depends_on = [scaleway_k8s_pool.infracore_pool]

  provisioner "local-exec" {
    command = "sleep 30"
  }
}

# Private Network for Seed1 cluster
resource "scaleway_vpc_private_network" "seed1_pn" {
  name   = "${local.resource_prefix}-${var.seed1_cluster_name}-pn"
  tags   = ["environment:e2e", "purpose:seed"]
  vpc_id = scaleway_vpc.vpc01.id
}

# Seed1 Kubernetes Cluster
resource "scaleway_k8s_cluster" "seed1" {
  name               = "${local.resource_prefix}-${var.seed1_cluster_name}"
  version            = var.k8s_version
  cni                = "cilium"
  description        = "InfraDo seed cluster for e2e testing"
  private_network_id = scaleway_vpc_private_network.seed1_pn.id

  tags = ["environment:e2e", "purpose:seed"]

  delete_additional_resources = true

  autoscaler_config {
    disable_scale_down              = false
    scale_down_delay_after_add      = "5m"
    estimator                       = "binpacking"
    expander                        = "random"
    ignore_daemonsets_utilization   = true
    balance_similar_node_groups     = true
    expendable_pods_priority_cutoff = -5
  }

  auto_upgrade {
    enable                        = false
    maintenance_window_start_hour = 3
    maintenance_window_day        = "sunday"
  }
}

resource "scaleway_k8s_pool" "seed1_pool" {
  cluster_id  = scaleway_k8s_cluster.seed1.id
  name        = "${local.resource_prefix}-seed1-pool"
  node_type   = var.seed1_node_type
  size        = var.seed1_node_count
  min_size    = var.seed1_node_count
  max_size    = var.seed1_node_count + 2
  autoscaling = true
  autohealing = true

  tags = ["environment:e2e", "pool:seed1-main"]
}

# Wait for seed1 cluster to be ready
resource "null_resource" "wait_for_seed1" {
  depends_on = [scaleway_k8s_pool.seed1_pool]

  provisioner "local-exec" {
    command = "sleep 30"
  }
}
