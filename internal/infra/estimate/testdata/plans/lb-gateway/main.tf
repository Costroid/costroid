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

# Three subnets in two Availability Zones: the gateway is billed for two.
resource "aws_subnet" "inspect" {
  count             = 3
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b", "eu-central-1b"][count.index]
}

resource "aws_lb" "zones" {
  name               = "zones"
  load_balancer_type = "gateway"
  subnets            = aws_subnet.inspect[*].id
}

# Subnets the plan does not make, named by id: the usage file states the
# zones of one, and the other's hours are left out.
resource "aws_lb" "stated" {
  name               = "stated"
  load_balancer_type = "gateway"
  subnets            = ["subnet-0aaaaaaaaaaaaaaaa", "subnet-0bbbbbbbbbbbbbbbb", "subnet-0cccccccccccccccc"]
}

resource "aws_lb" "unstated" {
  name               = "unstated"
  load_balancer_type = "gateway"
  subnets            = ["subnet-0dddddddddddddddd"]
}
