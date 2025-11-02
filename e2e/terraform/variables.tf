variable "resource_prefix" {
  description = "Prefix for all resource names"
  type        = string
  default     = null
}

variable "region" {
  description = "Scaleway region"
  type        = string
  default     = "pl-waw"
}

variable "zone" {
  description = "Scaleway zone"
  type        = string
  default     = "pl-waw-1"
}

variable "infracore_cluster_name" {
  description = "Name of the infracore Kubernetes cluster (without prefix)"
  type        = string
  default     = "infracore"
}

variable "seed1_cluster_name" {
  description = "Name of the seed1 Kubernetes cluster (without prefix)"
  type        = string
  default     = "seed1"
}

variable "k8s_version" {
  description = "Kubernetes version"
  type        = string
  default     = "1.33.4"
}

variable "infracore_node_type" {
  description = "Node type for infracore cluster"
  type        = string
  default     = "DEV1-M" # 3 vCPU, 4GB RAM
}

variable "seed1_node_type" {
  description = "Node type for seed1 cluster"
  type        = string
  default     = "DEV1-M" # 3 vCPU, 4GB RAM
}

variable "infracore_node_count" {
  description = "Number of nodes in infracore cluster"
  type        = number
  default     = 2
}

variable "seed1_node_count" {
  description = "Number of nodes in seed1 cluster"
  type        = number
  default     = 2
}

variable "postgres_user" {
  description = "PostgreSQL user"
  type        = string
  default     = "user"
  sensitive   = true
}

variable "postgres_password" {
  description = "PostgreSQL password"
  type        = string
  default     = "pass"
  sensitive   = true
}

variable "postgres_database" {
  description = "PostgreSQL database name"
  type        = string
  default     = "infracore"
}

variable "test_user_email" {
  description = "Test user email"
  type        = string
  default     = "testuser@example.com"
}

variable "test_user_password" {
  description = "Test user password"
  type        = string
  default     = "testpass"
  sensitive   = true
}

variable "docker_image_tag" {
  description = "Docker image tag for infracore"
  type        = string
  default     = "latest"
}

variable "allowed_ips" {
  description = "List of IP addresses allowed to access the nginx load balancer (in CIDR format, e.g., ['1.2.3.4/32', '5.6.7.8/32']). If not set, will automatically detect your current IP."
  type        = list(string)
  default     = null
}
