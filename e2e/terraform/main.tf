terraform {
  required_version = ">= 1.0"
  
  required_providers {
    scaleway = {
      source  = "scaleway/scaleway"
      version = "~> 2.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.0"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "~> 2.0"
    }
    null = {
      source  = "hashicorp/null"
      version = "~> 3.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.0"
    }
    http = {
      source  = "hashicorp/http"
      version = "~> 3.0"
    }
  }
}

# Generate random prefix if not provided
resource "random_id" "prefix" {
  byte_length = 4
}

locals {
  resource_prefix = var.resource_prefix != null ? var.resource_prefix : "${random_id.prefix.hex}"
}

provider "scaleway" {
  zone   = var.zone
  region = var.region
}

# Provider for infracore cluster
provider "kubernetes" {
  alias                  = "infracore"
  host                   = scaleway_k8s_cluster.infracore.kubeconfig[0].host
  token                  = scaleway_k8s_cluster.infracore.kubeconfig[0].token
  cluster_ca_certificate = base64decode(scaleway_k8s_cluster.infracore.kubeconfig[0].cluster_ca_certificate)
}

provider "helm" {
  alias = "infracore"
  kubernetes {
    host                   = scaleway_k8s_cluster.infracore.kubeconfig[0].host
    token                  = scaleway_k8s_cluster.infracore.kubeconfig[0].token
    cluster_ca_certificate = base64decode(scaleway_k8s_cluster.infracore.kubeconfig[0].cluster_ca_certificate)
  }
}

# Provider for seed1 cluster
provider "kubernetes" {
  alias                  = "seed1"
  host                   = scaleway_k8s_cluster.seed1.kubeconfig[0].host
  token                  = scaleway_k8s_cluster.seed1.kubeconfig[0].token
  cluster_ca_certificate = base64decode(scaleway_k8s_cluster.seed1.kubeconfig[0].cluster_ca_certificate)
}

provider "helm" {
  alias = "seed1"
  kubernetes {
    host                   = scaleway_k8s_cluster.seed1.kubeconfig[0].host
    token                  = scaleway_k8s_cluster.seed1.kubeconfig[0].token
    cluster_ca_certificate = base64decode(scaleway_k8s_cluster.seed1.kubeconfig[0].cluster_ca_certificate)
  }
}
