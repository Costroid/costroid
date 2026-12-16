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


resource "aws_subnet" "public" {
  count             = 2
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b"][count.index]
}

resource "aws_subnet" "edge" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.64.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_lb" "web" {
  name    = "web"
  subnets = aws_subnet.public[*].id
}

resource "aws_lb" "api" {
  name               = "api"
  load_balancer_type = "network"
  subnets            = aws_subnet.public[*].id
  minimum_load_balancer_capacity {
    capacity_units = 5500
  }
}

resource "aws_lb" "inspect" {
  name               = "inspect"
  load_balancer_type = "gateway"
  subnet_mapping {
    subnet_id = aws_subnet.public[0].id
  }
  subnet_mapping {
    subnet_id = aws_subnet.public[1].id
  }
}

resource "aws_lb" "edge" {
  name    = "edge"
  subnets = [aws_subnet.edge.id]
}

resource "aws_elb" "legacy" {
  name    = "legacy"
  subnets = aws_subnet.public[*].id
  listener {
    instance_port     = 80
    instance_protocol = "http"
    lb_port           = 80
    lb_protocol       = "http"
  }
}
