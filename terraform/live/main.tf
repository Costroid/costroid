terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

# Invented keys: the plan makes new resources alone and asks AWS nothing.
provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_requesting_account_id  = true
}

resource "aws_ebs_volume" "data" {
  availability_zone = "eu-central-1a"
  type              = "gp3"
  size              = var.data_size
}
