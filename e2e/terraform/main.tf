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
      version = "~> 3.0"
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
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5"
    }
    external = {
      source  = "hashicorp/external"
      version = "~> 2"
    }
  }
}

# Generate random prefix if not provided
resource "random_id" "prefix" {
  byte_length = 4
}

# Get current git branch
data "external" "git_branch" {
  program     = ["sh", "-c", "echo '{\"branch\":\"'$(git rev-parse --abbrev-ref HEAD)'\"}'"]
  working_dir = "${path.module}/../.."
}

locals {
  resource_prefix  = var.resource_prefix != null ? var.resource_prefix : "${random_id.prefix.hex}"
  docker_image_tag = var.docker_image_tag != null ? var.docker_image_tag : data.external.git_branch.result.branch
}

variable "access_key" {
  type      = string
  sensitive = true
}
variable "secret_key" {
  type      = string
  sensitive = true
}
variable "organization_id" {
  type      = string
  sensitive = true
}
variable "project_id" {
  type      = string
  sensitive = true
}
provider "scaleway" {
  access_key      = var.access_key
  secret_key      = var.secret_key
  organization_id = var.organization_id
  project_id      = var.project_id
  zone            = var.zone
  region          = var.region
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
  kubernetes = {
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
  kubernetes = {
    host                   = scaleway_k8s_cluster.seed1.kubeconfig[0].host
    token                  = scaleway_k8s_cluster.seed1.kubeconfig[0].token
    cluster_ca_certificate = base64decode(scaleway_k8s_cluster.seed1.kubeconfig[0].cluster_ca_certificate)
  }
}

provider "cloudflare" {
  api_token = var.cloudflare_api_token
}
