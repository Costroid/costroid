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

# An invented image with five volumes beside its root volume, which has 4,000
# IOPS and 250 MiB/s:
#   /dev/sdb  100 GB of gp3, 5,000 IOPS and 500 MiB/s
#   /dev/sdc  200 GB of io2, 70,000 IOPS
#   /dev/sdd  500 GB of st1
#   /dev/sde  50 GB of the magnetic type
#   /dev/sdf  10 GB of io1, 500 IOPS
data "aws_ami" "layers" {
  most_recent = true
  owners      = ["self"]

  filter {
    name   = "name"
    values = ["layers"]
  }
}

# The template takes away /dev/sdc and has 30 GB for /dev/sdd.
resource "aws_launch_template" "less" {
  name          = "less"
  image_id      = data.aws_ami.layers.id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/sdc"
    no_device   = true
  }

  block_device_mappings {
    device_name = "/dev/sdd"
    ebs {
      volume_size = 30
      volume_type = "gp3"
    }
  }
}

# A new instance from the same template, with /dev/sde of its own.
resource "aws_instance" "less" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.less.id
  }

  ebs_block_device {
    device_name = "/dev/sde"
    volume_size = 5
    volume_type = "gp3"
  }
}

# The plan does not hold the template.
resource "aws_instance" "elsewhere" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"

  launch_template {
    id = "lt-00000000000000000"
  }
}
