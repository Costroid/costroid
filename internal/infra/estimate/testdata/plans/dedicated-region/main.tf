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

# A group that runs nothing yet makes no Region pay the fee.
resource "aws_launch_template" "asleep" {
  name          = "asleep"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  placement {
    tenancy = "dedicated"
  }
}

resource "aws_autoscaling_group" "asleep" {
  name               = "asleep"
  min_size           = 0
  max_size           = 4
  desired_capacity   = 0
  availability_zones = ["eu-central-1a"]

  launch_template {
    id      = aws_launch_template.asleep.id
    version = "$Latest"
  }
}

# The first by address of the three that need the fee carries it.
resource "aws_ec2_capacity_reservation" "reserved" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 1
  tenancy           = "dedicated"
}

resource "aws_instance" "alone" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
  tenancy           = "dedicated"
}

resource "aws_spot_instance_request" "alone" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
  tenancy           = "dedicated"
}

# Shared hardware needs none.
resource "aws_instance" "shared" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
}
