terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

resource "aws_dx_connection" "main" {
  name      = "main"
  bandwidth = "10Gbps"
  location  = "EqFA5"
}

resource "aws_dx_connection" "small" {
  name      = "small"
  bandwidth = "1Gbps"
  location  = "EqFA5"
}

# The price list of a Region holds the ports of its own locations alone.
resource "aws_dx_connection" "far" {
  name      = "far"
  bandwidth = "10Gbps"
  location  = "EqDC2"
}

resource "aws_dx_hosted_connection" "customer" {
  connection_id    = aws_dx_connection.main.id
  bandwidth        = "1Gbps"
  name             = "customer"
  owner_account_id = "210987654321"
  vlan             = 101
}

resource "aws_dx_gateway" "main" {
  name            = "main"
  amazon_side_asn = "64512"
}

resource "aws_dx_lag" "main" {
  name                  = "main"
  connections_bandwidth = "10Gbps"
  location              = "EqFA5"
}

resource "aws_dx_private_virtual_interface" "main" {
  connection_id  = aws_dx_connection.main.id
  name           = "main"
  vlan           = 102
  address_family = "ipv4"
  bgp_asn        = 65352
  dx_gateway_id  = aws_dx_gateway.main.id
}

# SiteLink is billed by the hour, and its data by the two ends.
resource "aws_dx_private_virtual_interface" "site" {
  connection_id    = aws_dx_connection.small.id
  name             = "site"
  vlan             = 103
  address_family   = "ipv4"
  bgp_asn          = 65352
  dx_gateway_id    = aws_dx_gateway.main.id
  sitelink_enabled = true
}

resource "aws_dx_transit_virtual_interface" "main" {
  connection_id    = aws_dx_connection.main.id
  name             = "transit"
  vlan             = 104
  address_family   = "ipv4"
  bgp_asn          = 65352
  dx_gateway_id    = aws_dx_gateway.main.id
  sitelink_enabled = true
}

resource "aws_dx_public_virtual_interface" "main" {
  connection_id  = aws_dx_connection.small.id
  name           = "public"
  vlan           = 105
  address_family = "ipv4"
  bgp_asn        = 65352

  customer_address = "175.45.176.1/30"
  amazon_address   = "175.45.176.2/30"

  route_filter_prefixes = ["210.52.109.0/24"]
}

# The usage file states nothing of the next two.
resource "aws_dx_transit_virtual_interface" "quiet" {
  connection_id  = aws_dx_connection.main.id
  name           = "quiet"
  vlan           = 109
  address_family = "ipv4"
  bgp_asn        = 65352
  dx_gateway_id  = aws_dx_gateway.main.id
}

resource "aws_dx_public_virtual_interface" "quiet" {
  connection_id  = aws_dx_connection.small.id
  name           = "quiet"
  vlan           = 110
  address_family = "ipv4"
  bgp_asn        = 65352

  customer_address = "175.45.176.5/30"
  amazon_address   = "175.45.176.6/30"

  route_filter_prefixes = ["210.52.109.0/24"]
}

# The plan does not hold the connection, and the usage file names its location.
resource "aws_dx_private_virtual_interface" "named" {
  connection_id  = "dxcon-ffffffff"
  name           = "named"
  vlan           = 106
  address_family = "ipv4"
  bgp_asn        = 65352
  dx_gateway_id  = aws_dx_gateway.main.id
}

resource "aws_dx_private_virtual_interface" "unnamed" {
  connection_id  = "dxcon-ffffffff"
  name           = "unnamed"
  vlan           = 107
  address_family = "ipv4"
  bgp_asn        = 65352
  dx_gateway_id  = aws_dx_gateway.main.id
}

resource "terraform_data" "word" {}

resource "aws_dx_connection" "later" {
  name      = "later"
  bandwidth = "10Gbps"
  location  = terraform_data.word.id
}
