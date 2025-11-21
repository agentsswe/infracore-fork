# VPC 1 - Paris Region
resource "scaleway_vpc" "private_vpc1" {
  name   = "${local.resource_prefix}-private-vpc1"
  region = "fr-par"
  tags   = ["e2e", "test"]
}

resource "scaleway_vpc_private_network" "private_network1" {
  name   = "${local.resource_prefix}-private-network1"
  vpc_id = scaleway_vpc.private_vpc1.id
  region = "fr-par"
}

resource "scaleway_vpc_public_gateway_ip" "gateway_ip1" {
  zone = "fr-par-1"
}

resource "scaleway_vpc_public_gateway" "gateway1" {
  name            = "${local.resource_prefix}-gateway1"
  type            = "VPC-GW-S"
  zone            = "fr-par-1"
  ip_id           = scaleway_vpc_public_gateway_ip.gateway_ip1.id
  bastion_enabled = true
}

resource "scaleway_vpc_gateway_network" "gateway_network1" {
  gateway_id         = scaleway_vpc_public_gateway.gateway1.id
  private_network_id = scaleway_vpc_private_network.private_network1.id
  enable_masquerade  = true
  zone               = "fr-par-1"
  ipam_config {
    push_default_route = true
  }
}

# Instance 1 - Paris
resource "scaleway_instance_server" "instance1" {
  name  = "${local.resource_prefix}-instance1"
  type  = "DEV1-S"
  image = "ubuntu_jammy"
  zone  = "fr-par-1"

  private_network {
    pn_id = scaleway_vpc_private_network.private_network1.id
  }

  tags = ["e2e", "test", "paris"]
}

# VPC 2 - Amsterdam Region
resource "scaleway_vpc" "private_vpc2" {
  name   = "${local.resource_prefix}-private-vpc2"
  region = "nl-ams"
  tags   = ["e2e", "test"]
}

resource "scaleway_vpc_private_network" "private_network2" {
  name   = "${local.resource_prefix}-private-network2"
  vpc_id = scaleway_vpc.private_vpc2.id
  region = "nl-ams"
}

resource "scaleway_vpc_public_gateway_ip" "gateway_ip2" {
  zone = "nl-ams-1"
}

resource "scaleway_vpc_public_gateway" "gateway2" {
  name            = "${local.resource_prefix}-gateway2"
  type            = "VPC-GW-S"
  zone            = "nl-ams-1"
  ip_id           = scaleway_vpc_public_gateway_ip.gateway_ip2.id
  bastion_enabled = true
}

resource "scaleway_vpc_gateway_network" "gateway_network2" {
  gateway_id         = scaleway_vpc_public_gateway.gateway2.id
  private_network_id = scaleway_vpc_private_network.private_network2.id
  enable_masquerade  = true
  zone               = "nl-ams-1"
  ipam_config {
    push_default_route = true
  }
}

# Instance 2 - Amsterdam
resource "scaleway_instance_server" "instance2" {
  name  = "${local.resource_prefix}-instance2"
  type  = "DEV1-S"
  image = "ubuntu_jammy"
  zone  = "nl-ams-1"

  private_network {
    pn_id = scaleway_vpc_private_network.private_network2.id
  }

  tags = ["e2e", "test", "amsterdam"]
}
