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

provider "aws" {
  alias                       = "virginia"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

module "replica" {
  source = "./replica"
  providers = {
    aws = aws.virginia
  }
  subnet_id = "subnet-00000000000000003"
}

resource "aws_instance" "primary" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
  root_block_device {
    volume_size = 30
    volume_type = "gp3"
  }
}
