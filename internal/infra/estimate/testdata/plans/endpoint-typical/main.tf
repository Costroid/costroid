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

resource "aws_subnet" "app" {
  for_each          = { a = "10.0.0.0/24", b = "10.0.1.0/24", c = "10.0.2.0/24" }
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = each.value
  availability_zone = "eu-central-1${each.key}"
}

resource "aws_vpc_endpoint" "ecr" {
  for_each          = toset(["ecr.api", "ecr.dkr"])
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.${each.key}"
  vpc_endpoint_type = "Interface"
  subnet_ids        = [for s in aws_subnet.app : s.id]
}

# Enough data to reach the last tier.
resource "aws_vpc_endpoint" "kinesis" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.kinesis-streams"
  vpc_endpoint_type = "Interface"
  subnet_ids        = [aws_subnet.app["a"].id]
}

resource "aws_vpc_endpoint" "inspect" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.vpce.eu-central-1.vpce-svc-00000000000000000"
  vpc_endpoint_type = "GatewayLoadBalancer"
  subnet_ids        = [aws_subnet.app["b"].id]
}
