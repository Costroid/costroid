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


resource "aws_subnet" "edge" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.64.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_alb" "front" {
  for_each = toset(["blue", "green", "canary"])
  name     = each.key
  subnets  = ["subnet-00000000000000001", "subnet-00000000000000002"]
}

resource "aws_lb" "edge_tcp" {
  name               = "edge-tcp"
  load_balancer_type = "network"
  subnets            = [aws_subnet.edge.id]
}

resource "aws_elb" "old" {
  name               = "old"
  availability_zones = ["eu-central-1a"]
  listener {
    instance_port     = 80
    instance_protocol = "http"
    lb_port           = 80
    lb_protocol       = "http"
  }
}
