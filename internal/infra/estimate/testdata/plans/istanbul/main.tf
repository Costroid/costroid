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

resource "aws_instance" "edge" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1-ist-1a"
  root_block_device {
    volume_size = 40
    volume_type = "gp3"
  }
}

resource "aws_ebs_volume" "edge_data" {
  availability_zone = "eu-central-1-ist-1a"
  size              = 200
  type              = "gp3"
  iops              = 5000
}

resource "aws_ebs_volume" "edge_archive" {
  availability_zone = "eu-central-1-ist-1a"
  size              = 2000
  type              = "sc1"
}

resource "aws_subnet" "edge" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.64.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_nat_gateway" "edge" {
  subnet_id     = aws_subnet.edge.id
  allocation_id = "eipalloc-00000000000000000"
}
