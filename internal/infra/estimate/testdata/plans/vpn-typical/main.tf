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

resource "aws_customer_gateway" "office" {
  bgp_asn    = 65000
  ip_address = "203.0.113.10"
  type       = "ipsec.1"
}

resource "aws_ec2_transit_gateway" "hub" {}

resource "aws_vpn_connection" "office" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  vpn_gateway_id      = "vgw-0a1b2c3d4e5f60718"
}

resource "aws_vpn_connection" "hub" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id
}

resource "aws_vpn_connection" "large" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id
  tunnel_bandwidth    = "large"
}

resource "aws_vpn_connection" "fast" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id
  enable_acceleration = true
}

resource "aws_vpn_connection" "private" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id

  outside_ip_address_type                 = "PrivateIpv4"
  transport_transit_gateway_attachment_id = "tgw-attach-0a1b2c3d4e5f60718"
}

resource "aws_vpn_concentrator" "shops" {
  type               = "ipsec.1"
  transit_gateway_id = aws_ec2_transit_gateway.hub.id
}

resource "aws_vpn_connection" "shops" {
  count = 3

  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  vpn_concentrator_id = aws_vpn_concentrator.shops.vpn_concentrator_id
}

resource "aws_ec2_client_vpn_endpoint" "staff" {
  server_certificate_arn = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  client_cidr_block      = "10.20.0.0/16"

  authentication_options {
    type              = "federated-authentication"
    saml_provider_arn = "arn:aws:iam::123456789012:saml-provider/staff"
  }

  connection_log_options {
    enabled = false
  }
}

resource "aws_ec2_client_vpn_network_association" "first" {
  client_vpn_endpoint_id = aws_ec2_client_vpn_endpoint.staff.id
  subnet_id              = "subnet-0a1b2c3d4e5f60718"
}

resource "aws_ec2_client_vpn_network_association" "second" {
  client_vpn_endpoint_id = aws_ec2_client_vpn_endpoint.staff.id
  subnet_id              = "subnet-0a1b2c3d4e5f60719"
}

resource "aws_ec2_client_vpn_endpoint" "hub" {
  server_certificate_arn = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  client_cidr_block      = "10.20.0.0/16"

  transit_gateway_configuration {
    transit_gateway_id = aws_ec2_transit_gateway.hub.id
    availability_zones = ["eu-central-1a", "eu-central-1b", "eu-central-1c"]
  }

  authentication_options {
    type              = "federated-authentication"
    saml_provider_arn = "arn:aws:iam::123456789012:saml-provider/staff"
  }

  connection_log_options {
    enabled = false
  }
}

resource "aws_ec2_client_vpn_endpoint" "one" {
  server_certificate_arn = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  client_cidr_block      = "10.20.0.0/16"

  transit_gateway_configuration {
    transit_gateway_id = aws_ec2_transit_gateway.hub.id
    availability_zones = ["eu-central-1a"]
  }

  authentication_options {
    type              = "federated-authentication"
    saml_provider_arn = "arn:aws:iam::123456789012:saml-provider/staff"
  }

  connection_log_options {
    enabled = false
  }
}

resource "aws_ec2_client_vpn_endpoint" "ids" {
  server_certificate_arn = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  client_cidr_block      = "10.20.0.0/16"

  transit_gateway_configuration {
    transit_gateway_id    = aws_ec2_transit_gateway.hub.id
    availability_zone_ids = ["euc1-az1"]
  }

  authentication_options {
    type              = "federated-authentication"
    saml_provider_arn = "arn:aws:iam::123456789012:saml-provider/staff"
  }

  connection_log_options {
    enabled = false
  }
}

resource "aws_ec2_client_vpn_endpoint" "auto" {
  server_certificate_arn = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  client_cidr_block      = "10.20.0.0/16"

  transit_gateway_configuration {
    transit_gateway_id = aws_ec2_transit_gateway.hub.id
  }

  authentication_options {
    type              = "federated-authentication"
    saml_provider_arn = "arn:aws:iam::123456789012:saml-provider/staff"
  }

  connection_log_options {
    enabled = false
  }
}
