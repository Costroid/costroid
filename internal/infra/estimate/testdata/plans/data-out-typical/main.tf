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

resource "aws_subnet" "frankfurt" {
  count             = 2
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b"][count.index]
}

resource "aws_subnet" "istanbul" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.9.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_nat_gateway" "out" {
  subnet_id     = aws_subnet.frankfurt[0].id
  allocation_id = "eipalloc-00000000000000000"
}

# Enough to reach the last tier.
resource "aws_lb" "video" {
  name    = "video"
  subnets = aws_subnet.frankfurt[*].id
}

# It faces no one outside, so it sends nothing out.
resource "aws_lb" "inside" {
  name     = "inside"
  internal = true
  subnets  = aws_subnet.frankfurt[*].id
}

resource "aws_instance" "edge" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1-ist-1a"
  subnet_id         = aws_subnet.istanbul.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_s3_bucket" "site" {
  bucket = "example-site"
}
