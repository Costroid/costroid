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


resource "aws_ebs_volume" "io1" {
  availability_zone = "eu-central-1a"
  size              = 100
  type              = "io1"
  iops              = 3000
}

resource "aws_ebs_volume" "io2" {
  availability_zone = "eu-central-1a"
  size              = 100
  type              = "io2"
  iops              = 80000
}

resource "aws_ebs_volume" "st1" {
  availability_zone = "eu-central-1a"
  size              = 500
  type              = "st1"
}

resource "aws_ebs_volume" "sc1" {
  availability_zone = "eu-central-1a"
  size              = 500
  type              = "sc1"
}

resource "aws_ebs_volume" "standard" {
  availability_zone = "eu-central-1a"
  size              = 100
  type              = "standard"
}

resource "aws_ebs_volume" "gp3" {
  availability_zone = "eu-central-1a"
  size              = 200
  type              = "gp3"
  iops              = 5000
  throughput        = 250
}
