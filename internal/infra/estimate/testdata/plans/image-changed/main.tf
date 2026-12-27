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

# A newer image is out. The plan reads that one, and not the one that runs.
data "aws_ami" "linux" {
  most_recent = true
  owners      = ["self"]

  filter {
    name   = "name"
    values = ["linux"]
  }
}

# Replaced, with the root volume it had.
resource "aws_instance" "web" {
  ami               = data.aws_ami.linux.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
}

resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = data.aws_ami.linux.id
  instance_type = "m7i.large"
}

# Grows from two instances to three.
resource "aws_autoscaling_group" "web" {
  name               = "web"
  min_size           = 3
  max_size           = 3
  desired_capacity   = 3
  availability_zones = ["eu-central-1a"]

  launch_template {
    id      = aws_launch_template.web.id
    version = aws_launch_template.web.latest_version
  }
}
