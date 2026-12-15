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


resource "aws_instance" "app" {
  ami           = "ami-00000000000000000"
  instance_type = "c7i.large"
  subnet_id     = "subnet-00000000000000000"
  root_block_device {
    volume_size = 30
    volume_type = "gp3"
  }
}

resource "aws_nat_gateway" "main" {
  allocation_id = "eipalloc-00000000000000000"
  subnet_id     = "subnet-00000000000000000"
}
