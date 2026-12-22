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
provider "aws" {
  alias                       = "us"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

resource "aws_service_discovery_private_dns_namespace" "app" {
  name = "app.internal"
  vpc  = "vpc-0123456789abcdef0"
}

resource "aws_service_discovery_public_dns_namespace" "app" {
  name = "app.example.com"
}

resource "aws_service_discovery_http_namespace" "app" {
  name = "app"
}

resource "aws_service_discovery_service" "api" {
  name = "api"

  dns_config {
    namespace_id = aws_service_discovery_private_dns_namespace.app.id

    dns_records {
      ttl  = 10
      type = "A"
    }
  }
}

# A public service, with a health check of Route 53 for each resource.
resource "aws_service_discovery_service" "web" {
  name = "web"

  dns_config {
    namespace_id = aws_service_discovery_public_dns_namespace.app.id

    dns_records {
      ttl  = 10
      type = "A"
    }
  }

  health_check_config {
    type = "HTTP"
  }
}

resource "aws_service_discovery_instance" "legacy" {
  service_id  = aws_service_discovery_service.api.id
  instance_id = "legacy"

  attributes = {
    AWS_INSTANCE_IPV4 = "10.0.0.9"
  }
}

# Peering within the Region, and with a VPC in another one.
resource "aws_vpc_peering_connection" "near" {
  vpc_id      = "vpc-0123456789abcdef0"
  peer_vpc_id = "vpc-0fedcba9876543210"
}

resource "aws_vpc_peering_connection" "far" {
  vpc_id      = "vpc-0123456789abcdef0"
  peer_vpc_id = "vpc-00112233445566778"
  peer_region = "us-east-1"
}

resource "aws_vpc_peering_connection_accepter" "far" {
  provider                  = aws.us
  vpc_peering_connection_id = aws_vpc_peering_connection.far.id
  auto_accept               = true
}

resource "aws_route53_resolver_endpoint" "in" {
  direction          = "INBOUND"
  security_group_ids = ["sg-0123456789abcdef0"]

  ip_address {
    subnet_id = "subnet-0123456789abcdef0"
  }
  ip_address {
    subnet_id = "subnet-0fedcba9876543210"
  }
  ip_address {
    subnet_id = "subnet-00112233445566778"
  }
}

resource "aws_route53_resolver_endpoint" "out" {
  direction                    = "OUTBOUND"
  protocols                    = ["DoH", "Do53"]
  rni_enhanced_metrics_enabled = true
  security_group_ids           = ["sg-0123456789abcdef0"]

  ip_address {
    subnet_id = "subnet-0123456789abcdef0"
  }
  ip_address {
    subnet_id = "subnet-0fedcba9876543210"
  }
}
