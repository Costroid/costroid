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

resource "aws_vpc_ipam" "main" {

  operating_regions {
    region_name = "eu-central-1"
  }
}

resource "aws_vpc_ipam" "free" {
  tier = "free"

  operating_regions {
    region_name = "eu-central-1"
  }
}

resource "aws_vpc_ipam" "shared" {
  tier            = "advanced"
  metered_account = "resource-owner"

  operating_regions {
    region_name = "eu-central-1"
  }
}

resource "aws_vpc_ipam_pool" "amazon" {
  address_family   = "ipv4"
  ipam_scope_id    = aws_vpc_ipam.main.public_default_scope_id
  locale           = "eu-central-1"
  public_ip_source = "amazon"
  aws_service      = "ec2"
}

# Sixteen addresses that Amazon provides.
resource "aws_vpc_ipam_pool_cidr" "amazon" {
  ipam_pool_id   = aws_vpc_ipam_pool.amazon.id
  netmask_length = 28
}

resource "aws_vpc_ipam_pool_cidr" "stated" {
  ipam_pool_id = aws_vpc_ipam_pool.amazon.id
  cidr         = "192.0.2.0/29"
}

resource "aws_vpc_ipam_pool" "child" {
  address_family      = "ipv4"
  ipam_scope_id       = aws_vpc_ipam.main.public_default_scope_id
  source_ipam_pool_id = aws_vpc_ipam_pool.amazon.id
  locale              = "eu-central-1"
}

# They are billed on the pool they come from.
resource "aws_vpc_ipam_pool_cidr" "child" {
  ipam_pool_id = aws_vpc_ipam_pool.child.id
  cidr         = "203.0.113.0/30"
}

resource "aws_vpc_ipam_pool" "own" {
  address_family   = "ipv4"
  ipam_scope_id    = aws_vpc_ipam.main.public_default_scope_id
  locale           = "eu-central-1"
  public_ip_source = "byoip"
  aws_service      = "ec2"
}

resource "aws_vpc_ipam_pool_cidr" "own" {
  ipam_pool_id = aws_vpc_ipam_pool.own.id
  cidr         = "198.51.100.0/24"
}

resource "aws_vpc_ipam_pool" "private" {
  address_family = "ipv4"
  ipam_scope_id  = aws_vpc_ipam.main.private_default_scope_id
}

resource "aws_vpc_ipam_pool_cidr" "private" {
  ipam_pool_id = aws_vpc_ipam_pool.private.id
  cidr         = "10.0.0.0/8"
}

resource "aws_vpc_ipam_pool" "six" {
  address_family   = "ipv6"
  ipam_scope_id    = aws_vpc_ipam.main.public_default_scope_id
  locale           = "eu-central-1"
  public_ip_source = "amazon"
  aws_service      = "ec2"
}

resource "aws_vpc_ipam_pool_cidr" "six" {
  ipam_pool_id   = aws_vpc_ipam_pool.six.id
  netmask_length = 52
}

resource "aws_vpc_ipam_pool_cidr" "elsewhere" {
  ipam_pool_id   = "ipam-pool-0123456789abcdef0"
  netmask_length = 29
}

resource "aws_eip" "pooled" {
  domain       = "vpc"
  ipam_pool_id = aws_vpc_ipam_pool.amazon.id
}

resource "aws_eip" "elsewhere" {
  domain       = "vpc"
  ipam_pool_id = "ipam-pool-0123456789abcdef0"
}
