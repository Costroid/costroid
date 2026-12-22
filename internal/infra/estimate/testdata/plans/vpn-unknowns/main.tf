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

resource "terraform_data" "choice" {
  input = "later"
}

resource "aws_customer_gateway" "office" {
  bgp_asn    = 65000
  ip_address = "203.0.113.10"
  type       = "ipsec.1"
}

resource "aws_ec2_transit_gateway" "hub" {}

resource "aws_vpn_connection" "bandwidth" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id
  tunnel_bandwidth    = terraform_data.choice.output == "later" ? "large" : "standard"
}

resource "aws_vpn_connection" "address" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id

  outside_ip_address_type                 = terraform_data.choice.output == "later" ? "PrivateIpv4" : "PublicIpv4"
  transport_transit_gateway_attachment_id = "tgw-attach-0a1b2c3d4e5f60718"
}

resource "aws_vpn_connection" "fast" {
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
  transit_gateway_id  = aws_ec2_transit_gateway.hub.id
  enable_acceleration = terraform_data.choice.output == "later"
}

resource "aws_ec2_client_vpn_endpoint" "zones" {
  server_certificate_arn = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  client_cidr_block      = "10.20.0.0/16"

  transit_gateway_configuration {
    transit_gateway_id = aws_ec2_transit_gateway.hub.id
    availability_zones = toset([terraform_data.choice.output])
  }

  authentication_options {
    type              = "federated-authentication"
    saml_provider_arn = "arn:aws:iam::123456789012:saml-provider/staff"
  }

  connection_log_options {
    enabled = false
  }
}
