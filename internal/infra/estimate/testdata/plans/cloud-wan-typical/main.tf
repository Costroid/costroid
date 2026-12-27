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

# The same provider, for what stands in the second Region of the network.
provider "aws" {
  alias                       = "virginia"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

resource "aws_networkmanager_global_network" "main" {}

# Its policy is attached below, with an edge in each of two Regions.
resource "aws_networkmanager_core_network" "main" {
  global_network_id   = aws_networkmanager_global_network.main.id
  create_base_policy  = true
  base_policy_regions = ["eu-central-1"]
}

resource "aws_networkmanager_core_network_policy_attachment" "main" {
  core_network_id = aws_networkmanager_core_network.main.id
  policy_document = data.aws_networkmanager_core_network_policy_document.main.json
}

data "aws_networkmanager_core_network_policy_document" "main" {
  core_network_configuration {
    asn_ranges = ["64512-64555"]

    edge_locations {
      location = "eu-central-1"
    }

    edge_locations {
      location = "us-east-1"
      asn      = "64555"
    }
  }

  segments {
    name = "shared"
  }
}

# The base policy alone, in the provider's Region, and in two that are named.
resource "aws_networkmanager_core_network" "base" {
  global_network_id  = aws_networkmanager_global_network.main.id
  create_base_policy = true
}

resource "aws_networkmanager_core_network" "regions" {
  global_network_id   = aws_networkmanager_global_network.main.id
  create_base_policy  = true
  base_policy_regions = ["eu-central-1", "us-east-1"]
}

resource "aws_networkmanager_core_network" "document" {
  global_network_id    = aws_networkmanager_global_network.main.id
  create_base_policy   = true
  base_policy_document = jsonencode({
    version = "2021.12"
    core-network-configuration = {
      asn-ranges     = ["64512-64555"]
      edge-locations = [{ location = "us-east-1" }]
    }
    segments = [{ name = "shared" }]
  })
}

# Its policy is somebody else's.
resource "aws_networkmanager_core_network" "bare" {
  global_network_id = aws_networkmanager_global_network.main.id
}

resource "aws_vpc" "frankfurt" {
  cidr_block = "10.0.0.0/16"
}

resource "aws_subnet" "frankfurt" {
  vpc_id     = aws_vpc.frankfurt.id
  cidr_block = "10.0.1.0/24"
}

resource "aws_networkmanager_vpc_attachment" "frankfurt" {
  core_network_id = aws_networkmanager_core_network.main.id
  vpc_arn         = aws_vpc.frankfurt.arn
  subnet_arns     = [aws_subnet.frankfurt.arn]
}

# The ARN tells the Region, whatever the provider's is.
resource "aws_networkmanager_vpc_attachment" "virginia" {
  core_network_id = aws_networkmanager_core_network.main.id
  vpc_arn         = "arn:aws:ec2:us-east-1:111122223333:vpc/vpc-0123456789abcdef0"
  subnet_arns     = ["arn:aws:ec2:us-east-1:111122223333:subnet/subnet-0123456789abcdef0"]
}

resource "aws_customer_gateway" "office" {
  provider   = aws.virginia
  bgp_asn    = 65000
  ip_address = "192.0.2.10"
  type       = "ipsec.1"
}

resource "aws_vpn_connection" "office" {
  provider            = aws.virginia
  customer_gateway_id = aws_customer_gateway.office.id
  type                = "ipsec.1"
}

# It is made with the provider of Frankfurt, and stands where the VPN is.
resource "aws_networkmanager_site_to_site_vpn_attachment" "office" {
  core_network_id    = aws_networkmanager_core_network.main.id
  vpn_connection_arn = aws_vpn_connection.office.arn
}
