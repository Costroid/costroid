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

# Both servers move to another image. The block of 1,000 GB of this one left the
# file with it.
resource "aws_instance" "web" {
  ami           = "ami-00000000000000001"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"
  root_block_device {
    volume_size = 8
    volume_type = "gp3"
  }
}

# The volume of this one was told to stay, and the new server gets another.
resource "aws_instance" "shop" {
  ami           = "ami-00000000000000001"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"
  root_block_device {
    volume_size = 8
    volume_type = "gp3"
  }
  ebs_block_device {
    device_name           = "/dev/sdf"
    volume_size           = 500
    volume_type           = "gp3"
    delete_on_termination = false
  }
}
