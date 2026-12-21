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

resource "terraform_data" "side" {
  input = true
}

# Whether it faces the internet is not known until apply.
resource "aws_elb" "either" {
  name     = "either"
  internal = terraform_data.side.output
  subnets  = ["subnet-00000000000000001"]

  listener {
    instance_port     = 80
    instance_protocol = "http"
    lb_port           = 80
    lb_protocol       = "http"
  }
}

# A private NAT gateway reaches no internet.
resource "aws_nat_gateway" "private" {
  subnet_id         = "subnet-00000000000000001"
  connectivity_type = "private"
}

# Its zone is not known, so its data leaves at the Region's price.
resource "aws_instance" "anywhere" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}
