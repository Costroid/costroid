terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
  }
}

variable "subnet_id" {
  type = string
}

resource "aws_instance" "replica" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  availability_zone = "us-east-1a"
  subnet_id         = var.subnet_id
  root_block_device {
    volume_size = 30
    volume_type = "gp3"
  }
}

resource "aws_nat_gateway" "replica" {
  subnet_id     = var.subnet_id
  allocation_id = "eipalloc-00000000000000000"
}
