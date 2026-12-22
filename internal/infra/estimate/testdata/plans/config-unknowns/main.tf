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

variable "volume_type" {
  type    = string
  default = null
}

resource "aws_subnet" "app" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.0.0/24"
  availability_zone = "eu-central-1a"
}

# Types left to the AMI and to AWS: the volumes are not priced.
resource "aws_launch_configuration" "auto" {
  name          = "auto"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  root_block_device {
    volume_size = 20
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = var.volume_type
    volume_size = 100
  }
}

resource "aws_autoscaling_group" "auto" {
  name                 = "auto"
  min_size             = 2
  max_size             = 2
  desired_capacity     = 2
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.auto.name
}

# A configuration the plan does not hold.
resource "aws_autoscaling_group" "elsewhere" {
  name                 = "elsewhere"
  min_size             = 2
  max_size             = 2
  desired_capacity     = 2
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = "made-elsewhere"
}

resource "aws_launch_configuration" "unused" {
  name          = "unused"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"
}
