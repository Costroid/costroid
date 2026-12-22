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

# Its output is not known until the apply, and neither is what hangs on it.
resource "terraform_data" "late" {
  input = "late"
}

resource "aws_vpc_ipam" "tier" {
  tier = terraform_data.late.output == "x" ? "free" : "advanced"

  operating_regions {
    region_name = "eu-central-1"
  }
}

resource "aws_vpc_ipam" "main" {
  tier = "free"

  operating_regions {
    region_name = "eu-central-1"
  }
}

resource "aws_vpc_ipam_pool" "size" {
  address_family = "ipv4"
  ipam_scope_id = aws_vpc_ipam.main.public_default_scope_id
  locale = "eu-central-1"
  public_ip_source = "amazon"
  aws_service = "ec2"
}

resource "aws_vpc_ipam_pool_cidr" "size" {
  ipam_pool_id = aws_vpc_ipam_pool.size.id
  netmask_length = terraform_data.late.output == "x" ? 28 : 29
}

resource "aws_vpc_ipam_pool" "source" {
  address_family = "ipv4"
  ipam_scope_id = aws_vpc_ipam.main.public_default_scope_id
  locale = "eu-central-1"
  public_ip_source = terraform_data.late.output == "x" ? "amazon" : "byoip"
  aws_service = "ec2"
}

resource "aws_vpc_ipam_pool_cidr" "source" {
  ipam_pool_id = aws_vpc_ipam_pool.source.id
  netmask_length = 28
}

resource "aws_eip" "source" {
  domain = "vpc"
  ipam_pool_id = aws_vpc_ipam_pool.source.id
}
