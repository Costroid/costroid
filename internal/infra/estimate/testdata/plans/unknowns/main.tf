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

resource "aws_instance" "worker" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"
  tenancy       = "dedicated"
  root_block_device {
    volume_size = 20
    volume_type = "gp2"
  }
}

resource "aws_ebs_volume" "scratch" {
  availability_zone = aws_instance.worker.availability_zone
  size              = 500
  type              = "gp3"
  iops              = 6000
  throughput        = 250
}

resource "aws_ebs_volume" "logs" {
  availability_zone = "eu-central-1b"
  size              = 1000
}

resource "aws_nat_gateway" "regional" {
  availability_mode = "regional"
  vpc_id            = "vpc-00000000000000000"
}
