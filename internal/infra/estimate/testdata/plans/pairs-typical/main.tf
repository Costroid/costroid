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

# Two gateways take an address each from three, so the third is idle.
resource "aws_eip" "nat" {
  count = 3
}

resource "aws_nat_gateway" "main" {
  count         = 2
  allocation_id = aws_eip.nat[count.index].id
  subnet_id     = "subnet-00000000000000000"
}

# A load balancer takes its address in a block, by its own name.
resource "aws_eip" "lb" {
  for_each = toset(["blue", "green"])
}

resource "aws_lb" "web" {
  for_each           = toset(["blue", "green"])
  name               = each.key
  load_balancer_type = "network"

  subnet_mapping {
    subnet_id     = "subnet-00000000000000000"
    allocation_id = aws_eip.lb[each.key].id
  }
}
