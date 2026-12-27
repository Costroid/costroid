terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "5.100.0" }
  }
}

# The Region stands in a local value, which a plan file does not hold, and
# version 5 of the provider does not state it for each resource. The data
# source reads it, so the plan tells it all the same.
locals {
  region = "eu-central-1"
}

provider "aws" {
  region                      = local.region
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

data "aws_region" "current" {}

resource "aws_instance" "web" {
  ami           = "ami-00000000000000001"
  instance_type = "m7i.large"

  tags = {
    Region = data.aws_region.current.name
  }
}

resource "aws_nat_gateway" "main" {
  allocation_id = "eipalloc-00000000000000001"
  subnet_id     = "subnet-00000000000000001"
}
