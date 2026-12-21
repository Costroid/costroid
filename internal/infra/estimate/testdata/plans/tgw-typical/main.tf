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

resource "aws_ec2_transit_gateway" "hub" {
  description = "hub"
}

resource "aws_ec2_transit_gateway_vpc_attachment" "app" {
  for_each           = toset(["prod", "test"])
  transit_gateway_id = aws_ec2_transit_gateway.hub.id
  vpc_id             = "vpc-0000000000000000${each.key == "prod" ? 1 : 2}"
  subnet_ids         = ["subnet-00000000000000001"]
}

resource "aws_ec2_transit_gateway_connect" "branch" {
  transit_gateway_id      = aws_ec2_transit_gateway.hub.id
  transport_attachment_id = aws_ec2_transit_gateway_vpc_attachment.app["prod"].id
}

resource "aws_ec2_transit_gateway_peering_attachment" "abroad" {
  transit_gateway_id      = aws_ec2_transit_gateway.hub.id
  peer_transit_gateway_id = "tgw-00000000000000000"
  peer_region             = "us-east-1"
}
